// File: "theme_contrast_test.go"

package tui

import (
	"math"
	"regexp"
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

var sgrNumRE = regexp.MustCompile(`(?:38|48);5;(\d+)`)

func sgrContrast(code string, defaultBG float64) float64 {
	m := sgrNumRE.FindAllStringSubmatch(code, -1)
	if len(m) == 0 {
		return 0
	}
	fg, _ := strconv.Atoi(m[0][1])
	fr, fg2, fb := xtermRGB(fg)
	fgL := luminance(fr, fg2, fb)
	bgL := defaultBG
	if len(m) > 1 {
		bg, _ := strconv.Atoi(m[1][1])
		br, bg2, bb := xtermRGB(bg)
		bgL = luminance(br, bg2, bb)
	}
	return contrastRatio(fgL, bgL)
}

func TestThemeContrastAllBuiltins(t *testing.T) {
	for _, name := range BuiltinThemeNames {
		th, ok := LookupTheme(name)
		if !ok {
			t.Errorf("builtin theme %s missing", name)
			continue
		}
		bg := luminance(16, 16, 16)
		if name == "light" {
			bg = luminance(255, 255, 255)
		}
		rule := th.Rule
		if rule == "" {
			t.Errorf("%s.rule empty (explicit theme rule color required)", name)
			rule = th.Muted
		}
		footer := th.Footer
		if footer == "" {
			footer = th.Muted
		}
		fields := map[string]string{
			"header": th.Header, "accent": th.Accent, "muted": th.Muted,
			"error": th.Error, "success": th.Success, "warning": th.Warning,
			"prompt": th.Prompt, "text": th.Text, "rule": rule, "footer": footer,
		}
		for field, code := range fields {
			if strings.TrimSpace(code) == "" {
				t.Errorf("%s.%s empty", name, field)
				continue
			}
			minContrast := 3.0
			if field == "rule" {
				minContrast = 4.5
			}
			if ratio := sgrContrast(code, bg); ratio < minContrast {
				t.Errorf("%s.%s contrast %.2f < %.1f (code %q)", name, field, ratio, minContrast, code)
			}
		}
		pairs := []struct {
			name string
			fg   string
			bg   string
		}{
			{"userMessage", th.UserMessageText, th.UserMessageBg},
			{"assistantMessage", th.AssistantMessageText, th.AssistantMessageBg},
			{"intermediate", th.IntermediateText, th.IntermediateBg},
		}
		for _, pair := range pairs {
			if strings.TrimSpace(pair.fg) == "" {
				t.Errorf("%s.%s empty", name, pair.name)
				continue
			}
			code := joinSGR(pair.fg, pair.bg)
			if ratio := sgrContrast(code, bg); ratio < 3.0 {
				t.Errorf("%s.%s contrast %.2f < 3.0 (code %q)", name, pair.name, ratio, code)
			}
		}
	}
}

// EOF: "theme_contrast_test.go"
