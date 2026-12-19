// File: "cli_flags_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func Test_Main_RunSessionSelectionFlags(t *testing.T) {
	agentDir := t.TempDir()
	sessionDir := filepath.Join(agentDir, "sessions")
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("OPENCODE_API_KEY", "test-key")
	t.Chdir(ws)

	var requests []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		requests = append(requests, len(req.Messages))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()

	common := []string{"run", "--base-url", srv.URL, "--model", "m1", "--session-dir", sessionDir}
	code, out, errOut := runMain(t, append(append([]string{}, common...), "--session-id", "sess-one", "--name", "first name", "hello")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("first run: code=%d out=%q err=%q", code, out, errOut)
	}
	store := session.NewFileStore(sessionDir)
	sess, err := store.Load(context.Background(), "sess-one")
	if err != nil {
		t.Fatalf("load sess-one: %v", err)
	}
	if sess.Header.Name != "first name" || len(sess.Messages) < 2 {
		t.Fatalf("sess-one header=%+v messages=%d", sess.Header, len(sess.Messages))
	}

	out, errOut = "", ""
	code, out, errOut = runMain(t, append(append([]string{}, common...), "--session", "sess-one", "--name", "renamed", "again")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("session run: code=%d out=%q err=%q", code, out, errOut)
	}
	sess, err = store.Load(context.Background(), "sess-one")
	if err != nil {
		t.Fatalf("reload sess-one: %v", err)
	}
	if sess.Header.Name != "renamed" || len(sess.Messages) < 4 {
		t.Fatalf("resumed sess-one name=%q messages=%d", sess.Header.Name, len(sess.Messages))
	}
	if len(requests) < 2 || requests[1] < 3 {
		t.Fatalf("second request history sizes = %v, want resumed messages", requests)
	}

	code, out, errOut = runMain(t, append(append([]string{}, common...), "--fork", "sess-one", "--name", "forked", "third")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("fork run: code=%d out=%q err=%q", code, out, errOut)
	}
	infos, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	var forkID string
	for _, in := range infos {
		if in.Name == "forked" {
			forkID = in.ID
		}
	}
	if forkID == "" || forkID == "sess-one" {
		t.Fatalf("forked session not found in %+v", infos)
	}
	fork, err := store.Load(context.Background(), forkID)
	if err != nil {
		t.Fatalf("load fork: %v", err)
	}
	if fork.Header.Cwd != ws || len(fork.Messages) < 6 {
		t.Fatalf("fork header=%+v messages=%d", fork.Header, len(fork.Messages))
	}

	code, out, errOut = runMain(t, append(append([]string{}, common...), "--resume", "fourth")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("resume run: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_SessionFlagConflicts(t *testing.T) {
	t.Setenv("OPENCODE_API_KEY", "test-key")
	cases := [][]string{
		{"run", "--fork", "s1", "--session", "s2", "hi"},
		{"run", "--fork", "s1", "--continue", "hi"},
		{"run", "--fork", "s1", "--resume", "hi"},
		{"run", "--fork", "s1", "--no-session", "hi"},
		{"run", "--session-id", "s1", "--session", "s2", "hi"},
		{"run", "--session-id", "s1", "--continue", "hi"},
		{"run", "--session-id", "s1", "--resume", "hi"},
		{"run", "--session", "s1", "--continue", "hi"},
		{"run", "--continue", "--resume", "hi"},
		{"tui", "--fork", "s1", "--session", "s2"},
		{"tui", "--continue", "--resume"},
	}
	for _, args := range cases {
		code, out, errOut := runMain(t, args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "cannot be combined") {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

func Test_Main_ModelsPatternsListAndTuiModeGlobal(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "config", "provider", "add", "p1", "--api", "ollama"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("add p1: %d %q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "config", "model", "add", "p1", "m1", "--tools"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("add p1/m1: %d %q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "config", "model", "add", "p1", "m2", "--tools"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("add p1/m2: %d %q", code, errOut.String())
	}

	code, outText, errText := runMain(t, "run", "--list-models", "--models", "p1/m1")
	if code != 0 || !strings.Contains(outText, "p1/m1") || strings.Contains(outText, "p1/m2") {
		t.Fatalf("--models list: code=%d out=%q err=%q", code, outText, errText)
	}

	code, _, errText = runMain(t, "--tui-mode", "bogus", "help")
	if code != 2 || !strings.Contains(errText, "invalid --tui-mode") {
		t.Fatalf("bad global --tui-mode: code=%d err=%q", code, errText)
	}
	code, _, errText = runMain(t, "--tui-mode")
	if code != 2 || !strings.Contains(errText, "requires fullscreen or regular") {
		t.Fatalf("missing global --tui-mode: code=%d err=%q", code, errText)
	}
	code, outText, errText = runMain(t, "--tui-mode=regular", "help")
	if code != 0 || !strings.Contains(outText, "Usage:") || errText != "" {
		t.Fatalf("global --tui-mode + help: code=%d out=%q err=%q", code, outText, errText)
	}
	code, _, errText = runMain(t, "run", "--tui-mode", "bogus", "hi")
	if code != 2 || !strings.Contains(errText, "invalid --tui-mode") {
		t.Fatalf("run --tui-mode: code=%d err=%q", code, errText)
	}
}

// EOF: "cli_flags_test.go"
