// File: "tui_session_test.go"

package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func writeKeylessLocalModels(t *testing.T, agentDir string) {
	t.Helper()
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := "default-model: local/m\nproviders:\n  local:\n    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n"
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTUIWiresSessionStore(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	sessionDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeKeylessLocalModels(t, agentDir)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	input := "/name mychat\n/session\n/export out.jsonl\n/quit\n"
	var out, errOut strings.Builder
	code := Main([]string{"we", "tui", "--session-dir", sessionDir}, IO{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("tui line mode: code=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "name: mychat") || !strings.Contains(out.String(), "session exported:") {
		t.Errorf("output missing session info/export: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(ws, "out.jsonl")); err != nil {
		t.Errorf("exported session file missing: %v", err)
	}
	entries, err := os.ReadDir(sessionDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Errorf("session store wrote no files to %s", sessionDir)
	}
}

func TestTUIWiresSessionStoreDisabled(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeKeylessLocalModels(t, agentDir)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	input := "/session\n/export\n/quit\n"
	var out, errOut strings.Builder
	code := Main([]string{"we", "tui", "--no-session"}, IO{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("tui line mode: code=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "session: memory") || !strings.Contains(out.String(), "store not configured") {
		t.Errorf("no-session output = %q", out.String())
	}
}

func TestTUIResumeExplicitIDLoadsSession(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	sessionDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeKeylessLocalModels(t, agentDir)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	store := session.NewFileStore(sessionDir)
	if err := store.Save(context.Background(), &session.Session{
		Header: session.Header{ID: "sess-resume", Cwd: ws, Model: "local/m"},
		Messages: []llm.Message{
			{Role: "user", Content: "old question"},
			{Role: "assistant", Content: "old answer"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	code := Main([]string{"we", "tui", "--session-dir", sessionDir, "--resume", "sess-resume"},
		IO{Stdin: strings.NewReader("/session\n/quit\n"), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("tui --resume id: code=%d stderr=%q", code, errOut.String())
	}
	text := out.String()
	if !strings.Contains(text, "session: sess-resume") || !strings.Contains(text, "messages: 2") {
		t.Fatalf("resume did not load explicit session:\n%s", text)
	}
	if strings.Contains(text, "sessions (use /resume") {
		t.Errorf("resume with explicit id opened picker:\n%s", text)
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "tui", "--session-dir", sessionDir, "--resume", "sess-resume", "extra"},
		IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "unexpected argument") {
		t.Fatalf("extra positional arg: code=%d stderr=%q", code, errOut.String())
	}
}

// EOF: "tui_session_test.go"
