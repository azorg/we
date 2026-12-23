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
	defer func() { _ = os.Chdir(old) }()

	code, out, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "@note.txt", "please")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("@file run: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(prompts) != 1 || !strings.Contains(prompts[0], "FILE-BODY-MARKER") || !strings.Contains(prompts[0], "please") {
		t.Errorf("prompt = %q", prompts)
	}

	code, out, errOut = runMainWithIO(t, "stdin prompt marker\n", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("stdin run: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(prompts) != 2 || prompts[1] != "stdin prompt marker" {
		t.Errorf("stdin prompt = %q", prompts)
	}

	code, out, errOut = runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "@missing.txt")
	if code != 0 || len(prompts) != 3 || !strings.HasSuffix(prompts[2], ".txt") || strings.Contains(prompts[2], "FILE-BODY") {
		t.Errorf("missing @file should remain literal: code=%d out=%q err=%q prompts=%q", code, out, errOut, prompts)
	}
	raw, att, err := expandAtInput("@missing.txt", ws)
	if err != nil || raw != "@missing.txt" || len(att) != 0 {
		t.Errorf("expandAtInput missing = %q att=%v err=%v", raw, att, err)
	}

	// Image @path becomes an attachment while the text token stays visible.
	if err := os.WriteFile(filepath.Join(ws, "pic.png"), []byte("PNGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotBody map[string]any
	srvImg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody = nil
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srvImg.Close()
	code, out, errOut = runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srvImg.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "@pic.png", "describe")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("@image run: code=%d out=%q err=%q", code, out, errOut)
	}
	msgs, _ := gotBody["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("image request messages = %#v", gotBody)
	}
	blocks, _ := msgs[0].(map[string]any)["content"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("image request content = %#v", blocks)
	}
	imgBlock, _ := blocks[1].(map[string]any)
	src, _ := imgBlock["source"].(map[string]any)
	if imgBlock["type"] != "image" || src["media_type"] != "image/png" || src["data"] != "UE5HREFUQQ==" {
		t.Errorf("image block = %#v", imgBlock)
	}
}

func TestRunSystemPromptFlags(t *testing.T) {
	var systems []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		systems = append(systems, req.System)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	ws := t.TempDir()
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	if err := os.WriteFile(filepath.Join(ws, "append.txt"), []byte("APPEND-FROM-FILE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "system.txt"), []byte("BASE-FROM-FILE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session",
		"--system-prompt", "system.txt", "--append-system-prompt", "APP1", "--append-system-prompt", "append.txt", "hi")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("run system flags: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(systems) != 1 {
		t.Fatalf("requests = %d", len(systems))
	}
	sys := systems[0]
	for _, want := range []string{"BASE-FROM-FILE", "APP1", "APPEND-FROM-FILE"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt missing %q: %q", want, sys)
		}
	}
	if strings.Contains(sys, "You are we") {
		t.Errorf("override system prompt still contains default: %q", sys)
	}
}

// EOF: "run_input_test.go"
