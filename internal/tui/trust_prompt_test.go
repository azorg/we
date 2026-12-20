// File: "trust_prompt_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/pkg/trust"
)

func TestTrustPromptOnStartup(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	if err := os.MkdirAll(filepath.Join(ws, ".we"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".we", "config.yaml"), []byte("theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	s := &session{cfg: cfg, mode: core.PermissionChat, opts: Options{WorkDir: ws}, redaction: redact.NewDefault()}
	s.maybeTrustPrompt()
	if !s.trustPrompt {
		t.Fatalf("trust prompt not activated; transcript=%v", s.transcript)
	}
	s.submit(context.Background(), "maybe")
	if !s.trustPrompt || !strings.Contains(strings.Join(s.transcript, "\n"), "Please answer y") {
		t.Errorf("invalid trust answer not rejected: %v", s.transcript)
	}
	s.submit(context.Background(), "y")
	if s.trustPrompt {
		t.Errorf("trust prompt not cleared")
	}
	dec, err := trust.Get(agent, ws)
	if err != nil || dec != trust.Trusted {
		t.Errorf("trust decision = %q err=%v", dec, err)
	}
	if !s.projectTrusted() {
		t.Errorf("project not trusted after y")
	}
}

// EOF: "trust_prompt_test.go"

func TestTrustPromptRawYNAcceptsKeyWithoutEnter(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	if err := os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: config.Default(), mode: core.PermissionChat, opts: Options{WorkDir: ws}, redaction: redact.NewDefault()}
	s.maybeTrustPrompt()
	if !s.trustPrompt {
		t.Fatalf("trust prompt not activated")
	}
	s.handleRawKey(context.Background(), 'y', 0, nil)
	if s.trustPrompt {
		t.Fatalf("raw y did not resolve trust prompt")
	}
	dec, err := trust.Get(agent, ws)
	if err != nil || dec != trust.Trusted {
		t.Fatalf("trust decision = %q err=%v", dec, err)
	}
}
