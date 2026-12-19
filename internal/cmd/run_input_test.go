// File: "run_input_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestRunAtFilesAndStdinPrompt(t *testing.T) {
	var prompts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) > 0 {
			prompts = append(prompts, req.Messages[0].Content.(string))
		}
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(ws, "note.txt"), []byte("FILE-BODY-MARKER"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer os.Chdir(old)

	code, out, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--model", "m1", "--no-session", "@note.txt", "please")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("@file run: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(prompts) != 1 || !strings.Contains(prompts[0], "FILE-BODY-MARKER") || !strings.Contains(prompts[0], "please") {
		t.Errorf("prompt = %q", prompts)
	}

	code, out, errOut = runMainWithIO(t, "stdin prompt marker\n", "run", "--api-key", "k", "--base-url", srv.URL, "--model", "m1", "--no-session")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("stdin run: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(prompts) != 2 || prompts[1] != "stdin prompt marker" {
		t.Errorf("stdin prompt = %q", prompts)
	}

	code, out, errOut = runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--model", "m1", "--no-session", "@missing.txt")
	if code != 0 || len(prompts) != 3 || !strings.HasSuffix(prompts[2], ".txt") || strings.Contains(prompts[2], "FILE-BODY") {
		t.Errorf("missing @file should remain literal: code=%d out=%q err=%q prompts=%q", code, out, errOut, prompts)
	}
	raw, err := expandAtFiles("@missing.txt", ws)
	if err != nil || raw != "@missing.txt" {
		t.Errorf("expandAtFiles missing = %q err=%v", raw, err)
	}
}

// EOF: "run_input_test.go"
