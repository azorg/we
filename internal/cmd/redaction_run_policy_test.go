// File: "redaction_run_policy_test.go"

package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// redactionRunServer is a minimal Anthropic-compatible provider that records
// every request body so tests can assert what was actually sent.
func redactionRunServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(data))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"ok"}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

func redactionRunArgs(baseURL, policy, prompt string) []string {
	args := []string{"run", "--no-mcp", "--no-session", "--api-key", "test-key",
		"--base-url", baseURL, "--provider", "anthropic-messages", "--model", "m1"}
	if policy != "" {
		args = append(args, "--redaction-policy", policy)
	}
	return append(args, prompt)
}

// TestRunHeadlessRedactionAskFailsClosedWithHint is the BUG 0060 regression:
// non-interactive ask fails closed without calling the provider, reports that
// an interactive approver is missing (not "cancelled by user") and names the
// run-level override.
func TestRunHeadlessRedactionAskFailsClosedWithHint(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("WE_SESSION_DIR", "")
	t.Chdir(t.TempDir())
	srv, bodies := redactionRunServer(t)

	code, _, errOut := runMainWithIO(t, "", redactionRunArgs(srv.URL, "", "mail alice@example.com")...)
	if code == 0 {
		t.Fatalf("headless ask succeeded, want fail closed")
	}
	if len(*bodies) != 0 {
		t.Fatalf("provider called %d times without approver", len(*bodies))
	}
	for _, want := range []string{"redaction requires an interactive approver", "EMAIL", "--redaction-policy", "mask|send"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("error missing %q: %q", want, errOut)
		}
	}
	if strings.Contains(errOut, "cancelled by user") {
		t.Errorf("error still blames the user: %q", errOut)
	}
}

// TestRunRedactionPolicyOverride checks the run-level flag overrides the
// configured policy without touching global config: mask hides the candidate
// from the provider, send passes it through with a warning.
func TestRunRedactionPolicyOverride(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("WE_SESSION_DIR", "")
	t.Chdir(t.TempDir())
	srv, bodies := redactionRunServer(t)

	code, out, errOut := runMainWithIO(t, "", redactionRunArgs(srv.URL, "mask", "mail alice@example.com")...)
	if code != 0 {
		t.Fatalf("mask run: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(*bodies) != 1 {
		t.Fatalf("mask run provider calls = %d, want 1", len(*bodies))
	}
	if strings.Contains((*bodies)[0], "alice@example.com") {
		t.Errorf("mask run leaked raw email: %s", (*bodies)[0])
	}
	if !strings.Contains((*bodies)[0], "__WE_") {
		t.Errorf("mask run missing placeholder: %s", (*bodies)[0])
	}

	*bodies = nil
	code, out, errOut = runMainWithIO(t, "", redactionRunArgs(srv.URL, "send", "mail alice@example.com")...)
	if code != 0 {
		t.Fatalf("send run: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(*bodies) != 1 || !strings.Contains((*bodies)[0], "alice@example.com") {
		t.Fatalf("send run did not pass candidate through: calls=%d", len(*bodies))
	}
	if !strings.Contains(errOut, "warning") || !strings.Contains(errOut, "redaction policy send") {
		t.Errorf("send run missing warning: %q", errOut)
	}

	code, _, errOut = runMainWithIO(t, "", redactionRunArgs(srv.URL, "bogus", "mail alice@example.com")...)
	if code != 2 || !strings.Contains(errOut, "invalid --redaction-policy") {
		t.Errorf("invalid policy: code=%d err=%q", code, errOut)
	}

	// The override is run-scoped and never persisted to config.yaml.
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.policy")
	if code != 0 || strings.TrimSpace(out) != "ask" {
		t.Errorf("config policy changed: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "redaction_run_policy_test.go"
