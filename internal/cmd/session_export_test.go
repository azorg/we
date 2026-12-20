// File: "session_export_test.go"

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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// EOF: "session_export_test.go"
