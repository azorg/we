// File: "loop.go"

package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/internal/tools"
)

const (
	defaultMaxTokens = 2048
	defaultMaxSteps  = 20
	maxContextBytes  = 32 * 1024
	maxToolOutput    = 16 * 1024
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
	if opts.Model == "" {
		opts.Model = llm.DefaultOpenCodeGoModel
	}
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = defaultMaxTokens
	}
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = defaultMaxSteps
	}
	if opts.Mode == "" {
		opts.Mode = PermissionChat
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
	messages = append(messages, llm.Message{Role: "user", Content: re.Mask(prompt)})

	var usage Usage
	emit := func(ev Event) {
		if opts.OnEvent != nil {
			opts.OnEvent(ev)
		}
	}
	for step := 0; step < opts.MaxSteps; step++ {
		outbound := maskRequest(re, llm.Request{
			Model:     opts.Model,
			MaxTokens: opts.MaxTokens,
			System:    system,
			Messages:  messages,
			Tools:     toolDefs,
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
		var resp *llm.Response
		if sc, ok := opts.Client.(llm.StreamingClient); ok {
			resp, err = sc.MessagesStream(ctx, outbound, onDelta)
		} else {
			resp, err = opts.Client.Messages(ctx, outbound)
		}
		if err != nil {
			return Result{}, err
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
		if len(toolUses) == 0 {
			text := re.Unmask(resp.Text())
			if strings.TrimSpace(text) == "" {
				return Result{}, fmt.Errorf("core: model returned no text content")
			}
			return Result{Text: text, Messages: messages, Usage: usage}, nil
		}

		var results []llm.ContentBlock
		for _, call := range toolUses {
			decoded := call
			decoded.Input = unmaskJSON(re, call.Input)
			result := executeTool(ctx, opts, reg, decoded)
			// User-facing events show restored text; stored history keeps the
			// masked tool output so sessions/logs never persist secrets.
			if result.IsError {
				emit(Event{Type: EventError, Tool: call.Name, Output: result.Content, IsError: true})
			}
			emit(Event{Type: EventToolEnd, Tool: call.Name, Output: result.Content, IsError: result.IsError})
			result.Content = re.Mask(result.Content)
			results = append(results, result)
		}
		messages = append(messages, llm.Message{Role: "user", Content: results})
	}
	return Result{}, fmt.Errorf("core: step limit (%d) exceeded", opts.MaxSteps)
}

// executeTool checks permissions and runs one tool_use block.
func executeTool(ctx context.Context, opts Options, reg *tools.Registry, call llm.ContentBlock) llm.ContentBlock {
	result := llm.ContentBlock{
		Type:      "tool_result",
		ToolUseID: call.ID,
	}
	if opts.OnEvent != nil {
		opts.OnEvent(Event{Type: EventToolStart, Tool: call.Name, Input: string(call.Input)})
	}
	resource := tools.CallResource(call.Name, call.Input)
	allow, policy, denial, err := authorizeTool(ctx, opts, call, resource)
	if err != nil {
		result.Content = truncateToolOutput("permission denied: " + err.Error())
		result.IsError = true
		return result
	}
	if !allow {
		result.Content = truncateToolOutput(denial)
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
	out, err := reg.ExecuteWithPolicy(ctx, opts.WorkDir, call.Name, call.Input, policy)
	if err != nil {
		result.Content = truncateToolOutput("tool error: " + err.Error())
		result.IsError = true
		return result
	}
	result.Content = truncateToolOutput(out.Output)
	result.IsError = out.IsError
	return result
}

// authorizeTool applies full-access, explicit rules, mode policy, and the
// interactive approver in a deterministic fail-closed order.
func authorizeTool(ctx context.Context, opts Options, call llm.ContentBlock, resource string) (bool, tools.Policy, string, error) {
	if opts.Mode == PermissionFullAccess {
		return true, tools.AllowAllPolicy(), "", nil
	}
	if opts.Permissions != nil {
		effect, rule, matched := opts.Permissions.Decide(call.Name, resource)
		if matched {
			switch effect {
			case perm.Deny:
				return false, tools.StrictPolicy(), fmt.Sprintf("permission denied: rule %s denies %s %s", rule.Source, call.Name, resource), nil
			case perm.Allow:
				return true, tools.ApprovedPolicy(), "", nil
			case perm.Ask:
				return askApproval(ctx, opts, call, resource)
			}
		}
	}
	if modeAllows(opts.Mode, call.Name) {
		return true, tools.StrictPolicy(), "", nil
	}
	return askApproval(ctx, opts, call, resource)
}

func askApproval(ctx context.Context, opts Options, call llm.ContentBlock, resource string) (bool, tools.Policy, string, error) {
	if opts.Approver == nil {
		return false, tools.StrictPolicy(),
			fmt.Sprintf("permission denied: %s requires explicit approval in mode %s (use --full-access/--yolo or we permissions allow)", call.Name, opts.Mode), nil
	}
	decision, err := opts.Approver.Approve(ctx, ApprovalRequest{
		Tool:     call.Name,
		Resource: resource,
		WorkDir:  opts.WorkDir,
		Mode:     opts.Mode,
		Input:    string(call.Input),
	})
	if err != nil {
		return false, tools.StrictPolicy(), "permission denied: approval error: " + err.Error(), nil
	}
	switch decision {
	case ApprovalOnce:
		return true, tools.ApprovedPolicy(), "", nil
	case ApprovalSession, ApprovalProject, ApprovalGlobal:
		if opts.Permissions != nil {
			scope := perm.Session
			switch decision {
			case ApprovalProject:
				scope = perm.Project
			case ApprovalGlobal:
				scope = perm.User
			}
			if _, err := opts.Permissions.Grant(scope, call.Name, resource, perm.Allow); err != nil {
				return false, tools.StrictPolicy(), "permission denied: store rule: " + err.Error(), nil
			}
		}
		return true, tools.ApprovedPolicy(), "", nil
	default:
		return false, tools.StrictPolicy(), fmt.Sprintf("permission denied: %s %s rejected by user", call.Name, resource), nil
	}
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

func addUsage(dst Usage, raw map[string]any) Usage {
	if len(raw) == 0 {
		return dst
	}
	get := func(keys ...string) int {
		for _, k := range keys {
			if v, ok := raw[k]; ok {
				switch n := v.(type) {
				case float64:
					return int(n)
				case int:
					return n
				}
			}
		}
		return 0
	}
	in := get("input_tokens", "prompt_tokens", "promptTokenCount")
	out := get("output_tokens", "completion_tokens", "candidatesTokenCount")
	total := get("total_tokens", "totalTokenCount")
	if total == 0 {
		total = in + out
	}
	dst.InputTokens += in
	dst.OutputTokens += out
	dst.TotalTokens += total
	return dst
}

// maskRequest returns a copy of req with sensitive text replaced by placeholders.
func maskRequest(re *redact.Engine, req llm.Request) llm.Request {
	if re == nil || !re.Enabled() {
		return req
	}
	out := req
	out.System = re.Mask(req.System)
	if len(req.Messages) > 0 {
		out.Messages = make([]llm.Message, len(req.Messages))
		for i, msg := range req.Messages {
			out.Messages[i] = maskMessage(re, msg)
		}
	}
	if len(req.Tools) > 0 {
		out.Tools = make([]llm.Tool, len(req.Tools))
		for i, t := range req.Tools {
			t.Description = re.Mask(t.Description)
			out.Tools[i] = t
		}
	}
	return out
}

func maskMessage(re *redact.Engine, msg llm.Message) llm.Message {
	out := msg
	switch content := msg.Content.(type) {
	case string:
		out.Content = re.Mask(content)
	case []llm.ContentBlock:
		blocks := make([]llm.ContentBlock, len(content))
		for i, b := range content {
			if b.Text != "" {
				b.Text = re.Mask(b.Text)
			}
			if b.Thinking != "" {
				b.Thinking = re.Mask(b.Thinking)
			}
			if b.Content != "" {
				b.Content = re.Mask(b.Content)
			}
			if len(b.Input) > 0 {
				b.Input = maskJSON(re, b.Input)
			}
			blocks[i] = b
		}
		out.Content = blocks
	}
	return out
}

func maskJSON(re *redact.Engine, raw json.RawMessage) json.RawMessage {
	if re == nil || !re.Enabled() || len(raw) == 0 {
		return raw
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return json.RawMessage(re.Mask(string(raw)))
	}
	value = mapJSONStrings(value, re.Mask)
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
