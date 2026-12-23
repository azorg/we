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
	"github.com/azorg/we/pkg/redact"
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
	prefix := s.inputPromptPrefix()
	if !strings.Contains(prefix, "Trust this project? Type y to allow, or n to deny.") || !strings.Contains(prefix, ws) {
		t.Fatalf("trust question missing from input prompt: %q", prefix)
	}
	if strings.Contains(strings.Join(s.transcript, "\n"), "Trust this project?") {
		t.Fatalf("trust question must not be in transcript: %v", s.transcript)
	}
	s.submit(context.Background(), "maybe")
	if !s.trustPrompt || !strings.Contains(s.inputPromptPrefix(), "Please answer y") {
		t.Errorf("invalid trust answer not rejected inline: prompt=%q transcript=%v", s.inputPromptPrefix(), s.transcript)
	}
	if strings.Contains(strings.Join(s.transcript, "\n"), "Please answer y") {
		t.Errorf("invalid trust answer must not be logged to transcript: %v", s.transcript)
	}
	s.submit(context.Background(), "y")
	if s.trustPrompt {
		t.Errorf("trust prompt not cleared")
	}
	if s.inputPromptPrefix() != "" {
		t.Errorf("trust prompt prefix not cleared: %q", s.inputPromptPrefix())
	}
	dec, err := trust.Get(agent, ws)
	if err != nil || dec != trust.Trusted {
		t.Errorf("trust decision = %q err=%v", dec, err)
	}
	if !s.projectTrusted() {
		t.Errorf("project not trusted after y")
	}
	logged := strings.Join(s.transcript, "\n")
	if !strings.Contains(logged, "trust: trusted "+ws) {
		t.Errorf("trust decision missing from transcript: %v", s.transcript)
	}
	if strings.Contains(logged, "Trust this project?") {
		t.Errorf("trust question logged to transcript: %v", s.transcript)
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

func TestTrustPromptQuestionInlineAtEditorNotTranscript(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	if err := os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	theme, _ := LookupTheme("dark")
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{
		cfg: config.Default(), mode: core.PermissionChat, opts: Options{WorkDir: ws},
		redaction: redact.NewDefault(), themeName: "dark", theme: theme, colors: true, out: f, modelRef: "m",
	}
	s.maybeTrustPrompt()
	if !s.trustPrompt {
		t.Fatal("trust prompt not activated")
	}
	s.renderRawAt(f, nil, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	rendered := strings.ReplaceAll(ansiAnyRE.ReplaceAllString(string(data), ""), "\r\n", "")
	for _, want := range []string{
		"Project resources found in " + ws + ":",
		"Trust this project? Type y to allow, or n to deny.",
		"Trust project · type y or n",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("inline trust prompt missing %q in render: %q", want, rendered)
		}
	}
	if strings.Contains(strings.Join(s.transcript, "\n"), "Trust this project?") {
		t.Fatalf("trust question must not be in transcript: %v", s.transcript)
	}
}
