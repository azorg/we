// File: "diff.go"

package diff

import (
	"strings"

	"github.com/azorg/we/pkg/textwidth"
)

// Render colorizes a unified diff (or a diff-like block) line by line.
// Control characters are sanitized before styling.
func Render(text string, style Style) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var out []string
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		clean := sanitize(line)
		code := ""
		switch {
		case strings.HasPrefix(clean, "+++") || strings.HasPrefix(clean, "---"):
			code = style.Hunk
		case strings.HasPrefix(clean, "@@"):
			code = style.Hunk
		case strings.HasPrefix(clean, "+"):
			code = style.Plus
		case strings.HasPrefix(clean, "-"):
			code = style.Minus
		default:
			code = style.Context
		}
		out = append(out, wrap(clean, code, style.Colors))
	}
	return out
}

func sanitize(s string) string {
	s = textwidth.StripANSI(s)
	var b strings.Builder
	for _, r := range s {
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < minPrintableRune || (r >= maxASCIIRune && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func wrap(s, sgr string, colors bool) string {
	if !colors || sgr == "" || s == "" {
		return s
	}
	return "\x1b[" + sgr + "m" + s + "\x1b[0m"
}

// EOF: "diff.go"
