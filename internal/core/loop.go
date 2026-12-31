// File: "loop.go"

package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/redact"
)

type runner struct{}

// Run executes one user prompt through the tool-using agent loop.
func Run(ctx context.Context, opts Options, prompt string) (Result, error) {
	return runner{}.Run(ctx, opts, prompt)
}

// Run implements Loop using a fresh stateful Agent (compatibility wrapper).
func (runner) Run(ctx context.Context, opts Options, prompt string) (Result, error) {
	agent, err := NewAgent(opts)
	if err != nil {
		return Result{}, err
	}
	return agent.Run(ctx, prompt, opts.Attachments)
}

// stepLimitFallbackText is a normal assistant status message used when the
// finalization response is empty or unavailable; it is not an execution error.
func stepLimitFallbackText(maxSteps int) string {
	return fmt.Sprintf("Stopped at the step limit (%d). Partial work is preserved in the transcript; send another message (for example \"continue\") to continue.", maxSteps)
}

// finalizationCauseText describes why the step-limit finalization fell back to
// the status message (empty response or provider error) so the cause stays
// observable in the transcript instead of being silently discarded.
func finalizationCauseText(cause string, causeErr error) string {
	switch cause {
	case finalizationCauseEmptyResponse:
		return "The final summary request returned an empty response."
	case finalizationCauseProviderError:
		if causeErr != nil {
			return fmt.Sprintf("The final summary request failed: provider error: %v.", causeErr)
		}
		return "The final summary request failed: provider error."
	}
	return ""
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
	return PreviewRequestContext(context.Background(), opts, prompt)
}

// PreviewRequestContext applies request additions with the caller deadline.
func PreviewRequestContext(ctx context.Context, opts Options, prompt string) (llm.Request, error) {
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
		opts.MaxTokens = DefaultMaxTokens
	}
	if opts.Mode == "" {
		opts.Mode = PermissionChat
	}
	if err := validateAttachments(opts); err != nil {
		return llm.Request{}, err
	}
	reg := opts.Registry
	if reg == nil {
		reg = tools.NewDefaultBuiltins()
	}
	re := opts.Redaction
	if re == nil {
		re = redact.NewDefault()
	}
	re.SetWorkspace(workDir)
	system := buildAgentSystemPrompt(workDir, opts, re, reg)
	toolDefs := toolDefinitions(reg, opts.Subagents != nil)
	messages := make([]llm.Message, 0, len(opts.History)+1)
	for _, msg := range opts.History {
		messages = append(messages, unmaskMessage(re, msg))
	}
	agent := Agent{opts: opts, re: re, messages: messages}
	agent.opts.ExtensionEvent = nil // Preview must not announce an actual compaction.
	extended, err := agent.extendPrompt(ctx, prompt, len(opts.Attachments))
	if err != nil {
		return llm.Request{}, err
	}
	agent.messages = append(agent.messages, agent.userMessage(extended, opts.Attachments))
	agent.inputAdded = extended != prompt
	if len(opts.RequestAppenders) > 0 {
		if err := agent.compactIfNeeded(ctx, nil); err != nil {
			return llm.Request{}, err
		}
	}
	messages = agent.messages
	req := llm.Request{
		Model:     opts.Model,
		MaxTokens: opts.MaxTokens,
		System:    system,
		Messages:  messages,
		Tools:     toolDefs,
		Thinking:  opts.Thinking,
	}
	if _, err := agent.extendRequest(ctx, &req, 0); err != nil {
		return llm.Request{}, err
	}
	if re == nil || !re.Enabled() {
		return req, nil
	}
	req = maskExplicitRequest(re, req)
	return maskRequestCandidates(re, req, nil), nil
}

// beginToolCall emits the start events and extension hooks for one tool call
// and returns its normalized resource string.
func beginToolCall(opts Options, call llm.ContentBlock) string {
	if opts.OnEvent != nil {
		opts.OnEvent(Event{Type: EventToolStart, Tool: call.Name, Input: string(call.Input)})
	}
	resource := tools.CallResource(call.Name, call.Input)
	emitExtension(opts, "tool_call", map[string]any{"tool": call.Name, "input": string(call.Input)})
	emitExtension(opts, "tool_execution_start", map[string]any{"tool": call.Name, "input": string(call.Input)})
	return resource
}

// executeTool checks permissions and runs one tool_use block. nextSubagent,
// when non-nil, allocates the identifier and event sink of an "agent" tool
// call (the parent loop owns the identifier counter).
func executeTool(ctx context.Context, opts Options, reg *tools.Registry, call llm.ContentBlock, nextSubagent func() (string, func(Event))) llm.ContentBlock {
	resource := beginToolCall(opts, call)
	out := authorizeToolDetailed(ctx, opts, reg, call, resource)
	return executeAuthorizedTool(ctx, opts, reg, call, resource, out, nextSubagent)
}

// toolAvailabilityDenial reports a fail-closed denial for a tool that is
// registered but unavailable in the current tool set, so callers never prompt
// the user for a tool the model could not have been offered.
func toolAvailabilityDenial(reg *tools.Registry, name string) (string, bool) {
	if reg == nil {
		return "", false
	}
	reason := reg.DisabledReason(name)
	if reason == "" {
		return "", false
	}
	return fmt.Sprintf("tool disabled: %s (%s)", name, reason), true
}

// executeAuthorizedTool runs one already-authorized tool call, recording audit
// and extension result events. Splitting authorization from execution lets the
// parallel subagent batch ask approvals sequentially before launching workers.
func executeAuthorizedTool(ctx context.Context, opts Options, reg *tools.Registry, call llm.ContentBlock, resource string, out authOutcome, nextSubagent func() (string, func(Event))) (result llm.ContentBlock) {
	result = llm.ContentBlock{
		Type:      "tool_result",
		ToolUseID: call.ID,
	}
	defer func() {
		recordToolAudit(opts, call, resource, out, result)
		payload := map[string]any{"tool": call.Name, "output": result.Content, "is_error": result.IsError}
		emitExtension(opts, "tool_execution_update", payload)
		emitExtension(opts, "tool_result", payload)
		emitExtension(opts, "tool_execution_end", payload)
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
		textOut, serr := opts.Subagents(ctx, newSubagentRequest(opts, in.Role, in.Model, in.Prompt, nextSubagent))
		if serr != nil {
			result.Content = truncateToolOutput("subagent error: " + serr.Error())
			result.IsError = true
			return result
		}
		result.Content = truncateToolOutput(textOut)
		// The batch loop emits the single tool_end event with the measured
		// duration; emitting another one here duplicated tool_result records.
		return result
	}
	toolOut, err := reg.ExecuteWithPolicy(tools.WithLimits(ctx, opts.ToolLimits), opts.WorkDir, call.Name, call.Input, withToolPathOptions(out.policy, opts))
	if err != nil {
		result.Content = truncateToolOutput("tool error: " + err.Error())
		result.IsError = true
		return result
	}
	result.Content = truncateToolOutput(toolOut.Output)
	result.IsError = toolOut.IsError
	return result
}

// withToolPathOptions applies path-handling options from Options to the
// per-call guard policy before tool execution.
func withToolPathOptions(pol tools.Policy, opts Options) tools.Policy {
	pol.DisableExpandHome = opts.DisableToolHomeExpansion
	return pol
}

// newSubagentRequest builds the runner request for one "agent" tool call,
// assigning the subagent identifier and the event sink that forwards subagent
// events to Options.SubagentEvents.
func newSubagentRequest(opts Options, role, model, prompt string, nextSubagent func() (string, func(Event))) SubagentRequest {
	req := SubagentRequest{
		Role: role, Model: model, Prompt: prompt, ParentModel: opts.Model,
		ReportUsage: opts.SubagentUsage, ToolFilters: opts.ToolFilters,
	}
	if nextSubagent != nil {
		req.ID, req.Emit = nextSubagent()
	}
	return req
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
		CallIDDigest:   audit.Digest(call.ID),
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
	out := authorizeToolDetailed(ctx, opts, nil, call, resource)
	return out.allowed, out.policy, out.denial, out.err
}

func authorizeToolDetailed(ctx context.Context, opts Options, reg *tools.Registry, call llm.ContentBlock, resource string) authOutcome {
	// A registered tool that the active tool set does not offer right now (for
	// example web tools after /web off during a run) is rejected fail-closed
	// before any approval prompt (TD-014).
	if denial, blocked := toolAvailabilityDenial(reg, call.Name); blocked {
		return authOutcome{policy: tools.StrictPolicy(), denial: denial, rule: "toolset", approver: "toolset", code: "tool_disabled"}
	}
	if opts.ManagedPolicy != nil {
		if ok, code := opts.ManagedPolicy.Check(call.Name, resource); !ok {
			return authOutcome{policy: tools.StrictPolicy(), denial: fmt.Sprintf("permission denied: managed policy (%s) for %s", code, call.Name), rule: "managed", approver: "managed", code: code}
		}
		if err := opts.ManagedPolicy.RunHook(ctx, call.Name, resource, call.Input, opts.WorkDir, string(opts.Mode)); err != nil {
			return authOutcome{policy: tools.StrictPolicy(), denial: "permission denied: " + err.Error(), rule: "managed-hook", approver: "managed", code: "managed_hook_denied"}
		}
	}
	base := baseAuthorization(opts, call, resource)
	if base.denial != "" {
		return base
	}
	if len(opts.ToolFilters) > 0 {
		if reg != nil && (call.Name != "agent" || opts.Subagents == nil) {
			if _, ok := reg.Get(call.Name); !ok {
				return authOutcome{denial: "permission denied: unknown tool", code: "unknown_tool"}
			}
		}
		return filterAuthorization(ctx, opts, call, resource, base)
	}
	if base.allowed {
		return base
	}
	return askApprovalDetailed(ctx, opts, call, resource)
}

// baseAuthorization defers any prompt until all filters have run.
func baseAuthorization(opts Options, call llm.ContentBlock, resource string) authOutcome {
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
				return authOutcome{}
			}
		}
	}
	if modeAllows(opts.Mode, call.Name) {
		return authOutcome{allowed: true, policy: tools.StrictPolicy(), rule: "mode:" + string(opts.Mode), approver: "mode"}
	}
	return authOutcome{}
}

// filterAuthorization never promotes an already allowed call to a wider policy.
func filterAuthorization(ctx context.Context, opts Options, call llm.ContentBlock, resource string, base authOutcome) authOutcome {
	mask := opts.Redaction
	if !mask.Enabled() {
		mask = redact.NewDefault()
	}
	id, name, target := mask.Mask(call.ID), mask.Mask(call.Name), mask.Mask(resource)
	ask := ""
	for _, filter := range opts.ToolFilters {
		action := checkFilter(ctx, filter, id, name, target)
		if ctx.Err() != nil {
			action = ""
		}
		switch action {
		case "pass":
		case "ask":
			if ask == "" {
				ask = filter.Name
			}
		case "block":
			return filterDenial(filter.Name, "filter_blocked")
		default:
			return filterDenial(filter.Name, "filter_failed")
		}
	}
	if ask == "" {
		if base.allowed {
			return base
		}
		return askApprovalDetailed(ctx, opts, call, resource)
	}
	if opts.Approver == nil {
		return filterDenial(ask, "filter_approval_required")
	}
	decision, err := opts.Approver.Approve(ctx, ApprovalRequest{Tool: call.Name, Resource: resource, Input: string(call.Input), WorkDir: opts.WorkDir, Mode: opts.Mode, Reason: ask, OnceOnly: true})
	if err != nil || ctx.Err() != nil || decision != ApprovalOnce {
		return filterDenial(ask, "filter_approval_denied")
	}
	if !base.allowed {
		base.policy = tools.ApprovedPolicy()
	}
	base.allowed = true
	base.rule = "filter:" + ask
	base.approver = "user"
	return base
}

func checkFilter(ctx context.Context, f ToolFilter, id, name, target string) string {
	defer func() { _ = recover() }()
	if f.Name == "" || ctx.Err() != nil {
		return ""
	}
	return f.Check(ctx, id, name, target)
}

func filterDenial(name, code string) authOutcome {
	return authOutcome{denial: "permission denied: " + code, rule: "filter:" + name, approver: "filter", code: code}
}

func askApprovalDetailed(ctx context.Context, opts Options, call llm.ContentBlock, resource string) authOutcome {
	if opts.Approver == nil {
		return authOutcome{
			policy: tools.StrictPolicy(),
			denial: fmt.Sprintf("permission denied: %s requires explicit approval in mode %s (use --full-access/--yolo or we config permissions allow)", call.Name, opts.Mode),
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
// "read" for read/grep/find/ls/idx/handbook, "write" for write/edit, or "" otherwise.
func DirectoryCapability(tool string) string {
	switch tool {
	case "read", "grep", "find", "ls", "idx", "handbook":
		return "read"
	case "write", "edit":
		return "write"
	default:
		return ""
	}
}

// DirectoryGrantPlan normalizes a tool call resource into a directory glob
// pattern ("dir/**", or "*" for the workspace root) and the list of tools
// sharing that capability. Read grants cover read/grep/find/ls/idx/handbook; write
// grants cover write/edit. Other tools cannot receive directory grants.
func DirectoryGrantPlan(workDir, tool, resource string) (pattern string, allowTools []string, ok bool) {
	switch DirectoryCapability(tool) {
	case "read":
		allowTools = []string{"read", "grep", "find", "ls", "idx", "handbook"}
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
	case "read", "grep", "find", "ls", "idx", "handbook":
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

// BaseContextTokens estimates the static request prefix without running hooks
// or contacting a provider. The caller supplies the active tool registry.
func BaseContextTokens(opts Options) int {
	reg := opts.Registry
	if reg == nil {
		reg = tools.NewDefaultBuiltins()
	}
	tokens := approxTokenCount(buildAgentSystemPrompt(opts.WorkDir, opts, opts.Redaction, reg))
	if defs := toolDefinitions(reg, opts.Subagents != nil); len(defs) > 0 {
		if data, err := json.Marshal(defs); err == nil {
			tokens += approxTokenCount(string(data))
		}
	}
	return tokens
}

// buildAgentSystemPrompt assembles the system prompt from explicit/default
// instructions, appended text, the skill catalog, the model and environment
// sections and the redaction contract (SPEC-D 5.11, ADR-0055).
func buildAgentSystemPrompt(workDir string, opts Options, re *redact.Engine, reg *tools.Registry) string {
	system := opts.SystemPrompt
	if system == "" {
		system = buildSystemPrompt(workDir, opts.NoContextFiles, reg)
		if opts.CompactSelfHelp {
			system = strings.TrimRight(system, "\n") + compactSelfHelpBlock
		}
	}
	if strings.TrimSpace(opts.AppendSystemPrompt) != "" {
		system = strings.TrimRight(system, "\n") + "\n\n" + opts.AppendSystemPrompt + "\n"
	}
	if block := skillCatalogBlock(reg, opts.Skills); block != "" {
		system = strings.TrimRight(system, "\n") + block
	}
	if opts.SystemPrompt == "" {
		if block := modelBlock(opts); block != "" {
			system = strings.TrimRight(system, "\n") + block
		}
		if block := environmentBlock(workDir, opts.Now); block != "" {
			system = strings.TrimRight(system, "\n") + block
		}
		if hint := promptLine(opts.RenderHint); hint != "" {
			system += hint + "\n"
		}
		if hint := promptLine(opts.InlineImageHint); hint != "" {
			system += hint + "\n"
		}
	}
	if re != nil && re.Enabled() {
		system = strings.TrimRight(system, "\n") + "\n" + redactionSystemContract
	}
	return system
}

// toolGuidanceBlock returns short tool-usage rules for the tools present in
// the registry (SPEC-D 5.11); it returns "" without tools.
func toolGuidanceBlock(reg *tools.Registry) string {
	if reg == nil {
		return ""
	}
	has := func(name string) bool {
		_, ok := reg.Get(name)
		return ok
	}
	var rules []string
	if has("read") && has("bash") {
		parts := []string{"`read` to inspect files"}
		if has("find") || has("grep") || has("ls") {
			parts = append(parts, "`find`/`grep`/`ls` for search")
		}
		if has("edit") {
			parts = append(parts, "`edit` for targeted changes")
		}
		if has("write") {
			parts = append(parts, "`write` only for new files or complete rewrites")
		}
		rules = append(rules, "Prefer dedicated tools over shell commands: "+strings.Join(parts, ", ")+".")
	}
	if has("idx") {
		rules = append(rules, "Use `idx` before `grep` to navigate code and documentation by index (search, sym, refs, file, map, docs).")
	}
	if has("handbook") {
		rules = append(rules, "Use `handbook` only when the user asks about `we` itself (commands, TUI, footer, configuration, models, MCP, redaction, subagents, extensions API); never for project code.")
	}
	if has("edit") {
		rules = append(rules, "Batch related edits to one file in a single `edit` call.")
	}
	if has("bash") {
		rules = append(rules, "Do not chain shell commands with separators such as `echo \"====\";`; the output becomes noisy for the user.")
		rules = append(rules, "Shell guard: command substitution `$(...)`, backticks, process substitution `<(...)`, ANSI-C `$'...'` quoting, base64/hex decoding, and pipes into shells are rejected unless the user explicitly approved full access. If `bash` rejects a construct, do not retry variations: rewrite the command without it or use dedicated file tools.")
		rules = append(rules, "Never read or copy secret-like paths (`*.key`, `*.pem`, `auth.yaml`, `credentials`, `~/.ssh`); if a path is denied as secret, do not retry variations: ask the user or use a non-secret path.")
		rules = append(rules, "`grep`/`rg` exit code 1 with no output means no matches, not a tool failure. If a command exits non-zero with empty output, inspect any redirected log file or rerun without redirecting output.")
	}
	if len(rules) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n# Tools\n")
	for _, rule := range rules {
		b.WriteString("- ")
		b.WriteString(rule)
		b.WriteString("\n")
	}
	return b.String()
}

// modelBlock renders the model identity section (SPEC-D 5.11, ADR-0055); it
// returns "" without a model.
func modelBlock(opts Options) string {
	name := promptLine(opts.ModelName)
	id := promptLine(opts.Model)
	provider := promptLine(opts.Provider)
	if name == "" && id == "" {
		return ""
	}
	var details []string
	if name != "" && id != "" && name != id {
		details = append(details, "id: "+id)
	}
	if provider != "" {
		details = append(details, "provider: "+provider)
	}
	display := name
	if display == "" {
		display = id
	}
	line := "You are powered by the model " + display
	if len(details) > 0 {
		line += " (" + strings.Join(details, ", ") + ")"
	}
	return "\n\n# Model\n" + line + ".\n"
}

// environmentBlock renders the environment section with the working
// directory, platform and current date (SPEC-D 5.11, ADR-0055).
func environmentBlock(workDir string, now func() time.Time) string {
	t := time.Now()
	if now != nil {
		t = now()
	}
	var b strings.Builder
	b.WriteString("\n\n# Environment\n")
	b.WriteString("Working directory: " + promptLine(workDir) + "\n")
	b.WriteString("Platform: " + runtime.GOOS + "\n")
	b.WriteString("Date: " + t.Format("2006-01-02") + "\n")
	return b.String()
}

// promptLine normalizes an interpolated prompt value to one line without
// control characters so config values cannot inject prompt sections.
func promptLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// skillCatalogBlock renders the <available_skills> system prompt catalog
// when the registry exposes a read tool; it returns "" with no skills.
func skillCatalogBlock(reg *tools.Registry, skills []SkillCatalogEntry) string {
	if reg == nil {
		return ""
	}
	if _, ok := reg.Get("read"); !ok {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, sk := range skills {
		name := strings.TrimSpace(sk.Name)
		if name == "" {
			continue
		}
		if count == 0 {
			b.WriteString("\n\n# Skills\n<available_skills>\n")
			b.WriteString("Use the read tool to load a skill file when its description matches the task.\n")
			b.WriteString("Resolve relative paths against the skill's directory (parent of SKILL.md).\n")
		}
		count++
		b.WriteString("<skill>\n")
		b.WriteString("<name>" + skillCatalogEscape(name) + "</name>\n")
		b.WriteString("<description>" + skillCatalogEscape(strings.TrimSpace(sk.Description)) + "</description>\n")
		b.WriteString("<location>" + skillCatalogEscape(strings.TrimSpace(sk.Location)) + "</location>\n")
		b.WriteString("</skill>\n")
	}
	if count == 0 {
		return ""
	}
	b.WriteString("</available_skills>\n")
	return b.String()
}

func skillCatalogEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;").Replace(s)
}

// buildSystemPrompt returns the default coding-agent instructions, the tool
// guidance and any AGENTS.md/CLAUDE.md context files found from workDir
// upwards; the model/environment sections are added by buildAgentSystemPrompt.
func buildSystemPrompt(workDir string, noContext bool, reg *tools.Registry) string {
	var b strings.Builder
	b.WriteString("You are we, a lightweight coding agent working in a terminal.\n")
	b.WriteString("Use the provided tools to inspect and modify files. Read files before editing them; ")
	b.WriteString("keep changes minimal and verify work with tests or commands when useful.\n")
	b.WriteString("When the task is complete, reply with a concise summary of what you did.\n")
	b.WriteString(toolGuidanceBlock(reg))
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
			// #nosec G304 -- explicit @file attachment path checked for size and redaction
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
					if n > uint64(int(^uint(0)>>1)) {
						return 0, false
					}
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

func maskMessage(re *redact.Engine, msg llm.Message) llm.Message {
	if re == nil || !re.Enabled() {
		return msg
	}
	return mapMessageStrings(re, msg, re.Mask)
}

func unmaskJSON(re *redact.Engine, raw json.RawMessage) json.RawMessage {
	if re == nil || !re.Enabled() {
		return raw
	}
	return mapJSONStringValues(raw, re.Unmask)
}

// decodeToolInput unmasks known placeholders in raw tool arguments and
// returns any unresolved placeholder tokens left after decoding.
func decodeToolInput(re *redact.Engine, raw json.RawMessage) (json.RawMessage, []string) {
	decoded := unmaskJSON(re, raw)
	if re == nil || !re.Enabled() || len(decoded) == 0 {
		return decoded, nil
	}
	return decoded, re.Unresolved(string(decoded))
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
