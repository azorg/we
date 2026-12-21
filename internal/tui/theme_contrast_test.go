// File: "theme_contrast_test.go"

package tui

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func xtermRGB(n int) (float64, float64, float64) {
	base := [][3]int{
		{0, 0, 0}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0},
		{0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
		{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
		{0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	}
	if n >= 0 && n < 16 {
		c := base[n]
		return float64(c[0]), float64(c[1]), float64(c[2])
	}
	if n >= 16 && n < 232 {
		vals := []float64{0, 95, 135, 175, 215, 255}
		n -= 16
		return vals[n/36], vals[(n%36)/6], vals[n%6]
	}
	v := float64(8 + (n-232)*10)
	return v, v, v
}

func luminance(r, g, b float64) float64 {
	f := func(x float64) float64 {
		x /= 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(b)
}

func contrastRatio(a, b float64) float64 {
	hi, lo := math.Max(a, b), math.Min(a, b)
	return (hi + 0.05) / (lo + 0.05)
}

// sgrColor is one parsed SGR foreground or background color (256-color or
// truecolor) reduced to its perceived luminance.
type sgrColor struct {
	lum float64
	set bool
}

// parseSGRColor parses an SGR parameter string and returns its foreground
// and background colors. Attribute-only codes (1, 3, 9, ...) parse with
// both colors unset. The ok result is false for malformed color parameters.
func parseSGRColor(code string) (fg, bg sgrColor, ok bool) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(code), ";"), ";")
	ok = true
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p == "" {
			continue
		}
		if p != "38" && p != "48" {
			if _, err := strconv.Atoi(p); err != nil {
				return fg, bg, false
			}
			continue
		}
		if i+2 < len(parts) && parts[i+1] == "5" {
			n, err := strconv.Atoi(parts[i+2])
			if err != nil || n < 0 || n > 255 {
				return fg, bg, false
			}
			r, g, b := xtermRGB(n)
			c := sgrColor{lum: luminance(r, g, b), set: true}
			if p == "38" {
				fg = c
			} else {
				bg = c
			}
			i += 2
			continue
		}
		if i+4 < len(parts) && parts[i+1] == "2" {
			vals := [3]float64{}
			for j := 0; j < 3; j++ {
				n, err := strconv.Atoi(parts[i+2+j])
				if err != nil || n < 0 || n > 255 {
					return fg, bg, false
				}
				vals[j] = float64(n)
			}
			c := sgrColor{lum: luminance(vals[0], vals[1], vals[2]), set: true}
			if p == "38" {
				fg = c
			} else {
				bg = c
			}
			i += 4
			continue
		}
		return fg, bg, false
	}
	return fg, bg, ok
}

// sgrContrast returns the contrast ratio of the foreground SGR color in code
// against its own background color or defaultBG (luminance) when absent.
func sgrContrast(code string, defaultBG float64) float64 {
	fg, bg, ok := parseSGRColor(code)
	if !ok || !fg.set {
		return 0
	}
	bgL := defaultBG
	if bg.set {
		bgL = bg.lum
	}
	return contrastRatio(fg.lum, bgL)
}

// themeContrastMin is the we contrast threshold (WCAG >=3.0) for all
// semantic theme tokens except the editor rule (>=4.5, REQ-TUI-004).
const (
	themeContrastMin     = 3.0
	themeRuleContrastMin = 4.5
)

// TestThemeContrastAllBuiltins verifies REQ-TUI-040: every built-in theme
// provides readable contrast for every semantic token, both against the
// theme base background and for paired text/background tokens. The test
// iterates the actual Theme struct fields so a new token cannot bypass it.
func TestThemeContrastAllBuiltins(t *testing.T) {
	rt := reflect.TypeOf(Theme{})
	defaultBG := sgrColor{lum: luminance(16, 16, 16), set: true}
	optionalEmpty := map[string]bool{"IntermediateBg": true}
	for _, name := range BuiltinThemeNames {
		th, ok := LookupTheme(name)
		if !ok {
			t.Errorf("builtin theme %s missing", name)
			continue
		}
		base := defaultBG
		if strings.TrimSpace(th.Background) != "" {
			_, bg, ok := parseSGRColor(th.Background)
			if !ok || !bg.set {
				t.Errorf("%s.background %q is not a valid SGR background", name, th.Background)
				continue
			}
			base = bg
		}
		covered := map[string]bool{}
		v := reflect.ValueOf(th)
		for i := 0; i < rt.NumField(); i++ {
			field := rt.Field(i)
			if field.Type.Kind() != reflect.String || field.Name == "Name" || field.Name == "Background" {
				continue
			}
			value := v.Field(i).String()
			if strings.TrimSpace(value) == "" {
				if !optionalEmpty[field.Name] {
					t.Errorf("%s.%s empty", name, field.Name)
				}
				covered[field.Name] = true
				continue
			}
			fg, bg, ok := parseSGRColor(value)
			if !ok {
				t.Errorf("%s.%s %q is not valid SGR", name, field.Name, value)
				covered[field.Name] = true
				continue
			}
			if !fg.set {
				// Attribute-only tokens inherit the text color; background-only
				// tokens are verified by the pair checks below.
				if !bg.set {
					covered[field.Name] = true
				}
				continue
			}
			covered[field.Name] = true
			target := base
			if bg.set {
				target = bg
			}
			min := themeContrastMin
			if field.Name == "Rule" {
				min = themeRuleContrastMin
			}
			ratio := contrastRatio(fg.lum, target.lum)
			if ratio < min {
				t.Errorf("%s.%s contrast %.2f < %.1f (code %q)", name, field.Name, ratio, min, value)
			}
		}
		pairs := []struct {
			name    string
			fg      string
			bg      string
			bgField string
		}{
			{"userMessage", th.UserMessageText, th.UserMessageBg, "UserMessageBg"},
			{"assistantMessage", th.AssistantMessageText, th.AssistantMessageBg, "AssistantMessageBg"},
			{"intermediate", th.IntermediateText, th.IntermediateBg, "IntermediateBg"},
			{"customMessage", th.CustomMessageText, th.CustomMessageBg, "CustomMessageBg"},
			{"toolPending.title", th.ToolTitle, th.ToolPendingBg, "ToolPendingBg"},
			{"toolPending.output", th.ToolOutput, th.ToolPendingBg, "ToolPendingBg"},
			{"toolSuccess.title", th.ToolTitle, th.ToolSuccessBg, "ToolSuccessBg"},
			{"toolSuccess.output", th.ToolOutput, th.ToolSuccessBg, "ToolSuccessBg"},
			{"toolError.error", th.Error, th.ToolErrorBg, "ToolErrorBg"},
			{"selectedItem", th.Text, th.SelectedBg, "SelectedBg"},
		}
		for _, pair := range pairs {
			covered[pair.bgField] = true
			fg, fgBG, ok := parseSGRColor(pair.fg)
			if !ok || !fg.set {
				t.Errorf("%s.%s has no foreground color (code %q)", name, pair.name, pair.fg)
				continue
			}
			target := base
			if fgBG.set {
				target = fgBG
			}
			if strings.TrimSpace(pair.bg) != "" {
				_, bg, ok := parseSGRColor(pair.bg)
				if !ok || !bg.set {
					t.Errorf("%s.%s background %q is not valid SGR", name, pair.name, pair.bg)
					continue
				}
				target = bg
			}
			if ratio := contrastRatio(fg.lum, target.lum); ratio < themeContrastMin {
				t.Errorf("%s.%s contrast %.2f < %.1f (fg %q bg %q)", name, pair.name, ratio, themeContrastMin, pair.fg, pair.bg)
			}
		}
		for i := 0; i < rt.NumField(); i++ {
			field := rt.Field(i)
			if field.Type.Kind() != reflect.String || field.Name == "Name" || field.Name == "Background" {
				continue
			}
			if !covered[field.Name] {
				t.Errorf("%s.%s is not covered by the contrast checks", name, field.Name)
			}
		}
	}
}

// EOF: "theme_contrast_test.go"
