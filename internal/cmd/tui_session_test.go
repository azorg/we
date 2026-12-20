// File: "tui_session_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	defer os.Chdir(old)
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
	defer os.Chdir(old)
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

// EOF: "tui_session_test.go"
