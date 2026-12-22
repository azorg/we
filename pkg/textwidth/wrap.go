// File: "wrap.go"

package textwidth

import (
	"strings"

	"github.com/azorg/we/internal/linewrap"
)

// Wrap splits text at word boundaries, then Unicode break opportunities,
// keeping common combining and emoji sequences intact even on narrow lines.
func Wrap(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if Width(line) <= width {
			out = append(out, line)
			continue
		}
		before := len(out)
		var state wrapStyle
		for _, part := range linewrap.Split(line, width, EscapeLen) {
			part = strings.TrimRightFunc(part, linewrap.Space)
			if part == "" {
				continue
			}
			out = append(out, state.paint(part))
		}
		if len(out) == before {
			out = append(out, "")
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

type wrapStyle struct{ sgr, link string }

// paint closes styles before padding and restores them on continuation lines.
func (st *wrapStyle) paint(part string) string {
	prefix := st.sgr + st.link
	for i := 0; i < len(part); {
		n := EscapeLen(part, i)
		if n == 0 {
			i++
			continue
		}
		seq := part[i : i+n]
		i += n
		switch {
		case seq == "\x1b[0m" || seq == "\x1b[m":
			st.sgr = ""
		case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"):
			st.sgr = seq
		case strings.HasPrefix(seq, "\x1b]8;"):
			_, target, _ := strings.Cut(seq[4:], ";")
			if target == "\x07" || target == "\x1b\\" {
				st.link = ""
			} else {
				st.link = seq
			}
		}
	}
	suffix := ""
	if st.link != "" {
		suffix = "\x1b]8;;\x1b\\"
	}
	if st.sgr != "" {
		suffix += "\x1b[0m"
	}
	return prefix + part + suffix
}

// EOF: "wrap.go"
