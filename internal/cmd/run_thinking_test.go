// File: "run_thinking_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestRunThinkingFlagPayload(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	code, out, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--thinking", "high", "hi")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("run --thinking: code=%d out=%q err=%q", code, out, errOut)
	}
	th, _ := got["thinking"].(map[string]any)
	// Default max-tokens 8192 -> high clamped to max(1024, 8192-1024)=7168.
	if th == nil || th["budget_tokens"] != float64(7168) {
		t.Errorf("thinking payload = %v", got["thinking"])
	}
	code, _, errOut = runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--thinking", "bogus", "hi")
	if code != 2 || !strings.Contains(errOut, "invalid --thinking") {
		t.Errorf("invalid thinking: code=%d err=%q", code, errOut)
	}
	// Model ref suffix also enables thinking.
	got = nil
	code, _, errOut = runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1:medium", "--no-session", "hi")
	if code != 0 {
		t.Fatalf("model suffix thinking: code=%d err=%q", code, errOut)
	}
	th, _ = got["thinking"].(map[string]any)
	if th == nil {
		t.Errorf("model ref :medium did not set thinking payload: %v", got["thinking"])
	}
	_ = llm.NormalizeThinking
}

// EOF: "run_thinking_test.go"
