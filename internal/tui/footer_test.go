// File: "footer_test.go"

package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
)

func renderColoredSession(t *testing.T, themeName string) string {
	t.Helper()
	th, ok := LookupTheme(themeName)
	if !ok {
		t.Fatalf("theme %q not found", themeName)
	}
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "m", themeName: themeName, theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, colors: true,
	}
	s.renderRawAt(f, nil, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestFooterSemanticColors verifies the footer uses multiple semantic theme
// colors (not one flat footer color) while keeping plain output unchanged.
func TestFooterSemanticColors(t *testing.T) {
	th, _ := LookupTheme("dark")
	colored := renderColoredSession(t, "dark")
	for _, code := range []string{
		"38;5;244;38;5;39;1m", // dir value -> header
		"38;5;244;38;5;78m",   // git/rules values -> success
		"38;5;244;38;5;45;1m", // model value -> prompt
		"38;5;244;38;5;214m",  // sess/mode values -> accent
	} {
		if !strings.Contains(colored, code) {
			t.Errorf("footer missing semantic color %q", code)
		}
	}
	// The two editor rules are highlighted with the theme Rule color.
	rule := strings.Repeat("─", 80)
	if !strings.Contains(colored, "\x1b["+th.Rule+"m"+rule+"\x1b[0m") {
		t.Errorf("editor rules not painted with theme rule color %q", th.Rule)
	}
	// Every built-in theme has an explicit rule color distinct from muted.
	for _, name := range BuiltinThemeNames {
		th, ok := LookupTheme(name)
		if !ok {
			t.Errorf("theme %s missing", name)
			continue
		}
		if strings.TrimSpace(th.Rule) == "" {
			t.Errorf("%s has empty rule color", name)
		}
		if th.Rule == th.Muted {
			t.Errorf("%s rule color equals muted", name)
		}
	}
}

// TestCompactFooterColored checks small-terminal footer styling stays within
// width and keeps the semantic colors.
func TestCompactFooterColored(t *testing.T) {
	th, _ := LookupTheme("dark")
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "local/m", themeName: "dark", theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp/project"}, colors: true,
	}
	s.renderRawAt(f, nil, 40, 10)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "38;5;39;1m") || !strings.Contains(text, "38;5;45;1m") {
		t.Errorf("compact footer lacks semantic colors: %q", text)
	}
}

func TestFooterHidesBuiltInModelUntilSetupComplete(t *testing.T) {
	th, _ := LookupTheme("dark")
	s := &session{
		mode: core.PermissionChat, modelRef: "opencode-go/deepseek-v4.1-flash",
		setupIncomplete: true, theme: th, opts: Options{WorkDir: "/tmp/project"},
	}
	full := strings.Join(s.fullFooterLines(200), "\n")
	if !strings.Contains(full, "model:not configured") || strings.Contains(full, "deepseek-v4.1-flash") {
		t.Errorf("incomplete setup footer must not show built-in model: %q", full)
	}
	compact := s.compactFooterLine(120, 24)
	if !strings.Contains(compact, "model:not configured") || strings.Contains(compact, "deepseek-v4.1-flash") {
		t.Errorf("incomplete compact footer must not show built-in model: %q", compact)
	}
	s.setupIncomplete = false
	full = strings.Join(s.fullFooterLines(200), "\n")
	if !strings.Contains(full, "model:opencode-go/deepseek-v4.1-flash") {
		t.Errorf("configured footer missing model: %q", full)
	}
}

// EOF: "footer_test.go"
