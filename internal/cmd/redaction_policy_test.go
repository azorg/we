// File: "redaction_policy_test.go"

package cmd

import (
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestConfigRedactionPolicyOperations(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(ws)

	code, out, errOut := runMainWithIO(t, "", "config", "redaction", "status")
	if code != 0 || !strings.Contains(out, "policy: ask") || !strings.Contains(out, "effective-policy: ask") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction", "policy", "show", "--json")
	if code != 0 || !strings.Contains(out, `"policy": "ask"`) || !strings.Contains(out, `"effective-policy": "ask"`) {
		t.Fatalf("policy show json: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction", "policy", "set", "mask", "--scope", "project")
	if code != 0 || !strings.Contains(out, "effective-policy: mask") {
		t.Fatalf("project policy set: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(config.RedactionPolicyPath(agentDir)); err != nil {
		t.Fatalf("project policy store missing: %v", err)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction", "status")
	if code != 0 || !strings.Contains(out, "effective-policy: mask") || !strings.Contains(out, "project-policy: mask") {
		t.Fatalf("status after project: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction", "reset", "--scope", "project")
	if code != 0 || !strings.Contains(out, "reset: project") {
		t.Fatalf("project reset: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(config.RedactionPolicyPath(agentDir)); !os.IsNotExist(err) {
		t.Fatalf("project policy store still present: %v", err)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.policy", "send")
	if code != 0 || !strings.Contains(out, "send") || !strings.Contains(errOut, "warning") {
		t.Fatalf("set send policy: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "get", "config:redaction.policy")
	if code != 0 || strings.TrimSpace(out) != "send" {
		t.Fatalf("get policy = %q code=%d", out, code)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.policy", "bogus")
	if code == 0 || !strings.Contains(errOut, "ask") {
		t.Fatalf("invalid policy accepted: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction", "reset", "--scope", "user")
	if code != 0 || !strings.Contains(out, "reset: user") {
		t.Fatalf("user reset: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "redaction", "status")
	if code != 0 || !strings.Contains(out, "policy: ask") {
		t.Fatalf("status after reset: code=%d out=%q", code, out)
	}
	for _, legacy := range [][]string{
		{"config", "set", "config:redaction.disable", "true"},
		{"config", "get", "config:redaction.disable"},
		{"config", "set", "config:redaction.style", "format"},
	} {
		code, _, errOut = runMainWithIO(t, "", legacy...)
		if code == 0 {
			t.Errorf("legacy command %v unexpectedly succeeded", legacy)
		}
	}
	code, _, errOut = runMainWithIO(t, "", "config", "redaction", "policy", "set", "mask", "--scope", "session")
	if code != 2 || !strings.Contains(errOut, "interactive") {
		t.Fatalf("session scope CLI: code=%d err=%q", code, errOut)
	}
}

// EOF: "redaction_policy_test.go"
