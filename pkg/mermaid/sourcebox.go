// File: "sourcebox.go"

package mermaid

import (
	"strings"
	"unicode"
)

// expandTabs expands tabs to 4-column stops.
func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var b strings.Builder
	col := 0
	for _, cl := range measured(line) {
		if cl.text == "\t" {
			pad := 4 - (col % 4)
			b.WriteString(strings.Repeat(" ", pad))
			col += pad
		} else {
			b.WriteString(cl.text)
			col += cl.width
		}
	}
	return b.String()
}

// chunkLine hard-breaks a line at limit columns.
func chunkLine(line string, limit int) []string {
	if limit <= 0 || stringWidth(line) <= limit {
		return []string{line}
	}
	var out []string
	cur := ""
	curW := 0
	for _, cl := range measured(line) {
		if curW+cl.width > limit && cur != "" {
			out = append(out, cur)
			cur = ""
			curW = 0
		}
		cur += cl.text
		curW += cl.width
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// SourceBox frames src in a titled box, hard-wrapping to maxWidth columns
// (maxWidth <= 0 leaves lines unwrapped). The result may still exceed
// maxWidth due to the title; check Art.Width.
func SourceBox(src string, maxWidth int) Art {
	src = stripControls(src)
	if len(src) > maxSourceBytes {
		src = truncateBytesUTF8(src, maxSourceBytes)
	}
	header := "diagram"
	if w := words(src); len(w) > 0 {
		header = w[0]
	}
	title := " mermaid: " + header + " "
	limit := 0
	if maxWidth > 0 {
		limit = maxInt(8, sat(maxWidth, 4))
	}
	var body []string
	started := false
	srcLs := srcLines(src)
	if len(srcLs) > maxSourceBoxLines {
		srcLs = srcLs[:maxSourceBoxLines]
	}
	for _, l := range srcLs {
		l = expandTabs(l)
		l = strings.TrimRightFunc(l, unicode.IsSpace)
		if !started && l == "" {
			continue
		}
		started = true
		body = append(body, chunkLine(l, limit)...)
	}
	contentW := stringWidth(title)
	for _, l := range body {
		if w := stringWidth(l); w > contentW {
			contentW = w
		}
	}
	inner := contentW + 2
	var plain []string
	var styled [][]Span
	rule := strings.Repeat("─", sat(inner, stringWidth(title)))
	plain = append(plain, "╭"+title+rule+"╮")
	styled = append(styled, []Span{
		{Text: "╭", Role: RoleBorder},
		{Text: title, Role: RoleTitle},
		{Text: rule + "╮", Role: RoleBorder},
	})
	for _, line := range body {
		pad := strings.Repeat(" ", sat(contentW, stringWidth(line)))
		plain = append(plain, "│ "+line+pad+" │")
		styled = append(styled, []Span{
			{Text: "│ ", Role: RoleBorder},
			{Text: line, Role: RoleText},
			{Text: pad + " │", Role: RoleBorder},
		})
	}
	bottom := "╰" + strings.Repeat("─", inner) + "╯"
	plain = append(plain, bottom)
	styled = append(styled, []Span{{Text: bottom, Role: RoleBorder}})
	return Art{Plain: plain, Styled: styled, Width: inner + 2, ClassDefs: map[string]map[string]string{}}
}

// truncateBytesUTF8 truncates s to at most n bytes without splitting a rune.
func truncateBytesUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !isRuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// isRuneStart reports whether b is not a UTF-8 continuation byte.
func isRuneStart(b byte) bool {
	return b&0xc0 != 0x80
}

// EOF: "sourcebox.go"
