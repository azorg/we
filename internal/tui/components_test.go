// File: "components_test.go"

package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
)

func TestToolEntriesCollapseExpandAndFlush(t *testing.T) {
	s := &session{}
	output := strings.Join([]string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9", "l10", "l11"}, "\n")
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "bash", Input: `{"command":"seq 11"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "bash", Output: output})
	if len(s.toolEntries) != 1 || s.toolEntries[0].Running || s.toolEntries[0].Duration <= 0 {
		t.Fatalf("tool entry = %+v", s.toolEntries)
	}
	lines := strings.Join(s.renderToolEntry(s.toolEntries[0]), "\n")
	if !strings.Contains(lines, "[tool] bash (ok)") || !strings.Contains(lines, "3 more lines (Ctrl+O") {
		t.Errorf("collapsed tool lines = %q", lines)
	}
	s.toolExpanded = true
	lines = strings.Join(s.renderToolEntry(s.toolEntries[0]), "\n")
	if !strings.Contains(lines, "l11") || strings.Contains(lines, "more lines") {
		t.Errorf("expanded tool lines = %q", lines)
	}
	s.flushToolEntries()
	if len(s.toolEntries) != 0 || len(s.transcript) == 0 || !strings.Contains(strings.Join(s.transcript, "\n"), "l11") {
		t.Errorf("flush transcript = %v", s.transcript)
	}
}

func TestThinkingCollapseAndHide(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		streamThinking: "t1\nt2\nt3\nt4\nt5\nt6\n",
	}
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "t1") || !strings.Contains(text, "2 more lines (Ctrl+T") {
		t.Errorf("collapsed thinking render missing preview: %q", text)
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.thinkingExpanded = true
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ = os.ReadFile(f.Name())
	if !strings.Contains(string(data), "t6") {
		t.Errorf("expanded thinking missing t6: %q", string(data))
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.hideThinking = true
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ = os.ReadFile(f.Name())
	if strings.Contains(string(data), "t1") {
		t.Errorf("hidden thinking leaked: %q", string(data))
	}
}

func TestUserBashBangComponent(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	s := &session{cfg: config.Default(), opts: Options{WorkDir: ws}}
	s.submit(context.Background(), "!echo bang-ok")
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "[tool] bash (!)") || !strings.Contains(joined, "bang-ok") {
		t.Errorf("user bash transcript = %q", joined)
	}
}

func TestComponentKeybindingsAndModelSave(t *testing.T) {
	kb := LoadKeybindings("")
	for key, action := range map[string]string{"ctrl+o": "app.tool.toggle", "ctrl+t": "app.thinking.toggle", "ctrl+s": "app.model.save"} {
		if got := kb.Action(key); got != action {
			t.Errorf("binding %s = %q, want %q", key, got, action)
		}
	}
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	cfg.DefaultModel = "mock/other"
	cfg.Providers = map[string]config.Provider{"mock": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"other": {}, "m1": {}}}}
	cfg.Model = "other"
	if err := config.Save(config.DefaultPath(agentDir), cfg, true); err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "mock/m1", bindings: kb, redaction: redact.NewDefault(), opts: Options{WorkDir: t.TempDir()}}
	s.handleKeyName(context.Background(), "ctrl+s", 0, nil)
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultModel != "mock/m1" {
		t.Errorf("saved default-model = %q, transcript=%v", loaded.DefaultModel, s.transcript)
	}
}

// EOF: "components_test.go"
