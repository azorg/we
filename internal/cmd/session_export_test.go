// File: "session_export_test.go"

package cmd

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func TestSessionExportHTML(t *testing.T) {
	dir := t.TempDir()
	store := session.NewFileStore(dir)
	sess := &session.Session{Header: session.Header{ID: "html-sess", Name: "demo <name>", Cwd: "/tmp", Model: "m1"},
		Messages: []llm.Message{
			{Role: "user", Content: "<script>alert(1)</script> email secret@example.com"},
			{Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: "Hello <b>world</b>"}}},
		}}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(t.TempDir(), "session.html")
	code, out, errOut := runMainWithIO(t, "", "session", "export", "--session-dir", dir, "html-sess", outFile)
	if code != 0 || !strings.Contains(out, "session exported:") {
		t.Fatalf("export html: code=%d out=%q err=%q", code, out, errOut)
	}
	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "<!DOCTYPE html>") || !strings.Contains(text, "Hello &lt;b&gt;world&lt;/b&gt;") {
		t.Errorf("html content missing/unescaped: %s", text)
	}
	if strings.Contains(text, "<script>") || strings.Contains(text, "alert(1)") && !strings.Contains(text, "&lt;script&gt;") {
		t.Errorf("html not escaped: %s", text)
	}
	if !strings.Contains(text, "demo &lt;name&gt;") {
		t.Errorf("title/name not escaped: %s", text)
	}
	// format flag html to stdout
	code, out, errOut = runMainWithIO(t, "", "session", "export", "--session-dir", dir, "--format", "html", "html-sess")
	if code != 0 || !strings.Contains(out, "<!DOCTYPE html>") {
		t.Errorf("stdout html: code=%d err=%q out=%q", code, errOut, out[:min(200, len(out))])
	}
	// invalid format
	code, _, errOut = runMainWithIO(t, "", "session", "export", "--session-dir", dir, "--format", "pdf", "html-sess")
	if code != 2 || !strings.Contains(errOut, "unknown --format") {
		t.Errorf("invalid format: code=%d err=%q", code, errOut)
	}
	// JSONL still default
	jsonlFile := filepath.Join(t.TempDir(), "session.jsonl")
	code, _, errOut = runMainWithIO(t, "", "session", "export", "--session-dir", dir, "html-sess", jsonlFile)
	if code != 0 {
		t.Fatalf("export jsonl: code=%d err=%q", code, errOut)
	}
	data, _ := os.ReadFile(jsonlFile)
	if !strings.Contains(string(data), `"id":"html-sess"`) {
		t.Errorf("jsonl export = %q", string(data))
	}
}

// TestSessionExportHTMLIncludesOutcome is the TD-009 regression: the run
// outcome recorded in the session is visible in the HTML export.
func TestSessionExportHTMLIncludesOutcome(t *testing.T) {
	type outcome struct {
		Reason    string `json:"reason"`
		Error     string `json:"error,omitempty"`
		Steps     int    `json:"steps"`
		ToolCalls int    `json:"tool_calls,omitempty"`
		Retries   int    `json:"retries,omitempty"`
	}
	sess := &session.Session{
		Header:   session.Header{ID: "html-outcome", Cwd: "/tmp", Model: "m1"},
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
	}
	if err := sess.SetRunOutcome(outcome{Reason: "failed", Error: "<boom>", Steps: 2, ToolCalls: 1}); err != nil {
		t.Fatalf("SetRunOutcome: %v", err)
	}
	var b strings.Builder
	if err := session.ExportHTML(sess, &b); err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	text := b.String()
	want := "outcome: failed (steps=2, tool_calls=1, retries=0): &lt;boom&gt;"
	if !strings.Contains(text, want) {
		t.Errorf("html export missing escaped outcome %q:\n%s", want, text)
	}
}

// TestSessionExportRejectsSymlinkTarget is the TD-023 regression for D-001:
// the export file is opened with O_NOFOLLOW, so a symlinked target is refused
// and the symlink target stays untouched.
func TestSessionExportRejectsSymlinkTarget(t *testing.T) {
	switch runtime.GOOS {
	case "windows", "plan9", "js", "wasip1":
		t.Skip("platform has no O_NOFOLLOW")
	}
	dir := t.TempDir()
	store := session.NewFileStore(dir)
	sess := &session.Session{Header: session.Header{ID: "sym-sess", Name: "sym", Cwd: "/tmp", Model: "m1"},
		Messages: []llm.Message{{Role: "user", Content: "hello"}}}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "out.jsonl")
	if err := os.Symlink(victim, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	code, _, errOut := runMainWithIO(t, "", "session", "export", "--session-dir", dir, "sym-sess", link)
	if code == 0 {
		t.Fatalf("export followed a symlinked target: %q", errOut)
	}
	if raw, err := os.ReadFile(victim); err != nil || string(raw) != "keep" {
		t.Fatalf("symlink target modified: %q err=%v", raw, err)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// EOF: "session_export_test.go"
