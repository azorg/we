// File: "run_thinking_test.go"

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
	// Default max-tokens 32768 -> high clamped to min(8192, 32768-1024)=8192.
	if th == nil || th["budget_tokens"] != float64(8192) {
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

func TestRunThinkingClampedByModelCapability(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	modelsYAML := `default-model: local/no-think
providers:
  local:
    api: anthropic-messages
    base-url: ` + srv.URL + `
    models:
      no-think:
        thinking: false
      can-think:
        thinking: true
`
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(modelsYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		bodies = nil
		code, _, errOut := runMainWithIO(t, "", append([]string{
			"run", "--api-key", "k", "--provider", "local", "--no-session",
		}, args...)...)
		if code != 0 {
			t.Fatalf("run %v: code=%d err=%q", args, code, errOut)
		}
		if len(bodies) == 0 {
			t.Fatalf("run %v: no request captured", args)
		}
		return errOut
	}
	// A configured model without the thinking capability clamps the flag to off.
	run("--model", "no-think", "--thinking", "high", "hi")
	if th, ok := bodies[len(bodies)-1]["thinking"]; ok {
		t.Errorf("thinking=false model sent thinking payload via --thinking: %v", th)
	}
	// The :level suffix is clamped the same way.
	run("--model", "no-think:medium", "hi")
	if th, ok := bodies[len(bodies)-1]["thinking"]; ok {
		t.Errorf("thinking=false model sent thinking payload via suffix: %v", th)
	}
	// A configured model with the capability keeps the payload.
	run("--model", "can-think", "--thinking", "high", "hi")
	th, _ := bodies[len(bodies)-1]["thinking"].(map[string]any)
	if th == nil || th["budget_tokens"] != float64(8192) {
		t.Errorf("thinking=true model payload = %v", bodies[len(bodies)-1]["thinking"])
	}
}

// EOF: "run_thinking_test.go"
