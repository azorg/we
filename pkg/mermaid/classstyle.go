// File: "classstyle.go"

package mermaid

import (
	"regexp"
	"strconv"
	"strings"
)

// ClassStyle is the terminal-expressible subset of a classDef.
type ClassStyle struct {
	// Fill is the box background color as #rrggbb.
	Fill string

	// Stroke is the border color as #rrggbb.
	Stroke string

	// Color is the text color as #rrggbb.
	Color string

	// Bold requests bold text.
	Bold bool
}

// hex6Re and hex3Re match #rrggbb and #rgb colors.
var (
	hex6Re = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	hex3Re = regexp.MustCompile(`^#[0-9a-f]{3}$`)
	rgbRe  = regexp.MustCompile(`^rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)`)
)

// normalizeColor converts #rgb, #rrggbb, rgb(r,g,b) or a CSS color name to
// #rrggbb.
func normalizeColor(v string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(v))
	if hex6Re.MatchString(s) {
		return s, true
	}
	if hex3Re.MatchString(s) {
		return "#" + string([]byte{s[1], s[1], s[2], s[2], s[3], s[3]}), true
	}
	if m := rgbRe.FindStringSubmatch(s); m != nil {
		h := func(n string) string {
			v, _ := strconv.Atoi(n)
			if v > 255 {
				v = 255
			}
			return leftPad2(strconv.FormatInt(int64(v), 16))
		}
		return "#" + h(m[1]) + h(m[2]) + h(m[3]), true
	}
	if c, ok := namedColors[s]; ok {
		return c, true
	}
	return "", false
}

// leftPad2 pads a one-character hex string with a leading zero.
func leftPad2(s string) string {
	if len(s) < 2 {
		return "0" + s
	}
	return s
}

// resolveClassStyle merges the styles of a span's classes (later wins).
func resolveClassStyle(classes []string, classDefs map[string]map[string]string) *ClassStyle {
	if len(classes) == 0 {
		return nil
	}
	out := ClassStyle{}
	set := false
	for _, name := range classes {
		props, ok := classDefs[name]
		if !ok {
			continue
		}
		for k, v := range props {
			switch k {
			case "fill", "stroke", "color":
				if c, ok := normalizeColor(v); ok {
					switch k {
					case "fill":
						out.Fill = c
					case "stroke":
						out.Stroke = c
					case "color":
						out.Color = c
					}
					set = true
				}
			case "font-weight":
				out.Bold = strings.TrimSpace(v) == "bold" || strings.TrimSpace(v) == "bolder"
				set = true
			}
		}
	}
	if !set {
		return nil
	}
	return &out
}

// contrastOn picks black or white for readable text on fill.
func contrastOn(fill string) string {
	ch := func(i int) int {
		v, _ := strconv.ParseInt(fill[i:i+2], 16, 32)
		return int(v)
	}
	yiq := (ch(1)*299 + ch(3)*587 + ch(5)*114) / 1000
	if yiq >= 128 {
		return "#000000"
	}
	return "#ffffff"
}

// EOF: "classstyle.go"
