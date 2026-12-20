// File: "default_model_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

func TestTUIViewModelSelectionRecordsLastAndSettingsSelectors(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: "ollama", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {}, "m2": {},
		}},
	}
	if err := cfg.SetDefaultModel("p1/m1"); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(filepath.Join(agentDir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	if err := cfg.SetDefaultModel("last"); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(filepath.Join(agentDir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	s := &session{opts: Options{WorkDir: t.TempDir(), Config: cfg}, cfg: cfg, modelRef: "p1/m1"}
	menu := s.settingsMenuText()
	if !strings.Contains(menu, "Default model") || !strings.Contains(menu, "last|default|auto") {
		t.Fatalf("settings menu does not show default-model selector:\n%s", menu)
	}
	// Selecting a model updates last-model on disk.
	if out := s.selectModel("p1/m2"); out != "model: p1/m2" {
		t.Fatalf("selectModel = %q", out)
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.LastModel != "p1/m2" {
		t.Fatalf("LastModel = %q, want p1/m2", loaded.LastModel)
	}
	if r, err := loaded.Resolve(""); err != nil || r.Ref != "p1/m2" {
		t.Fatalf("Resolve last = %+v err=%v", r, err)
	}
	// Settings item 2 edits default-model including special selectors.
	if out := s.handleMenu("2"); !strings.Contains(out, "last|default|auto") {
		t.Fatalf("settings model prompt = %q", out)
	}
	if out := s.handleMenu("auto"); !strings.Contains(out, "applied: model=p1/m1") {
		t.Fatalf("settings auto = %q", out)
	}
	loaded, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultModel != "auto" {
		t.Fatalf("DefaultModel after settings = %q, want auto", loaded.DefaultModel)
	}
	if out := s.handleMenu("2"); !strings.Contains(out, "last|default|auto") {
		t.Fatalf("settings model prompt 2 = %q", out)
	}
	if out := s.handleMenu("last"); !strings.Contains(out, "applied: model=p1/m2") {
		t.Fatalf("settings last = %q", out)
	}
	loaded, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultModel != "last" {
		t.Fatalf("DefaultModel after settings last = %q", loaded.DefaultModel)
	}
}

func TestTUIWizardAcceptsLastSelector(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	input := "/wizard\nlocal\nollama\nhttp://127.0.0.1:11434\nllama3.1\nLlama 3.1\n\n\n\n\nkey\n3\nlast\n/quit\n"
	var out strings.Builder
	if err := New().Run(t.Context(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), ModelRef: "m", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "wizard saved: provider=local api=ollama model=llama3.1") {
		t.Fatalf("wizard output = %q", out.String())
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultModel != "last" {
		t.Fatalf("wizard default-model = %q, want last", cfg.DefaultModel)
	}
	m := cfg.Providers["local"].Models["llama3.1"]
	if m.ContextWindow != config.DefaultWizardContextWindow || m.MaxTokens != config.DefaultWizardMaxTokens {
		t.Fatalf("wizard defaults not applied: %+v", m)
	}
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "local/llama3.1" {
		t.Fatalf("wizard last fallback = %+v err=%v", r, err)
	}
	if _, err := os.Stat(filepath.Join(agentDir, "models.yaml")); err != nil {
		t.Fatalf("models.yaml not written: %v", err)
	}
}

// EOF: "default_model_test.go"
