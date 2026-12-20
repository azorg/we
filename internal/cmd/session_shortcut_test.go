// File: "session_shortcut_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/session"
)

func Test_Main_LsAndResumeShortcut(t *testing.T) {
	agentDir := t.TempDir()
	sessionDir := filepath.Join(agentDir, "sessions")
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_SESSION_DIR", sessionDir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Chdir(ws)

	var requests []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []any `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		requests = append(requests, len(req.Messages))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()

	common := []string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--session-dir", sessionDir}
	code, out, errOut := runMainWithIO(t, "", append(append([]string{}, common...), "--session-id", "uuid-one", "hello")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("create session: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runMainWithIO(t, "", "ls")
	if code != 0 || !strings.Contains(out, "uuid-one") || !strings.Contains(out, "cwd="+ws) || !strings.Contains(out, "model=") || !strings.Contains(out, "m1") {
		t.Fatalf("we ls: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "ls", "--json", "--session-dir", sessionDir)
	if code != 0 {
		t.Fatalf("we ls --json: code=%d err=%q", code, errOut)
	}
	var listed []map[string]any
	if err := json.Unmarshal([]byte(out), &listed); err != nil || len(listed) == 0 || listed[0]["id"] != "uuid-one" {
		t.Fatalf("ls json = %q err=%v", out, err)
	}

	// Global --resume <id> with a default prompt runs on the saved session.
	code, out, errOut = runMainWithIO(t, "", "--resume", "uuid-one", "-p", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "follow up")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("--resume prompt: code=%d out=%q err=%q", code, out, errOut)
	}
	store := session.NewFileStore(sessionDir)
	sess, err := store.Load(context.Background(), "uuid-one")
	if err != nil {
		t.Fatalf("load resumed session: %v", err)
	}
	if len(sess.Messages) < 4 || len(requests) < 2 || requests[len(requests)-1] < 3 {
		t.Fatalf("resumed session messages=%d requests=%v", len(sess.Messages), requests)
	}

	// Global --resume with the run command.
	code, out, errOut = runMainWithIO(t, "", "--resume", "uuid-one", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "third")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("--resume run: code=%d out=%q err=%q", code, out, errOut)
	}

	for _, args := range [][]string{
		{"--resume"},
		{"--resume="},
		{"--resume", "uuid-one", "ls"},
		{"--resume", "uuid-one", "help"},
	} {
		code, out, errOut = runMainWithIO(t, "", args...)
		if code != 2 || out != "" || errOut == "" {
			t.Errorf("%v: code=%d out=%q err=%q, want usage error", args, code, out, errOut)
		}
	}
	code, out, errOut = runMainWithIO(t, "", "help", "ls")
	if code != 0 || !strings.Contains(out, "we ls") || !strings.Contains(out, "--resume") {
		t.Errorf("help ls: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "session_shortcut_test.go"
