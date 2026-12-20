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
		"27 Language", "28 Subagent max depth", "29 Resource limits", "30 Strict config", "31 Project trust", "32 Hide thinking", "33 Auto-continue", "34 Tokens/sec window",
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
	// Resource limits submenu and strict config toggle.
	limitSteps := []struct {
		item, value, want string
	}{
		{"1", "45000", "applied: limits.bash-timeout-ms=45000"},
		{"2", "32768", "applied: limits.bash-max-output-bytes=32768"},
		{"3", "131072", "applied: limits.read-max-bytes=131072"},
		{"4", "100", "applied: limits.search-max-lines=100"},
		{"5", "60", "applied: limits.llm-timeout-seconds=60"},
		{"6", "7", "applied: limits.extension-timeout-seconds=7"},
		{"7", "100000", "applied: limits.session-max-tokens=100000"},
		{"8", "1.5", "applied: limits.session-max-cost=1.5"},
		{"9", "300", "applied: limits.session-max-duration-seconds=300"},
		{"10", "3", "applied: limits.parallel-subagents=3"},
		{"11", "256", "applied: limits.bash-memory-mb=256"},
		{"12", "64", "applied: limits.bash-process-max=64"},
		{"13", "10", "applied: limits.bash-file-size-mb=10"},
	}
	for _, st := range limitSteps {
		if out := s.handleMenu("29"); !strings.Contains(out, "Resource limits") {
			t.Fatalf("limits menu = %q", out)
		}
		prompt := s.handleMenu(st.item)
		if !strings.Contains(prompt, "enter limits.") {
			t.Fatalf("limit item %s prompt = %q", st.item, prompt)
		}
		if out := s.handleMenu(st.value); !strings.Contains(out, st.want) {
			t.Errorf("limit item %s value %q -> %q want %q", st.item, st.value, out, st.want)
		}
	}
	if out := s.handleMenu("31"); !strings.Contains(out, "select default-project-trust") {
		t.Fatalf("project trust prompt = %q", out)
	}
	if out := s.handleMenu("trusted"); !strings.Contains(out, "applied: default-project-trust=trusted") {
		t.Errorf("project trust set = %q", out)
	}
	loadedLimits, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loadedLimits.Limits.BashTimeoutMS != 45000 || loadedLimits.Limits.BashMaxOutputBytes != 32768 ||
		loadedLimits.Limits.ReadMaxBytes != 131072 || loadedLimits.Limits.SearchMaxLines != 100 ||
		loadedLimits.Limits.LLMTimeoutSeconds != 60 || loadedLimits.Limits.ExtensionTimeoutSeconds != 7 ||
		loadedLimits.Limits.SessionMaxTokens != 100000 || loadedLimits.Limits.SessionMaxCost != 1.5 ||
		loadedLimits.Limits.SessionMaxDurationSeconds != 300 || loadedLimits.Limits.ParallelSubagents != 3 ||
		loadedLimits.Limits.BashMemoryMB != 256 || loadedLimits.Limits.BashProcessMax != 64 || loadedLimits.Limits.BashFileSizeMB != 10 ||
		loadedLimits.StrictConfig || loadedLimits.DefaultProjectTrust != "trusted" {
		t.Errorf("persisted limits = %+v", loadedLimits)
	}
	// Invalid limit values are rejected fail-closed.
	s.handleMenu("29")
	s.handleMenu("1")
	if out := s.handleMenu("0"); !strings.Contains(out, "error:") {
		t.Errorf("invalid bash timeout = %q", out)
	}
	s.handleMenu("29")
	s.handleMenu("8")
	if out := s.handleMenu("-1"); !strings.Contains(out, "error:") {
		t.Errorf("invalid session cost = %q", out)
	}
	if out := s.handleMenu("30"); !strings.Contains(out, "strict-config: enabled") {
		t.Errorf("strict config toggle = %q", out)
	}
	if out := s.handleMenu("30"); !strings.Contains(out, "strict-config: disabled") {
		t.Errorf("strict config toggle back = %q", out)
	}
	if out := s.handleMenu("32"); !strings.Contains(out, "hide-thinking-block: enabled") {
		t.Errorf("hide thinking toggle = %q", out)
	}
	if out := s.handleMenu("32"); !strings.Contains(out, "hide-thinking-block: disabled") {
		t.Errorf("hide thinking toggle back = %q", out)
	}
	if out := s.handleMenu("33"); !strings.Contains(out, "auto-continue-at-usage-limit: enabled") {
		t.Errorf("auto-continue toggle = %q", out)
	}
	if out := s.handleMenu("33"); !strings.Contains(out, "auto-continue-at-usage-limit: disabled") {
		t.Errorf("auto-continue toggle back = %q", out)
	}
	if out := s.handleMenu("34"); !strings.Contains(out, "enter tps-window-seconds") {
		t.Errorf("tps-window prompt = %q", out)
	}
	if out := s.handleMenu("7"); !strings.Contains(out, "applied: tps-window-seconds=7") {
		t.Errorf("set tps-window-seconds = %q", out)
	}
	if out := s.handleMenu("34"); !strings.Contains(out, "enter tps-window-seconds") {
		t.Errorf("tps-window prompt again = %q", out)
	}
	if out := s.handleMenu("61"); !strings.Contains(out, "error: invalid tps-window-seconds") {
		t.Errorf("invalid tps-window-seconds = %q", out)
	}
	loadedTps, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loadedTps.TpsWindowSeconds != 7 {
		t.Errorf("persisted tps-window-seconds = %d, want 7", loadedTps.TpsWindowSeconds)
	}
	if out := s.handleMenu("27"); !strings.Contains(out, "select language") {
		t.Errorf("language prompt = %q", out)
	}
	if out := s.handleMenu("ru"); !strings.Contains(out, "язык: ru") || s.language() != "ru" {
		t.Errorf("set language ru = %q lang=%q", out, s.language())
	}
	if out := s.handleMenu("search timeout"); !strings.Contains(out, "limits") && !strings.Contains(out, "settings") {
		// settingsSearch works on the menu text; timeout appears in limit hints only via submenu
		if !strings.Contains(out, "settings matches:") {
			t.Errorf("settings search = %q", out)
		}
	}
	if out := s.handleMenu("search theme"); !strings.Contains(out, "Theme") {
		t.Errorf("settings search theme = %q", out)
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
