// File: "loop.go"

package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/llm"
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
		opts.Mode = PermissionAcceptEdits
	}
	reg := opts.Registry
	if reg == nil {
		reg = tools.NewBuiltins()
	}

	system := opts.SystemPrompt
	if system == "" {
		system = buildSystemPrompt(workDir)
	}
	toolDefs := toolDefinitions(reg)
	messages := append([]llm.Message(nil), opts.History...)
	messages = append(messages, llm.Message{Role: "user", Content: prompt})

	emit := func(ev Event) {
		if opts.OnEvent != nil {
			opts.OnEvent(ev)
		}
	}
	for step := 0; step < opts.MaxSteps; step++ {
		resp, err := opts.Client.Messages(ctx, llm.Request{
			Model:     opts.Model,
			MaxTokens: opts.MaxTokens,
			System:    system,
			Messages:  messages,
			Tools:     toolDefs,
		})
		if err != nil {
			return Result{}, err
		}
		messages = append(messages, llm.Message{Role: "assistant", Content: resp.Content})

		var toolUses []llm.ContentBlock
		for _, block := range resp.Content {
			if block.Type == "tool_use" {
				toolUses = append(toolUses, block)
			}
		}
		if len(toolUses) == 0 {
			text := resp.Text()
			if strings.TrimSpace(text) == "" {
				return Result{}, fmt.Errorf("core: model returned no text content")
			}
			return Result{Text: text, Messages: messages}, nil
		}

		var results []llm.ContentBlock
		for _, call := range toolUses {
			result := executeTool(ctx, opts, reg, call)
			if result.IsError {
				emit(Event{Type: EventError, Tool: call.Name, Output: result.Content, IsError: true})
			}
			emit(Event{Type: EventToolEnd, Tool: call.Name, Output: result.Content, IsError: result.IsError})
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
		opts.OnEvent(Event{Type: EventToolStart, Tool: call.Name})
	}
	if !toolAllowed(opts.Mode, call.Name) {
		result.Content = fmt.Sprintf("permission denied: tool %q is not allowed in mode %q", call.Name, opts.Mode)
		result.IsError = true
		return result
	}
	out, err := reg.Execute(ctx, opts.WorkDir, call.Name, call.Input)
	if err != nil {
		result.Content = truncateToolOutput("tool error: " + err.Error())
		result.IsError = true
		return result
	}
	result.Content = truncateToolOutput(out.Output)
	result.IsError = out.IsError
	return result
}

// toolAllowed enforces the MVP permission modes.
func toolAllowed(mode PermissionMode, name string) bool {
	switch name {
	case "read", "grep", "find", "ls":
		return true
	case "write", "edit":
		return mode == PermissionAcceptEdits || mode == PermissionFullAccess
	case "bash":
		return mode == PermissionFullAccess
	default:
		// Unknown/extension tools are denied until the extension permission
		// layer is implemented.
		return mode == PermissionFullAccess
	}
}

// toolDefinitions converts registry entries to LLM tool schemas.
func toolDefinitions(reg *tools.Registry) []llm.Tool {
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
	return out
}

// buildSystemPrompt returns the default coding-agent instructions plus any
// AGENTS.md/CLAUDE.md context files found from workDir upwards.
func buildSystemPrompt(workDir string) string {
	var b strings.Builder
	b.WriteString("You are we, a lightweight coding agent working in a terminal.\n")
	b.WriteString("Use the provided tools to inspect and modify files. Read files before editing them; ")
	b.WriteString("keep changes minimal and verify work with tests or commands when useful.\n")
	b.WriteString("When the task is complete, reply with a concise summary of what you did.\n")
	b.WriteString("Working directory: ")
	b.WriteString(workDir)
	b.WriteString("\n")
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

// EOF: "loop.go"
