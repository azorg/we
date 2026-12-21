// File: "pi_config_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestConfigTreePiSettingsSetGetAndValidation(t *testing.T) {
	s := setupTestSession(t)
	steps := []struct {
		path  string
		value string
	}{
		{"config:defaultProvider", "local"},
		{"config:defaultThinkingLevel", "high"},
		{"config:thinkingBudgets", "medium=12000"},
		{"config:modelThinkingLevels", "local/m1=low"},
		{"config:enabledModels", "local/*"},
		{"config:tools.defaultTools", "read,bash"},
		{"config:sessions.compaction.reserveTokens", "2048"},
		{"config:branchSummary.skipPrompt", "true"},
		{"config:extensions.enabled", "ext1"},
		{"config:paths.extensionDir", "/tmp/ext"},
		{"config:retry.enabled", "false"},
		{"config:timeout.requestMs", "1500"},
		{"config:timeout.headerMaxMs", "250000"},
		{"config:offline", "true"},
		{"config:steeringMode", "all"},
		{"config:fullscreenExitOutput", "resume-hint"},
		{"config:editorPaddingX", "2"},
		{"config:httpIdleTimeoutMs", "disabled"},
		{"config:terminal.showImages", "false"},
		{"config:images.blockImages", "true"},
		{"config:markdown.mermaid", "final"},
		{"config:packages", "npm:pkg1"},
		{"config:skills", "/tmp/skill"},
	}
	for _, st := range steps {
		out := s.handleCommand("/config " + strings.TrimPrefix(st.path, "config:") + " " + st.value)
		if !strings.Contains(out, "applied: "+st.path+"=") {
			t.Errorf("set %s=%s -> %q", st.path, st.value, out)
		}
	}
	if len(s.cfg.Tools.DefaultTools) != 2 || s.cfg.DefaultProvider != "local" ||
		s.cfg.Compaction.ReserveTokens != 2048 || !s.cfg.BranchSummary.SkipPrompt ||
		s.cfg.Paths.ExtensionDir != "/tmp/ext" || s.cfg.Retry.Enabled ||
		s.cfg.Timeout.RequestMs != 1500 || s.cfg.Timeout.HeaderMaxMs != 250000 || !s.cfg.Offline || s.cfg.SteeringMode != "all" ||
		s.cfg.FullscreenExitOutput != "resume-hint" || s.cfg.EditorPaddingX != 2 ||
		s.cfg.HTTPIdleTimeoutMs != "disabled" || s.cfg.Terminal.ShowImages || s.cfg.ShowImages ||
		!s.cfg.Images.BlockImages || s.cfg.Markdown.Mermaid != "final" ||
		len(s.cfg.Packages) != 1 || len(s.cfg.Skills) != 1 {
		t.Errorf("live config not applied: %+v", s.cfg)
	}
	for _, tc := range []struct{ path, want string }{
		{"config:tools.defaultTools", "read,bash"},
		{"config:paths.extensionDir", "/tmp/ext"},
		{"config:markdown.mermaid", "final"},
		{"config:terminal.showImages", "false"},
	} {
		out := s.handleCommand("/config " + strings.TrimPrefix(tc.path, "config:"))
		if !strings.Contains(out, tc.want) {
			t.Errorf("get %s -> %q want %q", tc.path, out, tc.want)
		}
	}
	before, _ := config.Load("")
	if out := s.handleCommand("/config tools.defaultTools read,+bash"); !strings.Contains(out, "error:") {
		t.Errorf("invalid defaultTools accepted: %q", out)
	}
	if out := s.handleCommand("/config telemetry true"); !strings.Contains(out, "error:") {
		t.Errorf("telemetry true accepted: %q", out)
	}
	if out := s.handleCommand("/config editorPaddingX 4"); !strings.Contains(out, "error:") {
		t.Errorf("invalid editorPaddingX accepted: %q", out)
	}
	after, _ := config.Load("")
	if before.Tools.DefaultTools[1] != after.Tools.DefaultTools[1] || after.Telemetry || after.EditorPaddingX != 2 {
		t.Errorf("invalid TUI settings modified config: before=%+v after=%+v", before, after)
	}
	for _, path := range []string{"config:tools.defaultTools", "config:defaultProvider", "config:markdown.mermaid", "config:packages"} {
		if out := s.handleCommand("/config unset " + strings.TrimPrefix(path, "config:")); !strings.Contains(out, "unset: "+path) {
			t.Errorf("unset %s -> %q", path, out)
		}
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Tools.DefaultTools) != 0 || loaded.DefaultProvider != "" ||
		loaded.Markdown.Mermaid != config.DefaultMarkdownMermaid || len(loaded.Packages) != 0 {
		t.Errorf("unset did not reset: %+v", loaded)
	}
}

func TestFullscreenExitResumeHintAndExternalEditorOverride(t *testing.T) {
	out := formatFullscreenExitOutputMode([]string{"You:", "> hi", "", "Assistant:", "done"}, "abc", "resume-hint")
	if strings.Contains(out, "You:") || !strings.Contains(out, `resume: we tui --resume abc`) {
		t.Errorf("resume-hint output = %q", out)
	}
	parts, explicit, err := externalEditorCommandWith("code --wait")
	if err != nil || !explicit || strings.Join(parts, " ") != "code --wait" {
		t.Errorf("externalEditorCommandWith = %v explicit=%v err=%v", parts, explicit, err)
	}
	s := setupTestSession(t)
	s.cfg.FullscreenWheelScrollLines = "7"
	if got := s.scrollStep(); got != 7 {
		t.Errorf("scrollStep with fullscreenWheelScrollLines=7 = %d", got)
	}
	s.cfg.FullscreenWheelScrollLines = "auto"
	s.cfg.ScrollLines = 2
	if got := s.scrollStep(); got != 2 {
		t.Errorf("scrollStep auto = %d", got)
	}
}

// EOF: "pi_config_test.go"
