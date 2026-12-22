// File: "mermaid.go"

package tui

import (
	"strings"

	"github.com/azorg/we/pkg/markdown"
)

// hasMermaidFence reports whether text contains a ```mermaid fenced block.
func hasMermaidFence(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "```") {
			continue
		}
		info := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
		if fields := strings.Fields(info); len(fields) > 0 && strings.EqualFold(fields[0], "mermaid") {
			return true
		}
	}
	return false
}

// userPromptLines renders a user prompt for the transcript. Prompts without a
// mermaid fence keep the one-line `> ` format with inline math; prompts that
// contain a mermaid fence render as markdown so the diagram follows the
// markdown.mermaid mode (pi parity: user text renders mermaid).
func (s *session) userPromptLines(line string) []string {
	if !hasMermaidFence(line) {
		return []string{"You:", "> " + markdown.RenderInlineMath(sanitize(line), s.markdownWidth())}
	}
	style := s.markdownStyle("user", s.markdownWidth())
	rendered := markdown.Render(line, style)
	out := []string{"You:"}
	for i, row := range rendered {
		if i == 0 {
			out = append(out, "> "+row)
		} else {
			out = append(out, "  "+row)
		}
	}
	if len(out) == 1 {
		out = append(out, ">")
	}
	return out
}

// EOF: "mermaid.go"
