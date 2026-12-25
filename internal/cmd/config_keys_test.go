// File: "config_keys_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

// fileCmdArgs turns a canonical "branch:path" test key into the top-level
// per-file command argv (ADR-0034): we <branch> <path> [<value>].
func fileCmdArgs(key string, rest ...string) []string {
	branch, path, _ := strings.Cut(key, ":")
	return append([]string{branch, path}, rest...)
}

// fileCmdUnsetArgs builds we <branch> unset <path>.
func fileCmdUnsetArgs(key string) []string {
	branch, path, _ := strings.Cut(key, ":")
	return []string{branch, "unset", path}
}

func TestConfigCLIFullKeysRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_SESSION_DIR", "")

	cases := []struct {
		key, value, want string
	}{
		{"config:tui-mode", "regular", "regular"},
		{"config:quiet-startup", "header", "header"},
		{"config:hide-thinking-block", "true", "true"},
		{"config:fullscreen-scrollbar-idle-seconds", "7", "7"},
		{"config:tps-window-seconds", "7", "7"},
		{"config:mouse", "false", "false"},
		{"config:log-level", "warn", "warn"},
		{"config:max-tokens", "4096", "4096"},
		{"config:max-steps", "12", "12"},
		{"config:auto-continue-at-usage-limit", "true", "true"},
		{"config:session-dir", "/tmp/we-sessions", "/tmp/we-sessions"},
		{"config:redaction.policy", "send", "send"},
		{"config:redaction.entities", "EMAIL,URL", "EMAIL,URL"},
		{"config:redaction.allowlist", "alice@example.com,example.org", "alice@example.com,example.org"},
		{"config:redaction.tags", "SECRETWORD:CUSTOM,other:tag", "SECRETWORD:CUSTOM,other:TAG"},
		{"config:redaction.style", "surrogate", "surrogate"},
		{"config:redaction.markers.enabled", "false", "false"},
		{"config:redaction.markers.prefix", "#tag[", "#tag["},
		{"config:redaction.markers.as-is-prefix", "#keep[", "#keep["},
		{"config:redaction.markers.close", "]", "]"},
		{"config:redaction.markers.escape", "~", "~"},
		{"config:compaction.enabled", "false", "false"},
		{"config:compaction.reserve-tokens", "4096", "4096"},
		{"config:compaction.keep-recent-tokens", "1000", "1000"},
		{"config:compaction.branch-summary", "true", "true"},
		{"config:ui.lang", "ru", "ru"},
		{"config:subagent-max-depth", "3", "3"},
		{"config:strict-config", "true", "true"},
		{"config:default-project-trust", "trusted", "trusted"},
		{"config:limits.bash-timeout-ms", "45000", "45000"},
		{"config:limits.bash-max-output-bytes", "32768", "32768"},
		{"config:limits.read-max-bytes", "131072", "131072"},
		{"config:limits.search-max-lines", "100", "100"},
		{"config:limits.llm-timeout-seconds", "60", "60"},
		{"config:limits.extension-timeout-seconds", "7", "7"},
		{"config:limits.session-max-tokens", "100000", "100000"},
		{"config:limits.session-max-cost", "1.5", "1.5"},
		{"config:limits.session-max-duration-seconds", "300", "300"},
		{"config:limits.parallel-subagents", "3", "3"},
		{"config:limits.bash-memory-mb", "256", "256"},
		{"config:limits.bash-process-max", "64", "64"},
		{"config:timeout.requestMs", "1500", "1500"},
		{"config:timeout.headerMaxMs", "250000", "250000"},
		{"config:limits.bash-file-size-mb", "10", "10"},
	}

	for _, tc := range cases {
		code, out, errOut := runMainWithIO(t, "", fileCmdArgs(tc.key, tc.value)...)
		if code != 0 || !strings.Contains(out, tc.key+":") {
			t.Fatalf("config set %s: code=%d out=%q err=%q", tc.key, code, out, errOut)
		}
		code, out, errOut = runMainWithIO(t, "", fileCmdArgs(tc.key)...)
		if code != 0 || strings.TrimSpace(out) != tc.want {
			t.Fatalf("config get %s: code=%d out=%q want=%q err=%q", tc.key, code, out, tc.want, errOut)
		}
	}
	// last-model is runtime state managed by /model, not a user-settable leaf.
	code, _, errOut := runMainWithIO(t, "", "models", "last-model", "local/llama3.1")
	if code == 0 || !strings.Contains(errOut, "managed by /model") {
		t.Errorf("set models:last-model: code=%d err=%q", code, errOut)
	}
	cfg, err := config.LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.TuiMode != "regular" || cfg.QuietStartup != "header" || !cfg.HideThinkingBlock || cfg.TpsWindowSeconds != 7 || cfg.Mouse || cfg.LogLevel != "warn" ||
		cfg.MaxTokens != 4096 || cfg.MaxSteps != 12 || !cfg.AutoContinueAtUsageLimit || cfg.SessionDir != "/tmp/we-sessions" ||
		cfg.LastModel != "" || cfg.Redaction.EffectivePolicy() != config.RedactionPolicySend || cfg.Redaction.Tags["SECRETWORD"] != "CUSTOM" ||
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
	for _, key := range []string{"config:tui-mode", "config:quiet-startup", "config:mouse", "config:log-level", "config:max-tokens", "config:max-steps", "config:auto-continue-at-usage-limit",
		"config:session-dir", "config:redaction.policy", "config:redaction.entities", "config:redaction.allowlist", "config:redaction.tags", "config:redaction.style",
		"config:redaction.markers.enabled", "config:redaction.markers.prefix", "config:redaction.markers.as-is-prefix", "config:redaction.markers.close", "config:redaction.markers.escape",
		"config:compaction.enabled", "config:compaction.reserve-tokens", "config:compaction.keep-recent-tokens", "config:compaction.branch-summary",
		"config:ui.lang", "config:subagent-max-depth", "config:strict-config", "config:default-project-trust", "config:hide-thinking-block", "config:tps-window-seconds",
		"config:limits.bash-timeout-ms", "config:limits.bash-max-output-bytes", "config:limits.read-max-bytes",
		"config:limits.search-max-lines", "config:limits.llm-timeout-seconds", "config:limits.extension-timeout-seconds",
		"config:limits.session-max-tokens", "config:limits.session-max-cost", "config:limits.session-max-duration-seconds", "config:limits.parallel-subagents",
		"config:timeout.requestMs", "config:timeout.headerMaxMs",
		"config:limits.bash-memory-mb", "config:limits.bash-process-max", "config:limits.bash-file-size-mb"} {
		code, out, errOut := runMainWithIO(t, "", fileCmdUnsetArgs(key)...)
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
		cfg.AutoContinueAtUsageLimit || cfg.SessionDir != "" || cfg.LastModel != "" || cfg.Redaction.EffectivePolicy() != config.RedactionPolicyAsk || len(cfg.Redaction.Tags) != 0 || len(cfg.Redaction.Entities) != 0 ||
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

	// Invalid values and unknown paths are rejected fail-closed without applying.
	for _, args := range [][]string{
		{"config", "tui-mode", "bogus"},
		{"config", "quiet-startup", "bogus"},
		{"config", "mouse", "maybe"},
		{"config", "hide-thinking-block", "maybe"},
		{"config", "tps-window-seconds", "0"},
		{"config", "tps-window-seconds", "61"},
		{"config", "tps-window-seconds", "x"},
		{"config", "max-tokens", "0"},
		{"config", "max-steps", "-1"},
		{"config", "auto-continue-at-usage-limit", "maybe"},
		{"config", "compaction.reserve-tokens", "-1"},
		{"config", "compaction.keep-recent-tokens", "-1"},
		{"config", "compaction.enabled", "maybe"},
		{"config", "ui.lang", "de"},
		{"config", "subagent-max-depth", "0"},
		{"config", "strict-config", "maybe"},
		{"config", "default-project-trust", "bogus"},
		{"config", "limits.bash-timeout-ms", "0"},
		{"config", "limits.session-max-tokens", "-1"},
		{"config", "limits.session-max-cost", "-0.1"},
		{"config", "redaction.policy", "maybe"},
		{"config", "redaction.enabled", "false"},
		{"config", "redaction.style", "bogus"},
		{"config", "redaction.markers.enabled", "maybe"},
		{"config", "redaction.markers.prefix", ""},
		{"config", "redaction.markers.as-is-prefix", ""},
		{"config", "redaction.markers.escape", ""},
		{"config", "limits.parallel-subagents", "0"},
		{"config", "limits.bash-memory-mb", "-1"},
		{"config", "limits.bash-process-max", "-1"},
		{"config", "limits.bash-file-size-mb", "-1"},
	} {
		code, _, errOut := runMainWithIO(t, "", args...)
		if code == 0 {
			t.Errorf("%v unexpectedly succeeded (err=%q)", args, errOut)
		}
	}
	_ = os.Remove(filepath.Join(dir, "config.yaml"))
}

// EOF: "config_keys_test.go"
