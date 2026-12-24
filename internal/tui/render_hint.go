// File: "render_hint.go"

package tui

import (
	"context"
	"strings"
)

// RenderHintFrom returns the terminal rendering instructions for this TUI request.
func RenderHintFrom(ctx context.Context) string {
	hint, _ := ctx.Value(renderHintKey{}).(string)
	return hint
}

type renderHintKey struct{}

// renderingHint returns the short terminal rendering instruction for the
// active TUI; a disabled Mermaid mode omits the hint entirely.
func (s *session) renderingHint() string {
	if strings.ToLower(strings.TrimSpace(s.cfg.Markdown.Mermaid)) == "off" {
		return ""
	}
	return "Terminal rendering: Mermaid diagrams (```mermaid fenced blocks) are rendered."
}

// EOF: "render_hint.go"
