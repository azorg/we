// File: "loop.go"

package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/internal/tools"
)

const (
	defaultMaxTokens = 8192
	defaultMaxSteps  = 100
	maxContextBytes  = 32 * 1024
	maxToolOutput    = 16 * 1024

	// stepLimitFinalInstruction is sent only on the final text-only model
	// call after the tool/step budget is exhausted (opencode/codewhale
	// finalization semantics).
	stepLimitFinalInstruction = "The tool and step budget is exhausted. Do not call any tools. Give the user a concise final status: what was done, what remains, and the next step. If work is incomplete, say so clearly."
)

type runner struct{}

// Run executes one user prompt through the tool-using agent loop.
func Run(ctx context.Context, opts Options, prompt string) (Result, error) {
	return runner{}.Run(ctx, opts, prompt)
}

// Run implements Loop.
func (runner) Run(ctx context.Context, opts Options, prompt string) (Result, error) {
	if opts.Client == nil {
		return Result{}, fmt.Errorf("core: missing LLM client")
	}
	if strings.TrimSpace(prompt) == "" {
		return Result{}, fmt.Errorf("core: empty prompt")
	}
	if opts.WorkDir == "" {
		opts.WorkDir = "."
	}
	workDir, err := filepath.Abs(opts.WorkDir)
	if err != nil {
		return Result{}, fmt.Errorf("core: resolve workdir: %w", err)
	}
	if strings.TrimSpace(opts.Model) == "" {
		return Result{}, fmt.Errorf("core: missing model")
	}
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = defaultMaxTokens
	}
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = defaultMaxSteps
	}
	if opts.Mode == "" {
		opts.Mode = PermissionChat
	} else if m, err := perm.ParseMode(string(opts.Mode)); err == nil {
		opts.Mode = PermissionMode(m)
	}
	if opts.ManagedPolicy != nil {
		if opts.ManagedPolicy.RequireSandbox && tools.SandboxKind() == "none" {
			return Result{}, fmt.Errorf("core: managed policy requires an OS sandbox, but none is available")
		}
		if capped := opts.ManagedPolicy.CapMode(string(opts.Mode)); capped != string(opts.Mode) {
			opts.Mode = PermissionMode(capped)
		}
	}
	if err := validateAttachments(opts); err != nil {
		return Result{}, err
	}
	if opts.SessionMaxDuration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.SessionMaxDuration)
		defer cancel()
	}
	reg := opts.Registry
	if reg == nil {
		reg = tools.NewBuiltins()
	}
	re := opts.Redaction
	if re == nil {
		re = redact.NewDefault()
	}

	system := opts.SystemPrompt
	if system == "" {
		system = buildSystemPrompt(workDir, opts.NoContextFiles)
	}
	if strings.TrimSpace(opts.AppendSystemPrompt) != "" {
		system = strings.TrimRight(system, "\n") + "\n\n" + opts.AppendSystemPrompt + "\n"
	}
	messages := make([]llm.Message, 0, len(opts.History)+1)
	for _, msg := range opts.History {
		messages = append(messages, maskMessage(re, msg))
	}
	var userContent any = re.Mask(prompt)
	if len(opts.Attachments) > 0 {
		blocks := make([]llm.ContentBlock, 0, len(opts.Attachments)+1)
		blocks = append(blocks, llm.ContentBlock{Type: "text", Text: re.Mask(prompt)})
		blocks = append(blocks, opts.Attachments...)
		userContent = blocks
	}
	messages = append(messages, llm.Message{Role: "user", Content: userContent})

	var usage Usage
	emit := func(ev Event) {
		if opts.OnEvent != nil {
			opts.OnEvent(ev)
		}
	}
	for step := 0; step <= opts.MaxSteps; step++ {
		finalizing := step >= opts.MaxSteps
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			if opts.SessionMaxDuration > 0 {
				return Result{Messages: messages, Usage: usage}, fmt.Errorf("core: session duration limit exceeded (%s)", opts.SessionMaxDuration)
			}
			return Result{Messages: messages, Usage: usage}, ctx.Err()
		}
		// Recompute tool definitions each step so tools registered dynamically
		// (for example deferred MCP tools enabled by tool_search) are visible.
		// On the finalization step tools are disabled and the model is asked
		// for a concise final status instead of another tool call.
		var toolDefs []llm.Tool
		reqSystem := system
		if finalizing {
			reqSystem = strings.TrimRight(system, "\n") + "\n\n" + stepLimitFinalInstruction + "\n"
		} else {
			toolDefs = toolDefinitions(reg, opts.Subagents != nil)
		}
		outbound := maskRequest(re, llm.Request{
			Model:     opts.Model,
			MaxTokens: opts.MaxTokens,
			System:    reqSystem,
			Messages:  messages,
			Tools:     toolDefs,
			Thinking:  opts.Thinking,
		})
		var textDec, thinkDec *redact.StreamDecoder
		onDelta := func(d llm.Delta) {
			if d.Text == "" {
				return
			}
			if d.Type == "thinking" {
				if thinkDec == nil {
					thinkDec = re.StreamDecoder()
				}
				if out := thinkDec.Write(d.Text); out != "" {
					emit(Event{Type: EventThinkingDelta, Delta: out})
				}
				return
			}
			if textDec == nil {
				textDec = re.StreamDecoder()
			}
			if out := textDec.Write(d.Text); out != "" {
				emit(Event{Type: EventTextDelta, Delta: out})
			}
		}
		callStart := time.Now()
		var resp *llm.Response
		if sc, ok := opts.Client.(llm.StreamingClient); ok {
			resp, err = sc.MessagesStream(ctx, outbound, onDelta)
		} else {
			resp, err = opts.Client.Messages(ctx, outbound)
		}
		callDur := time.Since(callStart)
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) && opts.SessionMaxDuration > 0 {
				return Result{Messages: messages, Usage: usage}, fmt.Errorf("core: session duration limit exceeded (%s)", opts.SessionMaxDuration)
			}
			if finalizing && ctx.Err() == nil {
				return stepLimitFallbackResult(re, opts.MaxSteps, messages, usage), nil
			}
			return Result{Messages: messages, Usage: usage}, err
		}
		if textDec != nil {
			if rest := textDec.Flush(); rest != "" {
				emit(Event{Type: EventTextDelta, Delta: rest})
			}
		}
		if thinkDec != nil {
			if rest := thinkDec.Flush(); rest != "" {
				emit(Event{Type: EventThinkingDelta, Delta: rest})
			}
		}
		if reqJSON, err := json.Marshal(outbound); err == nil {
			usage.RequestBytes += len(reqJSON)
		}
		usage = addUsage(usage, resp.Usage)
		usage.ResponseBytes += resp.WireBytes
		usage.DurationMs += callDur.Milliseconds()
		usage = accountCost(usage, opts.Pricing, resp.Usage, callDur)
		totalTokens := usage.TotalTokens
		if totalTokens == 0 {
			totalTokens = usage.InputTokens + usage.OutputTokens
		}
		if opts.SessionMaxTokens > 0 && totalTokens > opts.SessionMaxTokens {
			return Result{Messages: messages, Usage: usage}, fmt.Errorf("core: session token limit exceeded (%d > %d)", totalTokens, opts.SessionMaxTokens)
		}
		if opts.SessionMaxCost > 0 && usage.CostKnown && usage.Cost > opts.SessionMaxCost {
			return Result{Messages: messages, Usage: usage}, fmt.Errorf("core: session cost limit exceeded (%.6f > %.6f %s)", usage.Cost, opts.SessionMaxCost, usage.Currency)
		}
		if finalizing {
			text := re.Unmask(resp.Text())
			if strings.TrimSpace(text) == "" {
				text = stepLimitFallbackText(opts.MaxSteps)
			}
			messages = append(messages, maskMessage(re, llm.Message{
				Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: text}},
			}))
			return Result{Text: text, Messages: messages, Usage: usage}, nil
		}
		// Keep the model-visible (masked) content in history; decode only the
		// values needed for tool execution and final user output.
		maskedAssistant := maskMessage(re, llm.Message{Role: "assistant", Content: resp.Content})
		messages = append(messages, maskedAssistant)

		var toolUses []llm.ContentBlock
		for _, block := range resp.Content {
			if block.Type == "tool_use" {
				toolUses = append(toolUses, block)
			}
		}
		if resp.StopReason == "max_tokens" {
			// Truncated thinking-only responses and partial tool calls carry no
			// replayable turn; drop them so the next prompt starts cleanly.
			if len(toolUses) > 0 || strings.TrimSpace(resp.Text()) == "" {
				messages = messages[:len(messages)-1]
			}
			return Result{Messages: messages, Usage: usage}, fmt.Errorf("core: model response truncated by max-tokens limit (%d); increase max-tokens", opts.MaxTokens)
		}
		if len(toolUses) == 0 {
			text := re.Unmask(resp.Text())
			if strings.TrimSpace(text) == "" {
				return Result{Messages: messages, Usage: usage}, fmt.Errorf("core: model returned no text content")
			}
			return Result{Text: text, Messages: messages, Usage: usage}, nil
		}

		results := make([]llm.ContentBlock, len(toolUses))
		allAgents := len(toolUses) > 0
		for _, call := range toolUses {
			if call.Name != "agent" {
				allAgents = false
				break
			}
		}
		if allAgents && opts.MaxParallelSubagents > 1 && len(toolUses) > 1 && opts.Approver == nil {
			sem := make(chan struct{}, opts.MaxParallelSubagents)
			var wg sync.WaitGroup
			for i, call := range toolUses {
				i, call := i, call
				wg.Add(1)
				go func() {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					decoded := call
					decoded.Input = unmaskJSON(re, call.Input)
					results[i] = executeTool(ctx, opts, reg, decoded)
				}()
			}
			wg.Wait()
			for i, call := range toolUses {
				result := results[i]
				if result.IsError {
					emit(Event{Type: EventError, Tool: call.Name, Output: result.Content, IsError: true})
				}
				emit(Event{Type: EventToolEnd, Tool: call.Name, Output: result.Content, IsError: result.IsError})
				result.Content = re.Mask(result.Content)
				results[i] = result
			}
		} else {
			for i, call := range toolUses {
				decoded := call
				decoded.Input = unmaskJSON(re, call.Input)
				result := executeTool(ctx, opts, reg, decoded)
				if result.IsError {
					emit(Event{Type: EventError, Tool: call.Name, Output: result.Content, IsError: true})
				}
				emit(Event{Type: EventToolEnd, Tool: call.Name, Output: result.Content, IsError: result.IsError})
				result.Content = re.Mask(result.Content)
				results[i] = result
			}
		}
		messages = append(messages, llm.Message{Role: "user", Content: results})
	}
	return stepLimitFallbackResult(re, opts.MaxSteps, messages, usage), nil
}

// stepLimitFallbackText is a normal assistant status message used when the
// finalization response is empty or unavailable; it is not an execution error.
func stepLimitFallbackText(maxSteps int) string {
	return fmt.Sprintf("Stopped at the step limit (%d). Partial work is preserved in the transcript; send another message (for example \"continue\") to continue.", maxSteps)
}

func stepLimitFallbackResult(re *redact.Engine, maxSteps int, messages []llm.Message, usage Usage) Result {
	text := stepLimitFallbackText(maxSteps)
	messages = append(messages, maskMessage(re, llm.Message{
		Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: text}},
	}))
	return Result{Text: text, Messages: messages, Usage: usage}
}

// validateAttachments checks image attachments and model input capabilities.
func validateAttachments(opts Options) error {
	if len(opts.Attachments) == 0 {
		return nil
	}
	for _, b := range opts.Attachments {
		if b.Type != "image" {
			return fmt.Errorf("core: unsupported attachment type %q", b.Type)
		}
		if strings.TrimSpace(b.MediaType) == "" {
			return fmt.Errorf("core: image attachment missing media type")
		}
		if strings.TrimSpace(b.Data) == "" {
			return fmt.Errorf("core: image attachment missing data")
		}
		decoded, err := base64.StdEncoding.DecodeString(b.Data)
		if err != nil {
			return fmt.Errorf("core: image attachment invalid base64: %w", err)
		}
		if len(decoded) > llm.MaxImageBytes {
			return fmt.Errorf("core: image attachment exceeds %d bytes", llm.MaxImageBytes)
		}
	}
	if len(opts.ModelInput) > 0 {
		hasImage := false
		for _, in := range opts.ModelInput {
			if strings.EqualFold(strings.TrimSpace(in), "image") {
				hasImage = true
				break
			}
		}
		if !hasImage {
			return fmt.Errorf("core: model %s does not support image input (input: %s)", opts.Model, strings.Join(opts.ModelInput, ", "))
		}
	}
	return nil
}

// PreviewRequest builds the first provider request for prompt with the same
// system prompt, history, tools and redaction as Run, without sending it.
func PreviewRequest(opts Options, prompt string) (llm.Request, error) {
	if strings.TrimSpace(prompt) == "" {
		return llm.Request{}, fmt.Errorf("core: empty prompt")
	}
	if opts.WorkDir == "" {
		opts.WorkDir = "."
	}
	workDir, err := filepath.Abs(opts.WorkDir)
	if err != nil {
		return llm.Request{}, fmt.Errorf("core: resolve workdir: %w", err)
	}
	if strings.TrimSpace(opts.Model) == "" {
		return llm.Request{}, fmt.Errorf("core: missing model")
	}
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = defaultMaxTokens
	}
	if opts.Mode == "" {
		opts.Mode = PermissionChat
	}
	if err := validateAttachments(opts); err != nil {
		return llm.Request{}, err
	}
	reg := opts.Registry
	if reg == nil {
		reg = tools.NewBuiltins()
	}
	re := opts.Redaction
	if re == nil {
		re = redact.NewDefault()
	}
	system := opts.SystemPrompt
	if system == "" {
		system = buildSystemPrompt(workDir, opts.NoContextFiles)
	}
	if strings.TrimSpace(opts.AppendSystemPrompt) != "" {
		system = strings.TrimRight(system, "\n") + "\n\n" + opts.AppendSystemPrompt + "\n"
	}
	toolDefs := toolDefinitions(reg, opts.Subagents != nil)
	messages := make([]llm.Message, 0, len(opts.History)+1)
	for _, msg := range opts.History {
		messages = append(messages, maskMessage(re, msg))
	}
	var userContent any = re.Mask(prompt)
	if len(opts.Attachments) > 0 {
		blocks := make([]llm.ContentBlock, 0, len(opts.Attachments)+1)
		blocks = append(blocks, llm.ContentBlock{Type: "text", Text: re.Mask(prompt)})
		blocks = append(blocks, opts.Attachments...)
		userContent = blocks
	}
	messages = append(messages, llm.Message{Role: "user", Content: userContent})
	return maskRequest(re, llm.Request{
		Model:     opts.Model,
		MaxTokens: opts.MaxTokens,
		System:    system,
		Messages:  messages,
		Tools:     toolDefs,
		Thinking:  opts.Thinking,
	}), nil
}

// executeTool checks permissions and runs one tool_use block.
func executeTool(ctx context.Context, opts Options, reg *tools.Registry, call llm.ContentBlock) (result llm.ContentBlock) {
	result = llm.ContentBlock{
		Type:      "tool_result",
		ToolUseID: call.ID,
	}
	if opts.OnEvent != nil {
		opts.OnEvent(Event{Type: EventToolStart, Tool: call.Name, Input: string(call.Input)})
	}
	resource := tools.CallResource(call.Name, call.Input)
	out := authorizeToolDetailed(ctx, opts, call, resource)
	defer func() {
		recordToolAudit(opts, call, resource, out, result)
	}()
	if out.err != nil {
		result.Content = truncateToolOutput("permission denied: " + out.err.Error())
		result.IsError = true
		return result
	}
	if !out.allowed {
		result.Content = truncateToolOutput(out.denial)
		result.IsError = true
		return result
	}
	if call.Name == "agent" && opts.Subagents != nil {
		var in struct {
			Prompt string `json:"prompt"`
			Role   string `json:"role"`
			Model  string `json:"model"`
		}
		if err := json.Unmarshal(call.Input, &in); err != nil || strings.TrimSpace(in.Prompt) == "" {
			result.Content = "subagent error: prompt is required"
			result.IsError = true
			return result
		}
		textOut, serr := opts.Subagents(ctx, SubagentRequest{
			Role: in.Role, Model: in.Model, Prompt: in.Prompt, ParentModel: opts.Model,
		})
		if serr != nil {
			result.Content = truncateToolOutput("subagent error: " + serr.Error())
			result.IsError = true
			return result
		}
		result.Content = truncateToolOutput(textOut)
		if opts.OnEvent != nil {
			opts.OnEvent(Event{Type: EventToolEnd, Tool: call.Name, Output: result.Content})
		}
		return result
	}
	toolOut, err := reg.ExecuteWithPolicy(tools.WithLimits(ctx, opts.ToolLimits), opts.WorkDir, call.Name, call.Input, out.policy)
	if err != nil {
		result.Content = truncateToolOutput("tool error: " + err.Error())
		result.IsError = true
		return result
	}
	result.Content = truncateToolOutput(toolOut.Output)
	result.IsError = toolOut.IsError
	return result
}

type authOutcome struct {
	allowed  bool
	policy   tools.Policy
	denial   string
	rule     string
	approver string
	code     string
	err      error
}

func recordToolAudit(opts Options, call llm.ContentBlock, resource string, out authOutcome, result llm.ContentBlock) {
	if opts.Audit == nil {
		return
	}
	decision := "ok"
	code := out.code
	if out.err != nil || !out.allowed {
		decision = "deny"
		if code == "" {
			code = "permission_denied"
		}
	} else if result.IsError {
		decision = "error"
		if code == "" {
			code = "tool_error"
		}
	}
	actor := opts.AuditActor
	if actor == "" {
		actor = "main"
	}
	_ = opts.Audit.Record(audit.Entry{
		Kind:           "tool_call",
		Session:        opts.SessionID,
		Actor:          actor,
		Tool:           call.Name,
		ResourceDigest: audit.Digest(strings.TrimSpace(resource)),
		ArgsDigest:     audit.NormalizeArgs(call.Input),
		Workspace:      audit.Digest(opts.WorkDir),
		Mode:           string(opts.Mode),
		Rule:           out.rule,
		Decision:       decision,
		Approver:       out.approver,
		Code:           code,
	})
}

// authorizeTool applies full-access, explicit rules, mode policy, and the
// interactive approver in a deterministic fail-closed order.
func authorizeTool(ctx context.Context, opts Options, call llm.ContentBlock, resource string) (bool, tools.Policy, string, error) {
	out := authorizeToolDetailed(ctx, opts, call, resource)
	return out.allowed, out.policy, out.denial, out.err
}

func authorizeToolDetailed(ctx context.Context, opts Options, call llm.ContentBlock, resource string) authOutcome {
	if opts.ManagedPolicy != nil {
		if ok, code := opts.ManagedPolicy.Check(call.Name, resource); !ok {
			return authOutcome{policy: tools.StrictPolicy(), denial: fmt.Sprintf("permission denied: managed policy (%s) for %s", code, call.Name), rule: "managed", approver: "managed", code: code}
		}
		if err := opts.ManagedPolicy.RunHook(ctx, call.Name, resource, call.Input, opts.WorkDir, string(opts.Mode)); err != nil {
			return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: " + err.Error(), rule: "managed-hook", approver: "managed", code: "managed_hook_denied"}
		}
	}
	if opts.Mode == PermissionFullAccess {
		return authOutcome{allowed: true, policy: tools.AllowAllPolicy(), rule: "mode:full-access", approver: "full-access"}
	}
	if opts.Permissions != nil {
		effect, rule, matched := opts.Permissions.Decide(call.Name, resource)
		if matched {
			switch effect {
			case perm.Deny:
				return authOutcome{policy: tools.StrictPolicy(), denial: fmt.Sprintf("permission denied: rule %s denies %s %s", rule.Source, call.Name, resource), rule: rule.Source, approver: "rule", code: "rule_deny"}
			case perm.Allow:
				return authOutcome{allowed: true, policy: tools.ApprovedPolicy(), rule: rule.Source, approver: "rule"}
			case perm.Ask:
				return askApprovalDetailed(ctx, opts, call, resource)
			}
		}
	}
	if modeAllows(opts.Mode, call.Name) {
		return authOutcome{allowed: true, policy: tools.StrictPolicy(), rule: "mode:" + string(opts.Mode), approver: "mode"}
	}
	return askApprovalDetailed(ctx, opts, call, resource)
}

func askApprovalDetailed(ctx context.Context, opts Options, call llm.ContentBlock, resource string) authOutcome {
	if opts.Approver == nil {
		return authOutcome{
			policy: tools.StrictPolicy(),
			denial: fmt.Sprintf("permission denied: %s requires explicit approval in mode %s (use --full-access/--yolo or we perm allow)", call.Name, opts.Mode),
			rule:   "mode:" + string(opts.Mode),
			code:   "approval_required",
		}
	}
	decision, err := opts.Approver.Approve(ctx, ApprovalRequest{
		Tool:     call.Name,
		Resource: resource,
		WorkDir:  opts.WorkDir,
		Mode:     opts.Mode,
		Input:    string(call.Input),
	})
	if err != nil {
		return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: approval error: " + err.Error(), rule: "approver", code: "approval_error"}
	}
	switch decision {
	case ApprovalOnce:
		return authOutcome{allowed: true, policy: tools.ApprovedPolicy(), rule: "approval:once", approver: "user"}
	case ApprovalSession, ApprovalProject, ApprovalGlobal:
		scope := perm.Session
		label := "session"
		switch decision {
		case ApprovalProject:
			scope = perm.Project
			label = "project"
		case ApprovalGlobal:
			scope = perm.User
			label = "global"
		}
		if opts.Permissions != nil {
			if _, err := opts.Permissions.Grant(scope, call.Name, resource, perm.Allow); err != nil {
				return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: store rule: " + err.Error(), rule: "approval:" + label, code: "store_error"}
			}
		}
		return authOutcome{allowed: true, policy: tools.ApprovedPolicy(), rule: "approval:" + label, approver: "user"}
	case ApprovalShellSession, ApprovalShellProject:
		scope := perm.Session
		label := "shell-session"
		if decision == ApprovalShellProject {
			scope = perm.Project
			label = "shell-project"
		}
		if opts.Permissions != nil {
			if _, err := opts.Permissions.Grant(scope, call.Name, "*", perm.Allow); err != nil {
				return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: store shell rule: " + err.Error(), rule: "approval:" + label, code: "store_error"}
			}
		}
		return authOutcome{allowed: true, policy: tools.ApprovedPolicy(), rule: "approval:" + label, approver: "user"}
	case ApprovalDirOnce:
		return authOutcome{allowed: true, policy: tools.ApprovedPolicy(), rule: "approval:dir-once", approver: "user"}
	case ApprovalDirSession, ApprovalDirProject, ApprovalDirGlobal:
		scope := perm.Session
		label := "dir-session"
		switch decision {
		case ApprovalDirProject:
			scope = perm.Project
			label = "dir-project"
		case ApprovalDirGlobal:
			scope = perm.User
			label = "dir-global"
		}
		if opts.Permissions == nil {
			return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: directory grant requires permission store", rule: "approval:" + label, code: "store_missing"}
		}
		pattern, allowTools, ok := DirectoryGrantPlan(opts.WorkDir, call.Name, resource)
		if !ok {
			return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: directory grants are only available for path read/write tools", rule: "approval:" + label, code: "dir_grant_invalid"}
		}
		for _, tool := range allowTools {
			if _, err := opts.Permissions.Grant(scope, tool, pattern, perm.Allow); err != nil {
				return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: store directory rule: " + err.Error(), rule: "approval:" + label, code: "store_error"}
			}
		}
		return authOutcome{allowed: true, policy: tools.ApprovedPolicy(), rule: "approval:" + label, approver: "user"}
	default:
		return authOutcome{policy: tools.StrictPolicy(), denial: fmt.Sprintf("permission denied: %s %s rejected by user", call.Name, resource), rule: "approval", approver: "user", code: "user_rejected"}
	}
}

// DirectoryCapability reports the directory-subtree capability for a tool:
// "read" for read/grep/find/ls, "write" for write/edit, or "" otherwise.
func DirectoryCapability(tool string) string {
	switch tool {
	case "read", "grep", "find", "ls":
		return "read"
	case "write", "edit":
		return "write"
	default:
		return ""
	}
}

// DirectoryGrantPlan normalizes a tool call resource into a directory glob
// pattern ("dir/**", or "*" for the workspace root) and the list of tools
// sharing that capability. Read grants cover read/grep/find/ls; write grants
// cover write/edit. Other tools cannot receive directory grants.
func DirectoryGrantPlan(workDir, tool, resource string) (pattern string, allowTools []string, ok bool) {
	switch DirectoryCapability(tool) {
	case "read":
		allowTools = []string{"read", "grep", "find", "ls"}
	case "write":
		allowTools = []string{"write", "edit"}
	default:
		return "", nil, false
	}
	if workDir == "" {
		workDir = "."
	}
	res := strings.TrimSpace(resource)
	if res == "" {
		res = "."
	}
	res = filepath.ToSlash(filepath.Clean(res))
	dir := res
	// For a concrete file inside workDir, grant the containing directory; for
	// directories (ls/grep path, existing dir) grant the directory itself.
	full := res
	if !filepath.IsAbs(res) {
		full = filepath.Join(workDir, filepath.FromSlash(res))
	}
	if info, err := os.Stat(full); err == nil {
		if !info.IsDir() {
			dir = filepath.ToSlash(filepath.Dir(res))
		}
	} else if tool != "ls" && filepath.Ext(res) != "" {
		dir = filepath.ToSlash(filepath.Dir(res))
	}
	dir = strings.TrimPrefix(dir, "./")
	dir = strings.TrimSuffix(dir, "/")
	if dir == "." || dir == "" || dir == "/" {
		return "*", allowTools, true
	}
	return dir + "/**", allowTools, true
}

// modeAllows enforces non-interactive mode policy when no rule matches.
func modeAllows(mode PermissionMode, name string) bool {
	switch name {
	case "read", "grep", "find", "ls":
		return mode == PermissionAsk || mode == PermissionAcceptEdits || mode == PermissionFullAccess
	case "write", "edit":
		return mode == PermissionAcceptEdits || mode == PermissionFullAccess
	case "bash":
		return mode == PermissionFullAccess
	default:
		// Unknown/extension tools require explicit rules or approval.
		return false
	}
}

// toolDefinitions converts registry entries to LLM tool schemas.
func toolDefinitions(reg *tools.Registry, includeAgent bool) []llm.Tool {
	names := reg.SortedNames()
	out := make([]llm.Tool, 0, len(names))
	for _, name := range names {
		tool, ok := reg.Get(name)
		if !ok {
			continue
		}
		out = append(out, llm.Tool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.Schema,
		})
	}
	if includeAgent {
		out = append(out, llm.Tool{
			Name:        "agent",
			Description: "Spawn a subagent for a focused subtask. Optional role (agents/*.md) and model override; by default inherits the current model.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"prompt": map[string]any{"type": "string", "description": "Task for the subagent."},
					"role":   map[string]any{"type": "string", "description": "Optional role name from agents/*.md."},
					"model":  map[string]any{"type": "string", "description": "Optional model override provider/model[:thinking]."},
				},
				"required": []any{"prompt"},
			},
		})
	}
	return out
}

// buildSystemPrompt returns the default coding-agent instructions plus any
// AGENTS.md/CLAUDE.md context files found from workDir upwards.
func buildSystemPrompt(workDir string, noContext bool) string {
	var b strings.Builder
	b.WriteString("You are we, a lightweight coding agent working in a terminal.\n")
	b.WriteString("Use the provided tools to inspect and modify files. Read files before editing them; ")
	b.WriteString("keep changes minimal and verify work with tests or commands when useful.\n")
	b.WriteString("When the task is complete, reply with a concise summary of what you did.\n")
	b.WriteString("Working directory: ")
	b.WriteString(workDir)
	b.WriteString("\n")
	if noContext {
		return b.String()
	}
	context := loadContextFiles(workDir)
	if context != "" {
		b.WriteString("\n# Project instructions\n")
		b.WriteString(context)
		b.WriteString("\n")
	}
	return b.String()
}

// loadContextFiles reads AGENTS.md/CLAUDE.md from workDir and its parents.
func loadContextFiles(workDir string) string {
	var parts []string
	seen := map[string]bool{}
	dir := workDir
	for {
		for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
			path := filepath.Join(dir, name)
			if seen[path] {
				continue
			}
			seen[path] = true
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if len(data) > 0 {
				parts = append(parts, string(data))
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	text := strings.Join(parts, "\n\n")
	if len(text) > maxContextBytes {
		text = text[:maxContextBytes] + "\n...[truncated]"
	}
	return text
}

func truncateToolOutput(s string) string {
	if len(s) <= maxToolOutput {
		return s
	}
	cut := maxToolOutput
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "\n...[truncated]"
}

func findUsageInt(raw map[string]any, keys ...string) int {
	var walk func(v any, depth int) (int, bool)
	walk = func(v any, depth int) (int, bool) {
		if depth > 4 {
			return 0, false
		}
		m, ok := v.(map[string]any)
		if !ok {
			return 0, false
		}
		for _, k := range keys {
			if val, ok := m[k]; ok {
				switch n := val.(type) {
				case float64:
					return int(n), true
				case int:
					return n, true
				case int64:
					return int(n), true
				case uint64:
					return int(n), true
				case json.Number:
					if x, err := n.Int64(); err == nil {
						return int(x), true
					}
				}
			}
		}
		for _, val := range m {
			if n, ok := walk(val, depth+1); ok {
				return n, true
			}
		}
		return 0, false
	}
	n, _ := walk(raw, 0)
	return n
}

func hasUsageKey(raw map[string]any, key string) bool {
	if _, ok := raw[key]; ok {
		return true
	}
	for _, v := range raw {
		if m, ok := v.(map[string]any); ok {
			if hasUsageKey(m, key) {
				return true
			}
		}
	}
	return false
}

func usageCounts(raw map[string]any) (in, out, cached, cacheWrite int) {
	in = findUsageInt(raw, "input_tokens", "prompt_tokens", "promptTokenCount")
	out = findUsageInt(raw, "output_tokens", "completion_tokens", "candidatesTokenCount")
	cached = findUsageInt(raw, "cache_read_input_tokens", "cache_read_tokens", "prompt_cache_hit_tokens", "cached_tokens", "cachedContentTokenCount")
	cacheWrite = findUsageInt(raw, "cache_creation_input_tokens", "cache_write_tokens", "cache_creation_tokens")
	return
}

func accountCost(u Usage, p Pricing, raw map[string]any, dur time.Duration) Usage {
	if !p.Configured() {
		return u
	}
	in, out, cached, cacheWrite := usageCounts(raw)
	billableIn := in
	// OpenAI/DeepSeek prompt_tokens include cached tokens; Anthropic
	// input_tokens exclude cache_* counters, so only subtract when the
	// provider reports prompt_tokens-style totals.
	if cached > 0 && hasUsageKey(raw, "prompt_tokens") {
		billableIn -= cached
		if billableIn < 0 {
			billableIn = 0
		}
	}
	cost := (float64(billableIn)*p.InputCost + float64(out)*p.OutputCost +
		float64(cached)*p.CacheReadCost + float64(cacheWrite)*p.CacheWriteCost) / 1e6
	var kwh float64
	if p.EnergyJPerToken > 0 {
		if total := energyTokenCount(raw, in, out, cached, cacheWrite); total > 0 {
			kwh = float64(total) * p.EnergyJPerToken / 3_600_000
		}
	} else if p.PowerWatts > 0 && dur > 0 {
		kwh = p.PowerWatts * dur.Seconds() / 3_600_000
	}
	if kwh > 0 {
		u.EnergyKWh += kwh
		if p.EnergyPriceKWh > 0 {
			cost += kwh * p.EnergyPriceKWh
		}
	}
	if p.HasMonetaryTariff() {
		u.Cost += cost
		u.CostKnown = true
	}
	u.Currency = p.CurrencyOrDefault()
	return u
}

// energyTokenCount returns the total processed tokens for one call: input
// (including cached input once, without double counting) plus output.
func energyTokenCount(raw map[string]any, in, out, cached, cacheWrite int) int {
	if len(raw) == 0 {
		return in + out
	}
	prompt := in
	if hasUsageKey(raw, "prompt_tokens") {
		if cached > prompt {
			prompt = cached
		}
	} else {
		prompt = in + cached + cacheWrite
	}
	total := prompt + out
	if total == 0 {
		total = findUsageInt(raw, "total_tokens", "totalTokenCount")
	}
	return total
}

func addUsage(dst Usage, raw map[string]any) Usage {
	if len(raw) == 0 {
		return dst
	}
	in, out, _, _ := usageCounts(raw)
	total := findUsageInt(raw, "total_tokens", "totalTokenCount")
	if total == 0 {
		total = in + out
	}
	dst.InputTokens += in
	dst.OutputTokens += out
	dst.TotalTokens += total
	return dst
}

// maskRequest returns a copy of req with sensitive text replaced by placeholders
// in the provider-facing representation (escaped markers decoded literally).
func maskRequest(re *redact.Engine, req llm.Request) llm.Request {
	if re == nil || !re.Enabled() {
		return req
	}
	out := req
	out.System = re.MaskForProvider(req.System)
	if len(req.Messages) > 0 {
		out.Messages = make([]llm.Message, len(req.Messages))
		for i, msg := range req.Messages {
			out.Messages[i] = maskMessageProvider(re, msg)
		}
	}
	if len(req.Tools) > 0 {
		out.Tools = make([]llm.Tool, len(req.Tools))
		for i, t := range req.Tools {
			t.Description = re.MaskForProvider(t.Description)
			out.Tools[i] = t
		}
	}
	return out
}

func maskMessage(re *redact.Engine, msg llm.Message) llm.Message {
	return maskMessageWith(re, msg, false)
}

func maskMessageProvider(re *redact.Engine, msg llm.Message) llm.Message {
	return maskMessageWith(re, msg, true)
}

func maskMessageWith(re *redact.Engine, msg llm.Message, provider bool) llm.Message {
	mask := re.Mask
	if provider {
		mask = re.MaskForProvider
	}
	out := msg
	switch content := msg.Content.(type) {
	case string:
		out.Content = mask(content)
	case []llm.ContentBlock:
		blocks := make([]llm.ContentBlock, len(content))
		for i, b := range content {
			if b.Text != "" {
				b.Text = mask(b.Text)
			}
			if b.Thinking != "" {
				b.Thinking = mask(b.Thinking)
			}
			if b.Content != "" {
				b.Content = mask(b.Content)
			}
			if len(b.Input) > 0 {
				b.Input = maskJSONWith(re, b.Input, mask)
			}
			blocks[i] = b
		}
		out.Content = blocks
	}
	return out
}

func maskJSON(re *redact.Engine, raw json.RawMessage) json.RawMessage {
	return maskJSONWith(re, raw, re.Mask)
}

func maskJSONWith(re *redact.Engine, raw json.RawMessage, fn func(string) string) json.RawMessage {
	if re == nil || !re.Enabled() || len(raw) == 0 {
		return raw
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return json.RawMessage(fn(string(raw)))
	}
	value = mapJSONStrings(value, fn)
	data, err := json.Marshal(value)
	if err != nil {
		return raw
	}
	return data
}

func unmaskJSON(re *redact.Engine, raw json.RawMessage) json.RawMessage {
	if re == nil || !re.Enabled() || len(raw) == 0 {
		return raw
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return json.RawMessage(re.Unmask(string(raw)))
	}
	value = mapJSONStrings(value, re.Unmask)
	data, err := json.Marshal(value)
	if err != nil {
		return raw
	}
	return data
}

func mapJSONStrings(value any, fn func(string) string) any {
	switch v := value.(type) {
	case string:
		return fn(v)
	case []any:
		for i := range v {
			v[i] = mapJSONStrings(v[i], fn)
		}
		return v
	case map[string]any:
		for k, item := range v {
			v[k] = mapJSONStrings(item, fn)
		}
		return v
	default:
		return value
	}
}

// EOF: "loop.go"
