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
		{"hide-thinking-block", "true", "true"},
		{"tps-window-seconds", "7", "7"},
		{"mouse", "false", "false"},
		{"log-level", "warn", "warn"},
		{"max-tokens", "4096", "4096"},
		{"max-steps", "12", "12"},
		{"auto-continue-at-usage-limit", "true", "true"},
		{"session-dir", "/tmp/we-sessions", "/tmp/we-sessions"},
		{"redaction.disable", "true", "true"},
		{"redaction.entities", "EMAIL,URL", "EMAIL,URL"},
		{"redaction.allowlist", "alice@example.com,example.org", "alice@example.com,example.org"},
		{"redaction.tags", "SECRETWORD:CUSTOM,other:tag", "SECRETWORD:CUSTOM,other:TAG"},
		{"redaction.style", "surrogate", "surrogate"},
		{"redaction.markers.enabled", "false", "false"},
		{"redaction.markers.prefix", "#tag[", "#tag["},
		{"redaction.markers.close", "]", "]"},
		{"redaction.markers.escape", "~", "~"},
		{"last-model", "local/llama3.1", "local/llama3.1"},
		{"compaction.enabled", "false", "false"},
		{"compaction.reserve-tokens", "4096", "4096"},
		{"compaction.keep-recent-tokens", "1000", "1000"},
		{"compaction.branch-summary", "true", "true"},
		{"ui.lang", "ru", "ru"},
		{"subagent-max-depth", "3", "3"},
		{"strict-config", "true", "true"},
		{"default-project-trust", "trusted", "trusted"},
		{"limits.bash-timeout-ms", "45000", "45000"},
		{"limits.bash-max-output-bytes", "32768", "32768"},
		{"limits.read-max-bytes", "131072", "131072"},
		{"limits.search-max-lines", "100", "100"},
		{"limits.llm-timeout-seconds", "60", "60"},
		{"limits.extension-timeout-seconds", "7", "7"},
		{"limits.session-max-tokens", "100000", "100000"},
		{"limits.session-max-cost", "1.5", "1.5"},
		{"limits.session-max-duration-seconds", "300", "300"},
		{"limits.parallel-subagents", "3", "3"},
		{"limits.bash-memory-mb", "256", "256"},
		{"limits.bash-process-max", "64", "64"},
		{"limits.bash-file-size-mb", "10", "10"},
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
	if cfg.TuiMode != "regular" || cfg.QuietStartup != "header" || !cfg.HideThinkingBlock || cfg.TpsWindowSeconds != 7 || cfg.Mouse || cfg.LogLevel != "warn" ||
		cfg.MaxTokens != 4096 || cfg.MaxSteps != 12 || !cfg.AutoContinueAtUsageLimit || cfg.SessionDir != "/tmp/we-sessions" ||
		cfg.LastModel != "local/llama3.1" || !cfg.Redaction.Disable || cfg.Redaction.Tags["SECRETWORD"] != "CUSTOM" ||
		cfg.Compaction.Enabled || cfg.Compaction.ReserveTokens != 4096 || cfg.Compaction.KeepRecentTokens != 1000 || !cfg.Compaction.BranchSummary ||
		cfg.UI.Lang != "ru" || cfg.SubagentMaxDepth != 3 || !cfg.StrictConfig || cfg.DefaultProjectTrust != "trusted" ||
		cfg.Limits.BashTimeoutMS != 45000 || cfg.Limits.BashMaxOutputBytes != 32768 ||
		cfg.Limits.ReadMaxBytes != 131072 || cfg.Limits.SearchMaxLines != 100 ||
		cfg.Limits.LLMTimeoutSeconds != 60 || cfg.Limits.ExtensionTimeoutSeconds != 7 ||
		cfg.Limits.SessionMaxTokens != 100000 || cfg.Limits.SessionMaxCost != 1.5 ||
		cfg.Limits.SessionMaxDurationSeconds != 300 || cfg.Limits.ParallelSubagents != 3 ||
		cfg.Limits.BashMemoryMB != 256 || cfg.Limits.BashProcessMax != 64 || cfg.Limits.BashFileSizeMB != 10 {
		t.Errorf("persisted config = %+v", cfg)
	}
	for _, key := range []string{"tui-mode", "quiet-startup", "mouse", "log-level", "max-tokens", "max-steps", "auto-continue-at-usage-limit",
		"session-dir", "redaction.disable", "redaction.entities", "redaction.allowlist", "redaction.tags", "redaction.style",
		"redaction.markers.enabled", "redaction.markers.prefix", "redaction.markers.close", "redaction.markers.escape", "last-model",
		"compaction.enabled", "compaction.reserve-tokens", "compaction.keep-recent-tokens", "compaction.branch-summary",
		"ui.lang", "subagent-max-depth", "strict-config", "default-project-trust", "hide-thinking-block", "tps-window-seconds",
		"limits.bash-timeout-ms", "limits.bash-max-output-bytes", "limits.read-max-bytes",
		"limits.search-max-lines", "limits.llm-timeout-seconds", "limits.extension-timeout-seconds",
		"limits.session-max-tokens", "limits.session-max-cost", "limits.session-max-duration-seconds", "limits.parallel-subagents",
		"limits.bash-memory-mb", "limits.bash-process-max", "limits.bash-file-size-mb"} {
		code, out, errOut := runMainWithIO(t, "", "config", "unset", key)
		if code != 0 || !strings.Contains(out, "reset: "+key) {
			t.Fatalf("config unset %s: code=%d out=%q err=%q", key, code, out, errOut)
		}
	}
	cfg, err = config.LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("LoadFile after unset: %v", err)
	}
	if cfg.TuiMode != "fullscreen" || cfg.QuietStartup != "false" || cfg.HideThinkingBlock || cfg.TpsWindowSeconds != config.DefaultTpsWindowSeconds || !cfg.Mouse || cfg.LogLevel != "info" ||
		cfg.MaxTokens != config.Default().MaxTokens || cfg.MaxSteps != config.Default().MaxSteps ||
		cfg.AutoContinueAtUsageLimit || cfg.SessionDir != "" || cfg.LastModel != "" || cfg.Redaction.Disable || len(cfg.Redaction.Tags) != 0 || len(cfg.Redaction.Entities) != 0 ||
		!cfg.Compaction.Enabled || cfg.Compaction.ReserveTokens != config.Default().Compaction.ReserveTokens ||
		cfg.Compaction.KeepRecentTokens != 0 || cfg.Compaction.BranchSummary || cfg.UI.Lang != config.Default().UI.Lang ||
		cfg.SubagentMaxDepth != config.Default().SubagentMaxDepth || cfg.StrictConfig || cfg.DefaultProjectTrust != config.Default().DefaultProjectTrust ||
		cfg.Limits.BashTimeoutMS != config.Default().Limits.BashTimeoutMS ||
		cfg.Limits.SessionMaxTokens != 0 || cfg.Limits.SessionMaxCost != 0 {
		t.Errorf("config after unset = %+v", cfg)
	}
	if cfg.Redaction.Style != "" || cfg.Redaction.Markers != nil {
		t.Errorf("redaction markers/style after unset = %+v", cfg.Redaction)
	}

	// Invalid values are rejected fail-closed without applying.
	for _, args := range [][]string{
		{"config", "set", "tui-mode", "bogus"},
		{"config", "set", "quiet-startup", "bogus"},
		{"config", "set", "mouse", "maybe"},
		{"config", "set", "hide-thinking-block", "maybe"},
		{"config", "set", "tps-window-seconds", "0"},
		{"config", "set", "tps-window-seconds", "61"},
		{"config", "set", "tps-window-seconds", "x"},
		{"config", "set", "max-tokens", "0"},
		{"config", "set", "max-steps", "-1"},
		{"config", "set", "auto-continue-at-usage-limit", "maybe"},
		{"config", "set", "last-model", "not-a-ref"},
		{"config", "set", "compaction.reserve-tokens", "-1"},
		{"config", "set", "compaction.keep-recent-tokens", "-1"},
		{"config", "set", "compaction.enabled", "maybe"},
		{"config", "set", "ui.lang", "de"},
		{"config", "set", "subagent-max-depth", "0"},
		{"config", "set", "strict-config", "maybe"},
		{"config", "set", "default-project-trust", "bogus"},
		{"config", "set", "limits.bash-timeout-ms", "0"},
		{"config", "set", "limits.session-max-tokens", "-1"},
		{"config", "set", "limits.session-max-cost", "-0.1"},
		{"config", "set", "redaction.disable", "maybe"},
		{"config", "set", "redaction.enabled", "false"},
		{"config", "set", "redaction.style", "bogus"},
		{"config", "set", "redaction.markers.enabled", "maybe"},
		{"config", "set", "redaction.markers.prefix", ""},
		{"config", "set", "redaction.markers.escape", ""},
		{"config", "set", "limits.parallel-subagents", "0"},
		{"config", "set", "limits.bash-memory-mb", "-1"},
		{"config", "set", "limits.bash-process-max", "-1"},
		{"config", "set", "limits.bash-file-size-mb", "-1"},
	} {
		code, _, errOut := runMainWithIO(t, "", args...)
		if code == 0 {
			t.Errorf("%v unexpectedly succeeded (err=%q)", args, errOut)
		}
	}
	_ = os.Remove(filepath.Join(dir, "config.yaml"))
}

// EOF: "config_keys_test.go"
