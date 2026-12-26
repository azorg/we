// File: "cmdline.go"

package tui

import (
	"strings"
	"unicode"
)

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

// splitOption parses an option token written with one or two leading dashes
// (the Go flag package convention): -name, --name, -name=value and
// --name=value. It returns ok=false for operands, the bare "-" argument, the
// "--" separator and malformed dash prefixes.
func splitOption(arg string) (name, value string, hasValue, ok bool) {
	if len(arg) < 2 || arg[0] != '-' || arg == "--" {
		return "", "", false, false
	}
	body := arg[1:]
	if body[0] == '-' {
		body = body[1:]
	}
	if body == "" || body[0] == '-' {
		return "", "", false, false
	}
	name, value, hasValue = strings.Cut(body, "=")
	if name == "" {
		return "", "", false, false
	}
	return name, value, hasValue, true
}

// EOF: "cmdline.go"
