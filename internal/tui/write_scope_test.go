// File: "write_scope_test.go"

package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

func TestTUIWizardWritesOnlyModelsFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	configPath := filepath.Join(dir, "config.yaml")
	minimal := []byte("theme: dark\n")
	if err := os.WriteFile(configPath, minimal, 0o640); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, opts: Options{WorkDir: t.TempDir()}, redaction: nil}
	if out := s.handleCommand("/config models add"); out != "" || !s.wizard {
		t.Fatalf("/config models add did not start wizard: %q wizard=%v", out, s.wizard)
	}
	answers := []string{
		"local", "ollama", "http://127.0.0.1:1", "", "m1", "", "", "131072", "32768",
		"false", "false", "", "3", "Y",
	}
	for i, ans := range answers {
		if !s.wizard {
			t.Fatalf("wizard ended before answer %d", i)
		}
		s.handleWizardInput(ans)
	}
	if s.wizard {
		t.Fatal("wizard did not finish")
	}
	got, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(minimal) {
		t.Fatalf("TUI wizard modified config.yaml:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "models.yaml")); err != nil {
		t.Fatalf("TUI wizard did not create models.yaml: %v", err)
	}
}

// EOF: "write_scope_test.go"
