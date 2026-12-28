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

// hasTableCandidate keeps the ordinary prompt and stream paths cheap.
// The Markdown renderer validates the actual header and separator.
func hasTableCandidate(text string) bool {
	if !strings.Contains(text, "---") || !strings.Contains(text, "|") {
		return false
	}
	header := false
	for line := range strings.SplitSeq(text, "\n") {
		pipe := strings.Contains(line, "|")
		if header && pipe && strings.Contains(line, "---") && strings.Trim(line, " |:-\t\r") == "" {
			return true
		}
		header = pipe
	}
	return false
}

func hasLinkCandidate(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "http://") || strings.Contains(lower, "https://")
}

// userPromptLines renders the submitted question under its speaker label.
func (s *session) userPromptLines(line string, width int) []string {
	if !hasMermaidFence(line) && !hasTableCandidate(line) && !hasMarkdownImageLine(line) && !hasLinkCandidate(line) {
		return []string{"You:", markdown.RenderInlineMath(sanitize(line), width)}
	}
	return append([]string{"You:"}, markdown.Render(line, s.markdownImageStyle("user", width))...)
}

// EOF: "mermaid.go"
