// File: "run_partial_test.go"

package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/session"
)

// TestMainRunStreamAbortKeepsPartialText is the TD-009 regression for `we run`:
// streamed assistant text is printed and saved to the session when the
// provider fails after deltas (earlier the partial answer was dropped).
func TestMainRunStreamAbortKeepsPartialText(t *testing.T) {
	agentDir := t.TempDir()
	sessionDir := filepath.Join(agentDir, "sessions")
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m1\",\"model\":\"m1\"}}\n\n" +
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Part\"}}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"ial\"}}\n\n" +
			"event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"invalid_request_error\",\"message\":\"stream interrupted\"}}\n\n"))
	}))
	defer srv.Close()

	code, out, errOut := runMain(t, "run", "--api-key", "k", "--base-url", srv.URL,
		"--provider", "anthropic-messages", "--model", "m1",
		"--session-dir", sessionDir, "--session-id", "sess-partial", "hello")
	if code == 0 {
		t.Fatalf("code=0, want failure; out=%q err=%q", out, errOut)
	}
	if !strings.Contains(errOut, "stream interrupted") {
		t.Fatalf("stderr = %q, want provider error", errOut)
	}
	if !strings.Contains(out, "Partial") {
		t.Errorf("stdout = %q, want streamed partial text", out)
	}
	store := session.NewFileStore(sessionDir)
	sess, err := store.Load(context.Background(), "sess-partial")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	if len(sess.Messages) < 2 {
		t.Fatalf("messages = %d, want user + partial assistant", len(sess.Messages))
	}
	last := sess.Messages[len(sess.Messages)-1]
	if last.Role != "assistant" || !strings.Contains(fmt.Sprintf("%v", last.Content), "Partial") {
		t.Fatalf("last message = %+v, want partial assistant text", last)
	}
}

// EOF: "run_partial_test.go"
