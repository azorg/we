// File: "cli_surface_test.go"

package tui

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func cliSurfaceTestConfig() config.Config {
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {Name: "M1"}, "m2": {Name: "M2"},
		}},
		"p2": {API: "ollama", BaseURL: "http://127.0.0.1:2", Models: map[string]config.Model{
			"a": {Name: "A"}, "b": {Name: "B"},
		}},
	}
	cfg.DefaultModel = "p1/m1"
	cfg.Normalize()
	return cfg
}

func TestModelPatternsFilterPickerAndCycle(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := cliSurfaceTestConfig()
	input := "/model\n2\n/scoped-models\n/quit\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:         Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:         ws,
		Config:          cfg,
		ModelRef:        "p1/m1",
		Mode:            core.PermissionChat,
		ModelsPatterns:  []string{"p1/*", "p2/a"},
		SkipSetupWizard: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"select model", "1) p1/m1", "2) p1/m2", "3) p2/a", "model: p1/m2"} {
		if !strings.Contains(text, want) {
			t.Errorf("filtered model picker missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "p2/b") {
		t.Errorf("--models allowed non-matching p2/b:\n%s", text)
	}

	s := &session{cfg: cfg, modelRef: "p1/m1", modelPatterns: []string{"p1/*"}}
	if got := s.cycleModel(1); got != "model: p1/m2" {
		t.Errorf("cycleModel(1) = %q, want model: p1/m2", got)
	}
	if got := s.cycleModel(1); got != "model: p1/m1" {
		t.Errorf("cycleModel wrap = %q, want model: p1/m1", got)
	}
	kb := LoadKeybindings(filepath.Join(t.TempDir(), "keybindings.yaml"))
	if action := kb.Action("ctrl+p"); action != "app.model.cycle" {
		t.Errorf("ctrl+p action = %q, want app.model.cycle", action)
	}
}

func TestSessionPickerResumeAndInitialSessionName(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionpkg.NewFileStore(filepath.Join(agentDir, "sessions"))
	ctx := context.Background()
	first := &sessionpkg.Session{
		Header:   sessionpkg.Header{ID: "sess-alpha", Cwd: ws, Model: "p1/m1", Name: "alpha"},
		Messages: []llm.Message{{Role: "user", Content: "alpha message"}},
	}
	second := &sessionpkg.Session{
		Header:   sessionpkg.Header{ID: "sess-beta", Cwd: ws, Model: "p1/m1", Name: "beta"},
		Messages: []llm.Message{{Role: "user", Content: "beta message"}, {Role: "assistant", Content: "beta reply"}},
	}
	if err := store.Save(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, second); err != nil {
		t.Fatal(err)
	}
	input := "1\n/session\n/quit\n"
	var out bytes.Buffer
	err := New().Run(ctx, Options{
		Streams:         Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:         ws,
		Config:          cliSurfaceTestConfig(),
		ModelRef:        "p1/m1",
		Mode:            core.PermissionChat,
		SessionStore:    store,
		Resume:          true,
		SkipSetupWizard: true,
	})
	if err != nil {
		t.Fatalf("Run resume picker: %v", err)
	}
	text := out.String()
	for _, want := range []string{"sessions (use /resume <id>):", "sess-alpha", "sess-beta", "resumed session:"} {
		if !strings.Contains(text, want) {
			t.Errorf("resume picker output missing %q:\n%s", want, text)
		}
	}

	initial := &sessionpkg.Session{
		Header:   sessionpkg.Header{ID: "preloaded", Cwd: ws, Model: "p1/m1"},
		Messages: []llm.Message{{Role: "user", Content: "hello"}},
	}
	input = "/name\n/session\n/quit\n"
	out.Reset()
	err = New().Run(ctx, Options{
		Streams:         Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:         ws,
		Config:          cliSurfaceTestConfig(),
		ModelRef:        "p1/m1",
		Mode:            core.PermissionChat,
		SessionStore:    store,
		InitialSession:  initial,
		SessionName:     "My Session",
		SkipSetupWizard: true,
	})
	if err != nil {
		t.Fatalf("Run initial session: %v", err)
	}
	text = out.String()
	for _, want := range []string{"name: My Session", "session: preloaded", "messages: 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("initial session output missing %q:\n%s", want, text)
		}
	}
}

// EOF: "cli_surface_test.go"
