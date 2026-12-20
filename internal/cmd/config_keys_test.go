// File: "config_keys_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestConfigCLIFullKeysRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_SESSION_DIR", "")

	cases := []struct {
		key, value, want string
	}{
		{"tui-mode", "regular", "regular"},
		{"quiet-startup", "header", "header"},
		{"mouse", "false", "false"},
		{"log-level", "warn", "warn"},
		{"max-tokens", "4096", "4096"},
		{"max-steps", "12", "12"},
		{"session-dir", "/tmp/we-sessions", "/tmp/we-sessions"},
		{"redaction.entities", "EMAIL,URL", "EMAIL,URL"},
		{"redaction.allowlist", "alice@example.com,example.org", "alice@example.com,example.org"},
		{"redaction.tags", "SECRETWORD:CUSTOM,other:tag", "SECRETWORD:CUSTOM,other:TAG"},
		{"last-model", "local/llama3.1", "local/llama3.1"},
		{"compaction.enabled", "false", "false"},
		{"compaction.reserve-tokens", "4096", "4096"},
		{"compaction.keep-recent-tokens", "1000", "1000"},
		{"compaction.branch-summary", "true", "true"},
		{"ui.lang", "ru", "ru"},
		{"subagent-max-depth", "3", "3"},
		{"strict-config", "true", "true"},
	}
	for _, tc := range cases {
		code, out, errOut := runMainWithIO(t, "", "config", "set", tc.key, tc.value)
		if code != 0 || !strings.Contains(out, tc.key+":") {
			t.Fatalf("config set %s: code=%d out=%q err=%q", tc.key, code, out, errOut)
		}
		code, out, errOut = runMainWithIO(t, "", "config", "get", tc.key)
		if code != 0 || strings.TrimSpace(out) != tc.want {
			t.Fatalf("config get %s: code=%d out=%q want=%q err=%q", tc.key, code, out, tc.want, errOut)
		}
	}
	cfg, err := config.LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.TuiMode != "regular" || cfg.QuietStartup != "header" || cfg.Mouse || cfg.LogLevel != "warn" ||
		cfg.MaxTokens != 4096 || cfg.MaxSteps != 12 || cfg.SessionDir != "/tmp/we-sessions" ||
		cfg.LastModel != "local/llama3.1" || cfg.Redaction.Tags["SECRETWORD"] != "CUSTOM" ||
		cfg.Compaction.Enabled || cfg.Compaction.ReserveTokens != 4096 || cfg.Compaction.KeepRecentTokens != 1000 || !cfg.Compaction.BranchSummary ||
		cfg.UI.Lang != "ru" || cfg.SubagentMaxDepth != 3 || !cfg.StrictConfig {
		t.Errorf("persisted config = %+v", cfg)
	}
	for _, key := range []string{"tui-mode", "quiet-startup", "mouse", "log-level", "max-tokens", "max-steps",
		"session-dir", "redaction.entities", "redaction.allowlist", "redaction.tags", "last-model",
		"compaction.enabled", "compaction.reserve-tokens", "compaction.keep-recent-tokens", "compaction.branch-summary",
		"ui.lang", "subagent-max-depth", "strict-config"} {
		code, out, errOut := runMainWithIO(t, "", "config", "unset", key)
		if code != 0 || !strings.Contains(out, "reset: "+key) {
			t.Fatalf("config unset %s: code=%d out=%q err=%q", key, code, out, errOut)
		}
	}
	cfg, err = config.LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("LoadFile after unset: %v", err)
	}
	if cfg.TuiMode != "fullscreen" || cfg.QuietStartup != "false" || !cfg.Mouse || cfg.LogLevel != "info" ||
		cfg.MaxTokens != config.Default().MaxTokens || cfg.MaxSteps != config.Default().MaxSteps ||
		cfg.SessionDir != "" || cfg.LastModel != "" || len(cfg.Redaction.Tags) != 0 || len(cfg.Redaction.Entities) != 0 ||
		!cfg.Compaction.Enabled || cfg.Compaction.ReserveTokens != config.Default().Compaction.ReserveTokens ||
		cfg.Compaction.KeepRecentTokens != 0 || cfg.Compaction.BranchSummary || cfg.UI.Lang != config.Default().UI.Lang ||
		cfg.SubagentMaxDepth != config.Default().SubagentMaxDepth || cfg.StrictConfig {
		t.Errorf("config after unset = %+v", cfg)
	}

	// Invalid values are rejected fail-closed without applying.
	for _, args := range [][]string{
		{"config", "set", "tui-mode", "bogus"},
		{"config", "set", "quiet-startup", "bogus"},
		{"config", "set", "mouse", "maybe"},
		{"config", "set", "max-tokens", "0"},
		{"config", "set", "max-steps", "-1"},
		{"config", "set", "last-model", "not-a-ref"},
		{"config", "set", "compaction.reserve-tokens", "-1"},
		{"config", "set", "compaction.keep-recent-tokens", "-1"},
		{"config", "set", "compaction.enabled", "maybe"},
		{"config", "set", "ui.lang", "de"},
		{"config", "set", "subagent-max-depth", "0"},
		{"config", "set", "strict-config", "maybe"},
	} {
		code, _, errOut := runMainWithIO(t, "", args...)
		if code == 0 {
			t.Errorf("%v unexpectedly succeeded (err=%q)", args, errOut)
		}
	}
	_ = os.Remove(filepath.Join(dir, "config.yaml"))
}

// EOF: "config_keys_test.go"
