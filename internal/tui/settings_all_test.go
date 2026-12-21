// File: "settings_all_test.go"

package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
)

// tuiFileCmd builds the per-file slash command form (ADR-0034) from a
// canonical branch:path test key.
func tuiFileCmd(key, value string) string {
	branch, path, _ := strings.Cut(key, ":")
	if value == "" {
		return "/" + branch + " " + path
	}
	return "/" + branch + " " + path + " " + value
}

func TestConfigTreeCoversAllConfigSections(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	s := &session{
		opts:      Options{WorkDir: t.TempDir(), Config: cfg},
		cfg:       cfg,
		mode:      "chat",
		redaction: redact.NewDefault(),
	}
	out := s.handleCommand("/config")
	if !strings.Contains(out, "[config] Configuration (config)") || !strings.Contains(out, "config:theme") {
		t.Errorf("config branch view missing visible canonical path config:theme:\n%s", out)
	}
	view := s.configMenuView()
	if view.Path != "config" {
		t.Errorf("bare /config path = %+v", view)
	}
	got := map[string]bool{}
	for _, it := range view.Items {
		got[it.Value] = true
	}
	for _, want := range []string{
		"theme", "quiet-startup", "tui-mode", "log-level", "max-tokens", "max-steps",
		"session-dir", "redaction", "compaction", "ui", "subagent-max-depth", "limits",
		"strict-config", "default-project-trust", "hide-thinking-block",
		"auto-continue-at-usage-limit", "tps-window-seconds", "permission-mode",
	} {
		if !got[want] {
			t.Errorf("config branch children missing %q: %v", want, got)
		}
	}
	s.closeConfigMenu()
	steps := []struct {
		path, value, want string
	}{
		{"config:quiet-startup", "header", "applied: config:quiet-startup=header"},
		{"config:tui-mode", "regular", "applied: config:tui-mode=regular"},
		{"config:log-level", "warn", "applied: config:log-level=warn"},
		{"config:max-tokens", "4096", "applied: config:max-tokens=4096"},
		{"config:max-steps", "12", "applied: config:max-steps=12"},
		{"config:session-dir", "/tmp/we-sess", "applied: config:session-dir=/tmp/we-sess"},
		{"config:redaction.entities", "EMAIL,URL", "applied: config:redaction.entities=EMAIL,URL"},
		{"config:redaction.allowlist", "alice@example.com", "applied: config:redaction.allowlist=alice@example.com"},
		{"config:redaction.tags", "SECRETWORD:CUSTOM", "applied: config:redaction.tags=SECRETWORD:CUSTOM"},
		{"config:compaction.reserve-tokens", "8192", "applied: config:compaction.reserve-tokens=8192"},
		{"config:compaction.keep-recent-tokens", "500", "applied: config:compaction.keep-recent-tokens=500"},
		{"config:ui.lang", "en", "applied: config:ui.lang=en"},
		{"config:subagent-max-depth", "2", "applied: config:subagent-max-depth=2"},
		{"config:strict-config", "true", "applied: config:strict-config=true"},
		{"config:hide-thinking-block", "true", "applied: config:hide-thinking-block=true"},
		{"config:auto-continue-at-usage-limit", "true", "applied: config:auto-continue-at-usage-limit=true"},
		{"config:tps-window-seconds", "7", "applied: config:tps-window-seconds=7"},
		{"config:default-project-trust", "trusted", "applied: config:default-project-trust=trusted"},
	}
	for _, st := range steps {
		if out := s.handleCommand(tuiFileCmd(st.path, st.value)); !strings.Contains(out, st.want) {
			t.Errorf("set %s=%s -> %q want %q", st.path, st.value, out, st.want)
		}
	}
	limitSteps := []struct{ path, value string }{
		{"config:limits.bash-timeout-ms", "45000"},
		{"config:limits.bash-max-output-bytes", "32768"},
		{"config:limits.read-max-bytes", "131072"},
		{"config:limits.search-max-lines", "100"},
		{"config:limits.llm-timeout-seconds", "60"},
		{"config:limits.extension-timeout-seconds", "7"},
		{"config:limits.session-max-tokens", "100000"},
		{"config:limits.session-max-cost", "1.5"},
		{"config:limits.session-max-duration-seconds", "300"},
		{"config:limits.parallel-subagents", "3"},
		{"config:limits.bash-memory-mb", "256"},
		{"config:limits.bash-process-max", "64"},
		{"config:limits.bash-file-size-mb", "10"},
	}
	for _, st := range limitSteps {
		if out := s.handleCommand(tuiFileCmd(st.path, st.value)); !strings.Contains(out, "applied: "+st.path+"="+st.value) {
			t.Errorf("set %s=%s -> %q", st.path, st.value, out)
		}
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.QuietStartup != "header" || loaded.TuiMode != "regular" || loaded.LogLevel != "warn" ||
		loaded.MaxTokens != 4096 || loaded.MaxSteps != 12 || loaded.SessionDir != "/tmp/we-sess" ||
		loaded.Redaction.Tags["SECRETWORD"] != "CUSTOM" || len(loaded.Redaction.Entities) != 2 ||
		loaded.Compaction.ReserveTokens != 8192 || loaded.Compaction.KeepRecentTokens != 500 ||
		!loaded.StrictConfig || loaded.DefaultProjectTrust != "trusted" ||
		!loaded.HideThinkingBlock || !loaded.AutoContinueAtUsageLimit || loaded.TpsWindowSeconds != 7 ||
		loaded.Limits.BashTimeoutMS != 45000 || loaded.Limits.BashMaxOutputBytes != 32768 ||
		loaded.Limits.ReadMaxBytes != 131072 || loaded.Limits.SearchMaxLines != 100 ||
		loaded.Limits.LLMTimeoutSeconds != 60 || loaded.Limits.ExtensionTimeoutSeconds != 7 ||
		loaded.Limits.SessionMaxTokens != 100000 || loaded.Limits.SessionMaxCost != 1.5 ||
		loaded.Limits.SessionMaxDurationSeconds != 300 || loaded.Limits.ParallelSubagents != 3 ||
		loaded.Limits.BashMemoryMB != 256 || loaded.Limits.BashProcessMax != 64 || loaded.Limits.BashFileSizeMB != 10 {
		t.Errorf("persisted settings = %+v", loaded)
	}
	// Booleans accept both values and invalid values fail closed.
	if out := s.handleCommand("/config compaction.enabled false"); !strings.Contains(out, "applied: config:compaction.enabled=false") {
		t.Errorf("disable compaction = %q", out)
	}
	if out := s.handleCommand("/config compaction.branch-summary true"); !strings.Contains(out, "applied: config:compaction.branch-summary=true") {
		t.Errorf("enable branch summary = %q", out)
	}
	before, _ := os.ReadFile(config.DefaultPath(config.DefaultDir()))
	if out := s.handleCommand("/config limits.bash-timeout-ms 0"); !strings.Contains(out, "error:") {
		t.Errorf("invalid bash timeout = %q", out)
	}
	if out := s.handleCommand("/config tps-window-seconds 61"); !strings.Contains(out, "error:") {
		t.Errorf("invalid tps window = %q", out)
	}
	after, _ := os.ReadFile(config.DefaultPath(config.DefaultDir()))
	if string(before) != string(after) {
		t.Errorf("invalid values modified config.yaml")
	}
	// Live redaction options apply without restart.
	masked := s.redaction.Mask("SECRETWORD")
	if !strings.HasPrefix(masked, "__WE_") {
		t.Errorf("live redaction tag not applied: %q", masked)
	}
	if out := s.handleCommand("/config redaction.policy send"); !strings.Contains(out, "warning: redaction policy send") {
		t.Errorf("redaction warning missing: %q", out)
	}
}

// EOF: "settings_all_test.go"
