// File: "theme_light_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/markdown"
)

func TestLightThemeBackgroundAndInputVisibility(t *testing.T) {
	th, ok := LookupTheme("light")
	if !ok {
		t.Fatal("light theme missing")
	}
	if th.Background != "48;5;255" {
		t.Fatalf("light background = %q, want 48;5;255", th.Background)
	}
	s := &session{colors: true, theme: th}
	row := s.applyBaseBackground(Paint("VisibleInput", th.Text, true), 80)
	if !strings.HasPrefix(row, "\x1b[48;5;255m") {
		t.Fatalf("row did not start with light background: %q", row)
	}
	if width := markdown.VisibleWidth(row); width != 80 {
		t.Fatalf("row width = %d, want 80: %q", width, row)
	}
	if !strings.Contains(row, "\x1b[0m\x1b[48;5;255m") {
		t.Fatalf("base background not re-applied after reset: %q", row)
	}
	rule := s.applyBaseBackground(Paint(strings.Repeat("─", 80), th.Rule, true), 80)
	if !strings.HasPrefix(rule, "\x1b[48;5;255m") || markdown.VisibleWidth(rule) != 80 {
		t.Fatalf("rule row lost light background: %q", rule)
	}
	contrast := sgrContrast(joinSGR(th.Text, th.Background), luminance(16, 16, 16))
	if contrast < 7 {
		t.Errorf("light input contrast %.2f < 7", contrast)
	}
	plain := &session{colors: false, theme: th}
	if got := plain.applyBaseBackground("VisibleInput", 80); got != "VisibleInput" {
		t.Errorf("plain row changed: %q", got)
	}
	dark, _ := LookupTheme("dark")
	if dark.Background != "" {
		t.Errorf("dark theme background = %q, want terminal default", dark.Background)
	}
	darkSession := &session{colors: true, theme: dark}
	if got := darkSession.applyBaseBackground("dark", 80); got != "dark" {
		t.Errorf("dark row with no base background changed: %q", got)
	}
}

// EOF: "theme_light_test.go"
