// File: "cmdline.go"

package tui

import "unicode"

// splitCommandFields splits a TUI slash-command line into fields, honoring
// single/double quoted arguments so values such as '**' match CLI syntax.
func splitCommandFields(line string) []string {
	var out []string
	var b []rune
	var quote rune
	inToken := false
	for _, r := range line {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				b = append(b, r)
			}
			inToken = true
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
			inToken = true
		case unicode.IsSpace(r):
			if inToken {
				out = append(out, string(b))
				b = b[:0]
				inToken = false
			}
		default:
			b = append(b, r)
			inToken = true
		}
	}
	if inToken {
		out = append(out, string(b))
	}
	return out
}

// EOF: "cmdline.go"
