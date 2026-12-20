// File: "palette.go"

package tui

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// TerminalPalette holds colors reported by the terminal in response to
// OSC 10/11/4 queries (and optional OSC 2031 light/dark reports).
type TerminalPalette struct {
	// Detected reports whether any palette response was parsed.
	Detected bool

	// Foreground and Background are the terminal default colors (SGR color
	// specs like "38;2;r;g;b" or "48;2;r;g;b").
	Foreground string
	Background string

	// ANSI holds the first 16 palette colors (foreground SGR specs).
	ANSI [16]string

	// Dark reports the terminal background is dark (luminance < 0.5).
	Dark bool

	// ReportedScheme is the optional OSC 2031 scheme ("light"/"dark"/...).
	ReportedScheme string
}

var paletteRGBRe = regexp.MustCompile(`rgb:([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})`)

// PaletteQuery returns the terminal palette query sequence: OSC 10 (fg),
// OSC 11 (bg), OSC 4 for colors 0..15, OSC 2031 scheme query, and a DA1
// sentinel so late/unsupported terminals terminate promptly.
func PaletteQuery() string {
	var b strings.Builder
	b.WriteString("\x1b]10;?\x1b\\")
	b.WriteString("\x1b]11;?\x1b\\")
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "\x1b]4;%d;?\x1b\\", i)
	}
	b.WriteString("\x1b]2031;?\x1b\\")
	b.WriteString("\x1b[c")
	return b.String()
}

// ParsePaletteResponses parses OSC 10/11/4/2031 and DA1 replies accumulated
// from a terminal. Unknown or malformed sequences are ignored safely.
func ParsePaletteResponses(data string) TerminalPalette {
	var p TerminalPalette
	for i := 0; i < len(data); {
		idx := strings.Index(data[i:], "\x1b]")
		if idx < 0 {
			break
		}
		start := i + idx + 2
		end := -1
		termLen := 0
		for j := start; j < len(data); j++ {
			if data[j] == 0x07 {
				end = j
				termLen = 1
				break
			}
			if data[j] == 0x1b && j+1 < len(data) && data[j+1] == '\\' {
				end = j
				termLen = 2
				break
			}
		}
		if end < 0 {
			break
		}
		body := data[start:end]
		i = end + termLen
		parts := strings.SplitN(body, ";", 3)
		switch parts[0] {
		case "10":
			if len(parts) == 2 {
				if code, ok := paletteRGBToSGR(parts[1], false); ok {
					p.Foreground = code
					p.Detected = true
				}
			}
		case "11":
			if len(parts) == 2 {
				if code, ok := paletteRGBToSGR(parts[1], true); ok {
					p.Background = code
					p.Detected = true
				}
			}
		case "4":
			if len(parts) == 3 {
				idx, err := strconv.Atoi(strings.TrimSpace(parts[1]))
				if err == nil && idx >= 0 && idx < len(p.ANSI) {
					if code, ok := paletteRGBToSGR(parts[2], false); ok {
						p.ANSI[idx] = code
						p.Detected = true
					}
				}
			}
		case "2031":
			if len(parts) >= 2 {
				v := strings.ToLower(strings.TrimSpace(parts[1]))
				v = strings.Trim(v, `"`)
				if v == "light" || v == "1" || v == "0" {
					p.ReportedScheme = v
					p.Detected = true
				} else if v == "dark" || v == "2" {
					p.ReportedScheme = v
					p.Detected = true
				}
			}
		}
	}
	if p.Background != "" {
		p.Dark = paletteDarkFromSGR(p.Background)
	} else if p.ReportedScheme == "light" || p.ReportedScheme == "1" {
		p.Dark = false
	} else if p.ReportedScheme == "dark" || p.ReportedScheme == "2" {
		p.Dark = true
	} else if p.Foreground != "" {
		p.Dark = paletteDarkFromSGR(p.Foreground)
	} else {
		p.Dark = true
	}
	return p
}

func paletteRGBToSGR(value string, bg bool) (string, bool) {
	value = strings.TrimSpace(value)
	m := paletteRGBRe.FindStringSubmatch(value)
	if m == nil {
		return "", false
	}
	scale := func(s string) (int, bool) {
		n, err := strconv.ParseInt(s, 16, 64)
		if err != nil {
			return 0, false
		}
		switch len(s) {
		case 1:
			n = n * 0x11
		case 2:
			n = n * 0x101
		case 3:
			n = n >> 4
		case 4:
			n = n >> 8
		}
		return int(n), true
	}
	r, ok1 := scale(m[1])
	g, ok2 := scale(m[2])
	b, ok3 := scale(m[3])
	if !ok1 || !ok2 || !ok3 {
		return "", false
	}
	prefix := "38"
	if bg {
		prefix = "48"
	}
	return fmt.Sprintf("%s;2;%d;%d;%d", prefix, r, g, b), true
}

func paletteDarkFromSGR(code string) bool {
	parts := strings.Split(code, ";")
	if len(parts) < 5 {
		return true
	}
	r, _ := strconv.ParseFloat(parts[2], 64)
	g, _ := strconv.ParseFloat(parts[3], 64)
	b, _ := strconv.ParseFloat(parts[4], 64)
	lin := func(v float64) float64 {
		v /= 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	lum := 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
	return lum < 0.5
}

// ResolveAutomaticTheme maps an automatic theme selector ("auto" or
// "automatic") to light/dark using the queried palette; explicit theme names
// are returned unchanged.
func ResolveAutomaticTheme(name string, pal TerminalPalette) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "auto" || n == "automatic" {
		if pal.Detected && !pal.Dark {
			return "light"
		}
		return "dark"
	}
	return name
}

func initialEnv(name string) string { return os.Getenv(name) }

// TerminalColorDepth detects the supported color depth from the environment:
// "truecolor", "256", or "16".
func TerminalColorDepth() string {
	if strings.TrimSpace(initialEnv("NO_COLOR")) != "" {
		return "plain"
	}
	if strings.EqualFold(strings.TrimSpace(initialEnv("COLORTERM")), "truecolor") || strings.EqualFold(strings.TrimSpace(initialEnv("COLORTERM")), "24bit") {
		return "truecolor"
	}
	term := strings.ToLower(strings.TrimSpace(initialEnv("TERM")))
	if strings.Contains(term, "truecolor") || strings.Contains(term, "direct") {
		return "truecolor"
	}
	if strings.Contains(term, "256") {
		return "256"
	}
	return "16"
}

// EOF: "palette.go"
