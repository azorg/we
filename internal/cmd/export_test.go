// File: "export_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func Test_Main_ExportSessionHTMLAndJSONL(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)
	storeDir := filepath.Join(agentDir, "sessions")
	t.Setenv("WE_SESSION_DIR", storeDir)
	store := session.NewFileStore(storeDir)
	sess := &session.Session{
		Header: session.Header{ID: "exp-sess", Cwd: ws, Model: "p1/m1", Name: "export demo"},
		Messages: []llm.Message{
			{Role: "user", Content: "hello export"},
			{Role: "assistant", Content: "exported reply"},
		},
	}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatal(err)
	}

	htmlOut := filepath.Join(ws, "by-id.html")
	code, out, errOut := runMain(t, "--export", "exp-sess", htmlOut)
	if code != 0 || !strings.Contains(out, "exported: "+htmlOut) {
		t.Fatalf("export by id: code=%d out=%q err=%q", code, out, errOut)
	}
	htmlData, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatal(err)
	}
	text := string(htmlData)
	if !strings.Contains(strings.ToLower(text), "<html") || !strings.Contains(text, "hello export") || !strings.Contains(text, "exported reply") {
		t.Errorf("HTML export missing content: %q", text)
	}

	// Export by relative session file path with derived output.
	if err := store.Export(context.Background(), "exp-sess", mustCreate(t, filepath.Join(ws, "session.jsonl"))); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMain(t, "--export", "session.jsonl")
	if code != 0 || !strings.Contains(out, "exported: session.html") {
		t.Fatalf("derived html export: code=%d out=%q err=%q", code, out, errOut)
	}
	if data, err := os.ReadFile(filepath.Join(ws, "session.html")); err != nil || !strings.Contains(string(data), "hello export") {
		t.Errorf("derived session.html missing/empty: err=%v data=%q", err, data)
	}

	jsonOut := filepath.Join(ws, "export.jsonl")
	code, out, errOut = runMain(t, "--export=session.jsonl", jsonOut)
	if code != 0 || !strings.Contains(out, "exported: "+jsonOut) {
		t.Fatalf("jsonl export: code=%d out=%q err=%q", code, out, errOut)
	}
	raw, err := os.ReadFile(jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("jsonl lines = %d, want 3: %q", len(lines), raw)
	}
	var h session.Header
	if err := json.Unmarshal([]byte(lines[0]), &h); err != nil || h.ID != "exp-sess" {
		t.Errorf("jsonl header = %+v err=%v", h, err)
	}
}

func mustCreate(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func Test_Main_ExportErrors(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	code, out, errOut := runMain(t, "--export")
	if code != 2 || out != "" || !strings.Contains(errOut, "usage: we --export") {
		t.Errorf("export no args: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "--export", "missing-session.jsonl")
	if code != 1 || out != "" || !strings.Contains(errOut, "we --export:") {
		t.Errorf("export missing: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "export_test.go"
