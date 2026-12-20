// File: "web_test.go"

package tui

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
)

func TestWebCommandRegistryAndCompletion(t *testing.T) {
	s := registryTestSession(t)
	spec, ok := s.lookupCommand("/web")
	if !ok {
		t.Fatal("/web missing from command registry")
	}
	if !strings.Contains(spec.Usage, "on|off") || spec.Handler == nil || len(spec.Examples) == 0 {
		t.Fatalf("/web spec = %+v", spec)
	}
	if help := s.commandHelpText("/web"); !strings.Contains(help, "Command: /web") || !strings.Contains(help, "on|off") {
		t.Errorf("/web help = %q", help)
	}
	s.editBuffer = []rune("/web ")
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	s.completionDismissed = false
	items := s.computeCompletions()
	got := map[string]bool{}
	for _, it := range items {
		got[it.Value] = true
	}
	if !got["on"] || !got["off"] {
		t.Errorf("/web completions = %v", got)
	}
}

func TestWebCommandToggleAndSessionState(t *testing.T) {
	s := registryTestSession(t)
	if s.webToolsEnabled {
		t.Fatal("web tools must be disabled by default")
	}
	if out := s.handleCommand("/web status"); !strings.Contains(out, "web tools: OFF") {
		t.Errorf("initial /web status = %q", out)
	}
	if out := s.handleCommand("/web on"); !strings.Contains(out, "web tools ON") {
		t.Errorf("/web on = %q", out)
	}
	if !s.webToolsEnabled || s.sess == nil || !s.sess.WebToolsEnabled() {
		t.Fatalf("after /web on enabled=%v sess=%+v", s.webToolsEnabled, s.sess)
	}
	loaded, err := s.store.Load(context.Background(), s.sess.Header.ID)
	if err != nil {
		t.Fatalf("load saved session: %v", err)
	}
	if !loaded.WebToolsEnabled() {
		t.Fatalf("saved session lost web-tools-state: %+v", loaded.Custom)
	}
	if out := s.handleCommand("/web off"); !strings.Contains(out, "web tools OFF") {
		t.Errorf("/web off = %q", out)
	}
	if s.webToolsEnabled || s.sess.WebToolsEnabled() {
		t.Fatalf("after /web off enabled=%v custom=%+v", s.webToolsEnabled, s.sess.Custom)
	}
	if out := s.handleCommand("/web bogus"); !strings.Contains(out, "usage: /web on|off") {
		t.Errorf("/web bogus = %q", out)
	}
	// /new starts with web tools disabled again.
	_ = s.handleCommand("/web on")
	_ = s.handleCommand("/new")
	if s.webToolsEnabled || (s.sess != nil && s.sess.WebToolsEnabled()) {
		t.Fatalf("/new kept web tools enabled")
	}
}

func sessionStoreForTest(t *testing.T) *sessionpkg.FileStore {
	t.Helper()
	return sessionpkg.NewFileStore(t.TempDir())
}

func newWebTestSession(ws string) *sessionpkg.Session {
	return &sessionpkg.Session{Header: sessionpkg.Header{Cwd: ws, Model: "p/m", ID: "web-state"}}
}

func TestWebCommandRestoresInitialSessionState(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionStoreForTest(t)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{}
	initial := newWebTestSession(ws)
	if err := initial.SetWebToolsEnabled(true); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), initial); err != nil {
		t.Fatal(err)
	}
	input := "/web status\n/quit\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:         Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:         ws,
		Config:          cfg,
		ModelRef:        "p/m",
		Mode:            core.PermissionChat,
		SessionStore:    store,
		InitialSession:  initial,
		SkipSetupWizard: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "web tools: ON") {
		t.Errorf("restored session status output = %q", out.String())
	}
}

func TestWebContextPropagation(t *testing.T) {
	s := &session{webToolsEnabled: true}
	if !tools.WebToolsEnabled(s.webContext(context.Background())) {
		t.Error("webContext did not enable web tools")
	}
	s.webToolsEnabled = false
	if tools.WebToolsEnabled(s.webContext(context.Background())) {
		t.Error("webContext enabled web tools while disabled")
	}
}

// EOF: "web_test.go"
