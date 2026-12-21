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

func TestModelSelectionChangesActiveOnlyNotDefault(t *testing.T) {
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
	if loaded.DefaultModel != "last" {
		t.Fatalf("selectModel changed DefaultModel to %q", loaded.DefaultModel)
	}
	// Ctrl+S / app.model.save no longer writes default-model from the TUI.
	s.bindings = LoadKeybindings("")
	s.handleKeyName(t.Context(), "ctrl+s", 0, nil)
	loaded, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultModel != "last" {
		t.Fatalf("Ctrl+S changed DefaultModel to %q", loaded.DefaultModel)
	}
}

func TestModelPickerUsesSharedSelectionSession(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: "ollama", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {Name: "M1"}, "m2": {Name: "M2"},
		}},
	}
	cfg.DefaultModel = "p1/m1"
	cfg.Normalize()
	if err := config.Save(filepath.Join(agentDir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "p1/m1", opts: Options{WorkDir: t.TempDir()}}
	out := s.openModelPicker()
	if !strings.Contains(out, "Select model") || !strings.Contains(out, "p1/m1") || !strings.Contains(out, "(current)") || !strings.Contains(out, "(1/2)") {
		t.Fatalf("model menu view = %q", out)
	}
	if s.modelMenu == nil {
		t.Fatal("model menu not active")
	}
	// Typing filters choices and resets selection.
	s.modelMenuChar('2')
	view := s.modelMenuView()
	if len(view.Items) != 1 || view.Items[0].Value != "p1/m2" {
		t.Fatalf("filtered model choices = %+v", view.Items)
	}
	if out := s.modelMenuKey("enter"); !strings.Contains(out, "model: p1/m2") {
		t.Fatalf("model selection = %q", out)
	}
	if s.modelRef != "p1/m2" || s.modelMenu != nil {
		t.Errorf("selected modelRef=%q menu=%v", s.modelRef, s.modelMenu)
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.LastModel != "p1/m2" {
		t.Errorf("LastModel = %q", loaded.LastModel)
	}
	if loaded.DefaultModel != "p1/m1" {
		t.Errorf("DefaultModel changed to %q", loaded.DefaultModel)
	}
	// Repeated TAB cycles and wraps; Esc cancels without changes.
	s.openModelPicker()
	v := s.modelMenuView()
	s.modelMenuKey("tab")
	v1 := s.modelMenuView()
	if v1.Selected < 0 || v1.Selected == v.Selected {
		t.Fatalf("TAB did not select/cycle: before=%d after=%d", v.Selected, v1.Selected)
	}
	seen := map[int]bool{v1.Selected: true}
	for i := 0; i < len(v.Items); i++ {
		s.modelMenuKey("tab")
		cur := s.modelMenuView()
		seen[cur.Selected] = true
	}
	if len(seen) != len(v.Items) {
		t.Errorf("TAB cycle visited %d of %d models: %v", len(seen), len(v.Items), seen)
	}
	if out := s.modelMenuKey("escape"); !strings.Contains(out, "cancelled") || s.modelMenu != nil || s.modelRef != "p1/m2" {
		t.Errorf("Escape cancel = %q ref=%q menu=%v", out, s.modelRef, s.modelMenu)
	}
}

func TestTUIConfigModelsWizardAcceptsLastSelector(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	input := "/config models add\nlocal\nollama\nhttp://127.0.0.1:11434\n\nllama3.1\n\nLlama 3.1\n\n\n\n\nkey\n3\nlast\n/quit\n"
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
