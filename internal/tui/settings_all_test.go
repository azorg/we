// File: "settings_all_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
)

func TestSettingsMenuAllConfigSections(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	s := &session{
		opts:      Options{WorkDir: t.TempDir(), Config: cfg},
		cfg:       cfg,
		mode:      "chat",
		redaction: redact.NewDefault(),
	}
	menu := s.settingsMenuText()
	for _, want := range []string{
		"14 Quiet startup", "15 TUI mode", "16 Log level", "17 Max tokens",
		"18 Max steps", "19 Session dir", "20 Redaction entities",
		"21 Redaction allowlist", "22 Redaction tags", "23 Compaction",
		"24 Compaction reserve", "25 Compaction keep", "26 Branch summary",
		"27 Language", "28 Subagent max depth",
	} {
		if !strings.Contains(menu, want) {
			t.Errorf("settings menu missing %q:\n%s", want, menu)
		}
	}
	steps := []struct {
		item, value, want string
	}{
		{"14", "header", "applied: quiet-startup=header"},
		{"15", "regular", "applied: tui-mode=regular"},
		{"16", "warn", "applied: log-level=warn"},
		{"17", "4096", "applied: max-tokens=4096"},
		{"18", "12", "applied: max-steps=12"},
		{"19", "/tmp/we-sess", "applied: session-dir=/tmp/we-sess"},
		{"20", "EMAIL,URL", "applied: redaction.entities=EMAIL,URL"},
		{"21", "alice@example.com", "applied: redaction.allowlist=alice@example.com"},
		{"22", "SECRETWORD:CUSTOM", "applied: redaction.tags=SECRETWORD:CUSTOM"},
		{"24", "8192", "applied: compaction.reserve-tokens=8192"},
		{"25", "500", "applied: compaction.keep-recent-tokens=500"},
		{"27", "en", "language: en"},
		{"28", "2", "applied: subagent-max-depth=2"},
	}
	for _, st := range steps {
		prompt := s.handleMenu(st.item)
		if !strings.Contains(prompt, "enter") && !strings.Contains(prompt, "select") {
			t.Fatalf("item %s prompt = %q", st.item, prompt)
		}
		out := s.handleMenu(st.value)
		if !strings.Contains(out, st.want) {
			t.Errorf("item %s value %q -> %q, want %q", st.item, st.value, out, st.want)
		}
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.QuietStartup != "header" || loaded.TuiMode != "regular" || loaded.LogLevel != "warn" ||
		loaded.MaxTokens != 4096 || loaded.MaxSteps != 12 || loaded.SessionDir != "/tmp/we-sess" ||
		loaded.Redaction.Tags["SECRETWORD"] != "CUSTOM" || len(loaded.Redaction.Entities) != 2 ||
		loaded.Compaction.ReserveTokens != 8192 || loaded.Compaction.KeepRecentTokens != 500 {
		t.Errorf("persisted settings = %+v", loaded)
	}
	if out := s.handleMenu("23"); !strings.Contains(out, "compaction: disabled") {
		t.Errorf("toggle compaction = %q", out)
	}
	if out := s.handleMenu("26"); !strings.Contains(out, "branch summary: enabled") {
		t.Errorf("toggle branch summary = %q", out)
	}
	if out := s.handleMenu("27"); !strings.Contains(out, "select language") {
		t.Errorf("language prompt = %q", out)
	}
	if out := s.handleMenu("ru"); !strings.Contains(out, "язык: ru") || s.language() != "ru" {
		t.Errorf("set language ru = %q lang=%q", out, s.language())
	}
	// Redaction options apply live without restart.
	masked := s.redaction.Mask("SECRETWORD")
	if !strings.HasPrefix(masked, "__WE_") {
		t.Errorf("live redaction tag not applied: %q", masked)
	}
	if got := s.redaction.Mask("https://example.com/path"); !strings.HasPrefix(got, "__WE_") {
		t.Errorf("configured URL entity not masked: %q", got)
	}
	if got := s.redaction.Mask("/home/user/secret/file.txt"); got != "/home/user/secret/file.txt" {
		t.Errorf("unconfigured PATH entity was masked: %q", got)
	}
}

// EOF: "settings_all_test.go"
