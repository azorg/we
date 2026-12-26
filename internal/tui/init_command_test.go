// File: "init_command_test.go"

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

func initTestSession(t *testing.T, trusted bool) (*session, string, string) {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	cfg := config.Default()
	th, _ := LookupTheme("dark")
	s := &session{
		opts:      Options{WorkDir: ws, Config: cfg},
		cfg:       cfg,
		themeName: "dark",
		theme:     th,
		mode:      core.PermissionChat,
		redaction: redact.NewDefault(),
	}
	if trusted {
		v := true
		s.opts.ProjectTrusted = &v
	}
	return s, ws, agentDir
}

func TestInitCommandConfirmationAndContextReload(t *testing.T) {
	s, ws, _ := initTestSession(t, true)
	out := s.handleCommand("/init")
	if s.initPrompt == nil || !strings.Contains(out, "confirm:") || !strings.Contains(out, "AGENTS.md") {
		t.Fatalf("/init = %q pending=%v", out, s.initPrompt != nil)
	}
	if _, err := os.Stat(filepath.Join(ws, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("AGENTS.md created before confirmation")
	}
	s.submit(context.Background(), "maybe")
	if s.initPrompt == nil || !strings.Contains(strings.Join(s.transcript, "\n"), "Please answer y") {
		t.Fatalf("invalid answer did not keep prompt: prompt=%v transcript=%v", s.initPrompt != nil, s.transcript)
	}
	s.submit(context.Background(), "y")
	if s.initPrompt != nil {
		t.Errorf("init prompt still active")
	}
	data, err := os.ReadFile(filepath.Join(ws, "AGENTS.md"))
	if err != nil {
		t.Fatalf("AGENTS.md missing: %v", err)
	}
	if !strings.Contains(string(data), "# Project instructions") {
		t.Errorf("AGENTS.md content = %q", data)
	}
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "created: ") || !strings.Contains(joined, "[Context]") || !strings.Contains(joined, "AGENTS.md") {
		t.Errorf("transcript missing created/[Context]:\n%s", joined)
	}
	if !strings.Contains(core.ContextFiles(ws), "# Project instructions") {
		t.Errorf("context files not reloaded")
	}
	req, err := core.PreviewRequest(core.Options{WorkDir: ws, Model: "m1"}, "hello")
	if err != nil {
		t.Fatalf("PreviewRequest: %v", err)
	}
	if !strings.Contains(req.System, "# Project instructions") {
		t.Errorf("next request system prompt missing project instructions")
	}
	again := s.handleCommand("/init")
	if !strings.Contains(again, "error: init: AGENTS.md already exists") {
		t.Errorf("repeat /init = %q", again)
	}
	if data2, _ := os.ReadFile(filepath.Join(ws, "AGENTS.md")); string(data2) != string(data) {
		t.Errorf("existing AGENTS.md changed")
	}
}

func TestInitCommandClaudeAndCancel(t *testing.T) {
	s, ws, _ := initTestSession(t, true)
	out := s.handleCommand("/init CLAUDE.md")
	if !strings.Contains(out, "CLAUDE.md") || s.initPrompt == nil {
		t.Fatalf("/init CLAUDE.md = %q", out)
	}
	s.submit(context.Background(), "n")
	if !strings.Contains(strings.Join(s.transcript, "\n"), "init: cancelled") {
		t.Errorf("cancel message missing: %v", s.transcript)
	}
	if _, err := os.Stat(filepath.Join(ws, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Errorf("CLAUDE.md created after cancel")
	}
	out = s.handleCommand("/init --claude")
	if !strings.Contains(out, "AGENTS.md, CLAUDE.md") {
		t.Fatalf("/init --claude = %q", out)
	}
	s.submit(context.Background(), "yes")
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(ws, name)); err != nil {
			t.Errorf("%s missing after --claude: %v", name, err)
		}
	}
}

func TestInitCommandUntrustedProjectAsksTrust(t *testing.T) {
	s, ws, agentDir := initTestSession(t, false)
	cfg := config.Default()
	cfg.DefaultProjectTrust = "ask"
	s.cfg = cfg
	out := s.handleCommand("/init")
	if s.initPrompt == nil || !strings.Contains(out, "confirm:") {
		t.Fatalf("/init untrusted = %q", out)
	}
	s.submit(context.Background(), "y")
	if !s.trustPrompt {
		t.Fatalf("trust prompt not requested after creating AGENTS.md")
	}
	joined := strings.Join(s.transcript, "\n")
	if strings.Contains(joined, "[Context]") {
		t.Errorf("untrusted project listed context before trust:\n%s", joined)
	}
	s.submit(context.Background(), "y")
	if s.trustPrompt || !s.projectTrusted() {
		t.Fatalf("trust not accepted: prompt=%v trusted=%v", s.trustPrompt, s.projectTrusted())
	}
	joined = strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "[Context]") || !strings.Contains(joined, "AGENTS.md") {
		t.Errorf("context not shown after trust:\n%s", joined)
	}
	if dec, err := trust.Get(agentDir, ws); err != nil || dec != trust.Trusted {
		t.Errorf("trust store = %q err=%v", dec, err)
	}
}

func TestInitCommandUsageBusyAndExisting(t *testing.T) {
	s, ws, _ := initTestSession(t, true)
	if out := s.handleCommand("/init other.md"); !strings.HasPrefix(out, "usage: /init") {
		t.Errorf("bad target = %q", out)
	}
	if out := s.handleCommand("/init --bogus"); !strings.Contains(out, "unknown option") {
		t.Errorf("bad flag = %q", out)
	}
	s.busy = true
	if out := s.handleCommand("/init"); !strings.Contains(out, "session is busy") {
		t.Errorf("busy = %q", out)
	}
	s.busy = false
	if err := os.WriteFile(filepath.Join(ws, "CLAUDE.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := s.handleCommand("/init --claude"); !strings.Contains(out, "error: init: CLAUDE.md already exists") {
		t.Errorf("existing CLAUDE.md = %q", out)
	}
	if _, err := os.Stat(filepath.Join(ws, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("AGENTS.md created despite existing CLAUDE.md")
	}
}

// EOF: "init_command_test.go"
