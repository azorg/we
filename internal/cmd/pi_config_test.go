// File: "pi_config_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

func TestRunConfigDefaultToolsAndCLIOverrides(t *testing.T) {
	var toolSets [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		names := make([]string, 0, len(req.Tools))
		for _, tl := range req.Tools {
			names = append(names, tl.Name)
		}
		toolSets = append(toolSets, names)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfgPath := filepath.Join(dir, "config.yaml")
	writeConfig := func(contents string) {
		if err := os.WriteFile(cfgPath, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(extra ...string) {
		args := append([]string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session"}, extra...)
		args = append(args, "hi")
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 0 || strings.TrimSpace(out) != "ok" {
			t.Fatalf("run %v: code=%d out=%q err=%q", extra, code, out, errOut)
		}
	}
	has := func(set []string, name string) bool {
		for _, n := range set {
			if n == name {
				return true
			}
		}
		return false
	}

	writeConfig("tools:\n  defaultTools: [read, bash]\n")
	run()
	run("--tools", "+edit")
	run("--tools", "write")
	if len(toolSets) != 3 {
		t.Fatalf("requests = %d", len(toolSets))
	}
	if !has(toolSets[0], "read") || !has(toolSets[0], "bash") || has(toolSets[0], "write") || has(toolSets[0], "grep") {
		t.Errorf("config defaultTools plain = %v", toolSets[0])
	}
	if !has(toolSets[1], "read") || !has(toolSets[1], "bash") || !has(toolSets[1], "edit") {
		t.Errorf("config defaultTools + CLI modifier = %v", toolSets[1])
	}
	if !has(toolSets[2], "write") || has(toolSets[2], "read") || has(toolSets[2], "bash") {
		t.Errorf("CLI plain override = %v", toolSets[2])
	}

	writeConfig("tools:\n  defaultTools: [\"+web_search\", \"-bash\"]\n  deny: [grep]\n")
	run()
	last := toolSets[len(toolSets)-1]
	if !has(last, "read") || !has(last, "web_search") || has(last, "web_fetch") || has(last, "bash") || has(last, "grep") {
		t.Errorf("config defaultTools modifiers/deny = %v", last)
	}

	writeConfig("tools:\n  defaultTools: [read, \"+bash\"]\n")
	args := []string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hi"}
	if code, _, _ := runMainWithIO(t, "", args...); code == 0 {
		t.Errorf("invalid config defaultTools unexpectedly succeeded")
	}
}

func TestConfigCLINewPiKeysRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cases := []struct{ key, value, want string }{
		{"config:default-provider", "local", "local"},
		{"config:default-thinking-level", "high", "high"},
		// config:models (model patterns) is shadowed by the models command (ADR-0034).
		{"config:thinking-budgets", "medium=12000", "medium=12000"},
		{"config:model-thinking-levels", "local/m1=low", "local/m1=low"},
		{"config:enabled-models", "local/*", "local/*"},
		{"config:tools.default-tools", "read,bash", "read,bash"},
		{"config:tools.allow", "edit", "edit"},
		{"config:tools.deny", "grep", "grep"},
		{"config:session-dir", "/tmp/pi-sessions", "/tmp/pi-sessions"},
		{"config:compaction.enabled", "false", "false"},
		{"config:compaction.reserve-tokens", "4096", "4096"},
		{"config:compaction.keep-recent-tokens", "128", "128"},
		{"config:branch-summary.enabled", "true", "true"},
		{"config:branch-summary.reserve-tokens", "8192", "8192"},
		{"config:branch-summary.skip-prompt", "true", "true"},
		{"config:branch-summary.keep-recent-tokens", "64", "64"},
		{"config:extensions.paths", "./ext1", "./ext1"},
		{"config:extensions.enabled", "ext1", "ext1"},
		{"config:paths.extension-dir", "/tmp/extdir", "/tmp/extdir"},
		{"config:paths.agent-dir", "/tmp/agentdir", "/tmp/agentdir"},
		{"config:retry.enabled", "false", "false"},
		{"config:retry.max-retries", "4", "4"},
		{"config:retry.base-delay-ms", "100", "100"},
		{"config:retry.provider.timeout-ms", "5000", "5000"},
		{"config:timeout.request-ms", "1500", "1500"},
		{"config:timeout.header-max-ms", "250000", "250000"},
		{"config:offline", "true", "true"},
		{"config:telemetry", "false", "false"},
		{"config:steering-mode", "all", "all"},
		{"config:follow-up-mode", "all", "all"},
		{"config:external-editor", "nano", "nano"},
		{"config:tree-filter-mode", "all", "all"},
		{"config:fullscreen-exit-output", "resume-hint", "resume-hint"},
		{"config:fullscreen-copy-on-select", "false", "false"},
		{"config:fullscreen-wheel-scroll-lines", "7", "7"},
		{"config:editor-padding-x", "2", "2"},
		{"config:output-pad", "0", "0"},
		{"config:autocomplete-max-visible", "9", "9"},
		{"config:show-hardware-cursor", "true", "true"},
		{"config:clear-on-shrink", "true", "true"},
		{"config:show-terminal-progress", "true", "true"},
		{"config:shell-path", "/bin/zsh", "/bin/zsh"},
		{"config:shell-command-prefix", "echo", "echo"},
		{"config:http-idle-timeout-ms", "disabled", "disabled"},
		{"config:show-images", "false", "false"},
		{"config:images.auto-resize", "false", "false"},
		{"config:images.block-images", "true", "true"},
		{"config:markdown.code-block-indent", "TAB", "TAB"},
		{"config:markdown.mermaid", "final", "final"},
		{"config:terminal.show-images", "true", "true"},
		{"config:terminal.image-width-cells", "80", "80"},
		{"config:terminal.hyperlinks", "auto", "auto"},
		{"config:terminal.images", "kitty", "kitty"},
		{"config:terminal.true-color", "auto", "auto"},
		{"config:packages", "npm:pkg1", "npm:pkg1"},
		{"config:skills", "/tmp/skill", "/tmp/skill"},
		{"config:prompts", "/tmp/prompt", "/tmp/prompt"},
		{"config:themes", "/tmp/theme", "/tmp/theme"},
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
	loaded, err := config.LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if loaded.DefaultProvider != "local" || loaded.DefaultThinkingLevel != "high" ||
		len(loaded.Tools.DefaultTools) != 2 || len(loaded.Tools.Allow) != 1 || len(loaded.Tools.Deny) != 1 ||
		loaded.SessionDir != "/tmp/pi-sessions" || loaded.Compaction.Enabled ||
		loaded.Compaction.ReserveTokens != 4096 || loaded.Compaction.KeepRecentTokens != 128 ||
		!loaded.Compaction.BranchSummary || loaded.BranchSummary.ReserveTokens != 8192 ||
		!loaded.BranchSummary.SkipPrompt || loaded.BranchSummary.KeepRecentTokens != 64 ||
		loaded.Paths.ExtensionDir != "/tmp/extdir" || loaded.Paths.AgentDir != "/tmp/agentdir" ||
		loaded.Retry.Enabled || loaded.Retry.MaxRetries != 4 || loaded.Retry.Provider == nil ||
		loaded.Retry.Provider.TimeoutMs != 5000 || loaded.Timeout.RequestMs != 1500 ||
		!loaded.Offline || loaded.SteeringMode != "all" || loaded.FollowUpMode != "all" ||
		loaded.FullscreenExitOutput != "resume-hint" || loaded.FullscreenWheelScrollLines != "7" ||
		loaded.EditorPaddingX != 2 || loaded.AutocompleteMaxVisible != 9 ||
		!loaded.ShowHardwareCursor || !loaded.ClearOnShrink || !loaded.ShowTerminalProgress ||
		loaded.Markdown.Mermaid != "final" || !loaded.Images.BlockImages || loaded.Images.AutoResize ||
		loaded.Terminal.ImageWidthCells != 80 || loaded.Terminal.Images != "kitty" ||
		len(loaded.Packages) != 1 || loaded.Packages[0].Source != "npm:pkg1" {
		t.Errorf("persisted pi config = %+v", loaded)
	}
	bad := []struct{ key, value string }{
		{"config:tools.default-tools", "read,+bash"},
		{"config:telemetry", "true"},
		{"config:editor-padding-x", "4"},
		{"config:output-pad", "2"},
		{"config:autocomplete-max-visible", "2"},
		{"config:fullscreen-wheel-scroll-lines", "101"},
		{"config:http-idle-timeout-ms", "-1"},
		{"config:steering-mode", "bogus"},
		{"config:markdown.mermaid", "bogus"},
		{"config:thinking-budgets", "bogus=10"},
		{"config:model-thinking-levels", "bad=high"},
		{"config:retry.max-retries", "-1"},
		{"config:compaction.reserve-tokens", "-1"},
	}
	for _, tc := range bad {
		if code, _, _ := runMainWithIO(t, "", fileCmdArgs(tc.key, tc.value)...); code == 0 {
			t.Errorf("config set %s=%s unexpectedly succeeded", tc.key, tc.value)
		}
	}
	for _, tc := range cases {
		code, out, errOut := runMainWithIO(t, "", fileCmdUnsetArgs(tc.key)...)
		if code != 0 || !strings.Contains(out, "reset: "+tc.key) {
			t.Fatalf("config unset %s: code=%d out=%q err=%q", tc.key, code, out, errOut)
		}
	}
}

// EOF: "pi_config_test.go"
