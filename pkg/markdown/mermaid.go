// File: "mermaid.go"

package markdown

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/azorg/we/pkg/mermaid"
)

// mermaidMode normalizes a markdown.mermaid value; empty and unknown values
// follow the pi default "streaming".
func mermaidMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "off":
		return "off"
	case "final":
		return "final"
	case "streaming":
		return "streaming"
	default:
		return "streaming"
	}
}

// firstField returns the first whitespace-separated word of s.
func firstField(s string) string {
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		return s[:i]
	}
	return s
}

// emitFallbackFence writes the `[<lang> text fallback]` marker and the raw
// fence lines as code.
func emitFallbackFence(lang string, lines []string, style Style, emit func(string)) {
	emit(wrapStyled("  ["+lang+" text fallback]", style.Muted, style))
	for _, fl := range lines {
		line := sanitize(fl)
		if style.Colors && lang != "" {
			line = highlightCode(line, lang, style)
		}
		emit(wrapStyled("  "+line, style.CodeBlock, style))
	}
}

// mermaidTheme maps markdown styles onto mermaid roles.
func mermaidTheme(style Style) mermaid.AnsiTheme {
	theme := mermaid.AnsiTheme{}
	add := func(role mermaid.Role, sgr string) {
		if sgr != "" {
			theme[role] = sgr
		}
	}
	add(mermaid.RoleBorder, style.Muted)
	edge := style.Link
	if edge == "" {
		edge = style.Code
	}
	add(mermaid.RoleEdge, edge)
	title := style.Heading
	if title == "" {
		title = style.Bold
	}
	add(mermaid.RoleTitle, title)
	return theme
}

// stripHrefs returns styled spans without link targets.
func stripHrefs(styled [][]mermaid.Span) [][]mermaid.Span {
	out := make([][]mermaid.Span, len(styled))
	for i, row := range styled {
		rowOut := make([]mermaid.Span, len(row))
		for j, span := range row {
			span.Href = ""
			rowOut[j] = span
		}
		out[i] = rowOut
	}
	return out
}

// renderMermaidFence renders a fenced mermaid block when the mode and width
// allow it. It returns false to let the caller emit the standard text
// fallback with the source lines.
func renderMermaidFence(lines []string, closed bool, style Style, emit func(string)) bool {
	mode := mermaidMode(style.Mermaid)
	if mode == "off" {
		return false
	}
	streaming := !closed || style.MermaidStreaming
	if streaming && mode != "streaming" {
		return false
	}
	src := strings.Join(lines, "\n")
	if strings.TrimSpace(src) == "" {
		return false
	}
	art, ok := mermaid.Render(src, mermaid.Options{Width: style.Width})
	if !ok {
		return false
	}
	// pi semantics: a finished diagram with warnings stays unrendered and
	// shows its source plus a warning; while streaming, warnings come from
	// unfinished source and the partial art renders.
	if !streaming && len(art.Warnings) > 0 {
		emitFallbackFence("mermaid", lines, style, emit)
		suffix := ""
		if len(art.Warnings) > 1 {
			suffix = fmt.Sprintf(" (+%d more)", len(art.Warnings)-1)
		}
		warning := "  Mermaid diagram not rendered: " + art.Warnings[0] + suffix
		emit(wrapStyled(sanitize(warning), style.Muted, style))
		return true
	}
	var rows []string
	if style.Colors {
		if !style.Hyperlinks {
			art.Styled = stripHrefs(art.Styled)
		}
		rows = mermaid.ToAnsi(art, mermaidTheme(style))
	} else {
		rows = art.Plain
	}
	for _, row := range rows {
		if style.Colors {
			emit("  " + row)
		} else {
			emit("  " + sanitize(row))
		}
	}
	return true
}

// EOF: "mermaid.go"
