// File: "limits_test.go"

package cmd

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunHonorsConfiguredSessionTokenLimit(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_SESSION_DIR", t.TempDir())
	if code, _, errOut := runMainWithIO(t, "", "config", "set", "config:limits.session-max-tokens", "100"); code != 0 {
		t.Fatalf("config set: %s", errOut)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","content":[{"type":"text","text":"done"}],"usage":{"input_tokens":80,"output_tokens":30}}`))
	}))
	defer srv.Close()
	code, out, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hello")
	if code != 1 || !strings.Contains(errOut, "session token limit exceeded") {
		t.Fatalf("run over token limit: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "limits_test.go"
