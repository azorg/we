// File: "render_hint.go"

package tui

import (
	"context"
	"fmt"
	"strings"
)

// RenderHintFrom returns the terminal rendering instructions for this TUI request.
func RenderHintFrom(ctx context.Context) string {
	hint, _ := ctx.Value(renderHintKey{}).(string)
	return hint
}

type renderHintKey struct{}

// diagramLRMinCols is the terminal width in columns from which horizontal
// (LR) diagram layouts fit comfortably; below it the hint suggests
// vertical (TD) layouts with short labels (REQ-PRM-002, D-306).
const diagramLRMinCols = 100

// renderingHint returns the short terminal rendering instruction for the
// active TUI; a disabled Mermaid mode omits the hint entirely. When the
// current terminal width is known it is appended with layout guidance so
// the model can choose vertical or horizontal diagram placement.
func (s *session) renderingHint() string {
	if strings.ToLower(strings.TrimSpace(s.cfg.Markdown.Mermaid)) == "off" {
		return ""
	}
	hint := "Terminal rendering: Mermaid diagrams (```mermaid fenced blocks) are rendered."
	if w := s.viewCols; w > 0 {
		if w >= diagramLRMinCols {
			hint += fmt.Sprintf(" Terminal width: %d columns; horizontal (LR) diagram layouts fit.", w)
		} else {
			hint += fmt.Sprintf(" Terminal width: %d columns; prefer vertical (TD) diagram layouts and short labels.", w)
		}
	}
	return hint
}

// EOF: "render_hint.go"
