// File: "ansi.go"

package mermaid

import (
	"fmt"
	"strings"
)

// AnsiTheme maps roles to SGR parameter strings; a missing role is unstyled.
type AnsiTheme map[Role]string

// DEFAULT_THEME is the dim-frame, plain-label, cyan-connector theme.
var DEFAULT_THEME = AnsiTheme{
	RoleBorder:    "2",
	RoleEdge:      "36",
	RoleEdgeLabel: "2;36",
	RoleTitle:     "1",
}

// rgbSGR formats a #rrggbb color as a 24-bit SGR parameter.
func rgbSGR(hex string, sgr int) string {
	r := hexByte(hex, 1)
	g := hexByte(hex, 3)
	b := hexByte(hex, 5)
	return fmt.Sprintf("%d;2;%d;%d;%d", sgr, r, g, b)
}

// hexByte parses the hex pair at offset i in hex.
func hexByte(hex string, i int) int {
	v := 0
	for k := 0; k < 2; k++ {
		c := hex[i+k]
		v <<= 4
		switch {
		case c >= '0' && c <= '9':
			v |= int(c - '0')
		case c >= 'a' && c <= 'f':
			v |= int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v |= int(c-'A') + 10
		}
	}
	return v
}

// classSGR returns the SGR a class style gives a span of the given role.
func classSGR(st ClassStyle, role Role, fallback string, hasFallback bool) (string, bool) {
	var parts []string
	fg := ""
	hasFg := false
	if role == RoleBorder {
		if st.Stroke != "" {
			fg, hasFg = st.Stroke, true
		} else if st.Color != "" {
			fg, hasFg = st.Color, true
		}
	} else if role != RoleEdge && st.Color != "" {
		fg, hasFg = st.Color, true
	}
	backed := fg
	hasBacked := hasFg
	if !hasBacked && st.Fill != "" {
		backed = contrastOn(st.Fill)
		hasBacked = true
	}
	if hasBacked {
		parts = append(parts, rgbSGR(backed, 38))
	}
	if st.Fill != "" {
		parts = append(parts, rgbSGR(st.Fill, 48))
	}
	if len(parts) == 0 && hasFallback {
		parts = append(parts, fallback)
	}
	if st.Bold {
		parts = append([]string{"1"}, parts...)
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, ";"), true
}

// ToAnsi renders art to ANSI-colored lines using the given role theme and the
// art's class definitions.
func ToAnsi(art Art, theme AnsiTheme) []string {
	if theme == nil {
		theme = DEFAULT_THEME
	}
	out := make([]string, 0, len(art.Styled))
	for _, row := range art.Styled {
		var b strings.Builder
		for _, span := range row {
			sgr := ""
			hasSGR := false
			if cls := resolveClassStyle(span.Classes, art.ClassDefs); cls != nil {
				fallback, hasFallback := theme[span.Role]
				sgr, hasSGR = classSGR(*cls, span.Role, fallback, hasFallback)
			} else {
				sgr, hasSGR = theme[span.Role]
			}
			text := span.Text
			if hasSGR {
				text = "\x1b[" + sgr + "m" + text + "\x1b[0m"
			}
			if span.Href != "" {
				text = "\x1b]8;;" + span.Href + "\x1b\\" + text + "\x1b]8;;\x1b\\"
			}
			b.WriteString(text)
		}
		out = append(out, b.String())
	}
	return out
}

// EOF: "ansi.go"
