// File: "compact.go"

package compaction

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/llm"
)

// Compact folds older messages into a concise local summary and keeps a
// recent tail. It never mutates its input; callers should archive the full
// history before replacing it.
func Compact(messages []llm.Message, opts Options) Result {
	keep := opts.KeepRecent
	if keep <= 0 {
		keep = 6
	}
	maxSnippet := opts.MaxSnippetChars
	if maxSnippet <= 0 {
		maxSnippet = 160
	}
	if len(messages) <= keep {
		return Result{Messages: append([]llm.Message(nil), messages...), Removed: 0, Kept: len(messages)}
	}
	start := len(messages) - keep
	// Never start with a tool_result message (it would be orphaned from its
	// tool_use); include the preceding assistant tool call instead.
	for start > 0 && hasToolResult(messages[start]) {
		start--
	}
	if start == 0 {
		return Result{Messages: append([]llm.Message(nil), messages...), Removed: 0, Kept: len(messages)}
	}
	removed := messages[:start]
	kept := messages[start:]
	var b strings.Builder
	fmt.Fprintf(&b, "[Compacted earlier conversation: %d message(s) folded]\n", len(removed))
	if strings.TrimSpace(opts.Instructions) != "" {
		fmt.Fprintf(&b, "Instructions: %s\n", strings.TrimSpace(opts.Instructions))
	}
	for _, m := range removed {
		snippet := messageText(m)
		snippet = strings.Join(strings.Fields(snippet), " ")
		runes := []rune(snippet)
		if len(runes) > maxSnippet {
			snippet = string(runes[:maxSnippet]) + "…"
		}
		if snippet == "" {
			snippet = "(no text)"
		}
		fmt.Fprintf(&b, "- %s: %s\n", m.Role, snippet)
	}
	summary := strings.TrimSpace(b.String())
	out := make([]llm.Message, 0, len(kept)+1)
	out = append(out, llm.Message{Role: "user", Content: summary})
	out = append(out, kept...)
	return Result{Messages: out, Removed: len(removed), Kept: len(kept), Summary: summary}
}

func hasToolResult(m llm.Message) bool {
	switch c := m.Content.(type) {
	case []llm.ContentBlock:
		for _, b := range c {
			if b.Type == "tool_result" {
				return true
			}
		}
	case []any:
		for _, item := range c {
			if block, ok := item.(llm.ContentBlock); ok && block.Type == "tool_result" {
				return true
			}
		}
	}
	return false
}

func messageText(m llm.Message) string {
	switch c := m.Content.(type) {
	case string:
		return c
	case []llm.ContentBlock:
		var parts []string
		for _, b := range c {
			switch b.Type {
			case "text":
				if b.Text != "" {
					parts = append(parts, b.Text)
				}
			case "tool_use":
				parts = append(parts, "tool:"+b.Name+" "+string(b.Input))
			case "tool_result":
				if b.Content != "" {
					parts = append(parts, "result:"+b.Content)
				}
			case "thinking":
				if b.Thinking != "" {
					parts = append(parts, b.Thinking)
				}
			case "image":
				parts = append(parts, "[image "+b.MediaType+"]")
			}
		}
		return strings.Join(parts, " ")
	case nil:
		return ""
	default:
		data, _ := json.Marshal(c)
		return string(data)
	}
}

// EOF: "compact.go"
