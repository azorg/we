// File: "redaction_policy_test.go"

package cmd

import (
	"os"
	"path/filepath"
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

	code, out, errOut := runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "policy: ask") || !strings.Contains(out, "effective-policy: ask") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "policy", "--json")
	if code != 0 || !strings.Contains(out, `"policy": "ask"`) || !strings.Contains(out, `"effective-policy": "ask"`) {
		t.Fatalf("policy json: code=%d out=%q err=%q", code, out, errOut)
	}
	// BUG 0067 regression: get/set/show verbs are not part of the grammar
	// (SPEC-W W-REQ-07); they fail with code 2 and a canonical hint without
	// writing the policy.
	for _, verb := range [][]string{
		{"policy", "set", "mask", "--scope", "project"},
		{"policy", "show"},
		{"policy", "get"},
		{"policy", "bogus"},
	} {
		code, _, errOut = runMainWithIO(t, "", append([]string{"redaction"}, verb...)...)
		if code != 2 || !strings.Contains(errOut, "use: we redaction policy [ask|mask|send]") {
			t.Fatalf("verb form %v: code=%d err=%q", verb, code, errOut)
		}
	}
	if _, err := os.Stat(config.RedactionPolicyPath(agentDir)); !os.IsNotExist(err) {
		t.Fatalf("rejected verb form wrote the project policy store: %v", err)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "policy", "mask", "--scope", "project")
	if code != 0 || !strings.Contains(out, "effective-policy: mask") {
		t.Fatalf("project policy set: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(config.RedactionPolicyPath(agentDir)); err != nil {
		t.Fatalf("project policy store missing: %v", err)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "effective-policy: mask") || !strings.Contains(out, "project-policy: mask") {
		t.Fatalf("status after project: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "reset", "--scope", "project")
	if code != 0 || !strings.Contains(out, "reset: project") {
		t.Fatalf("project reset: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(config.RedactionPolicyPath(agentDir)); !os.IsNotExist(err) {
		t.Fatalf("project policy store still present: %v", err)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.policy", "send")
	if code != 0 || !strings.Contains(out, "send") || !strings.Contains(errOut, "warning") {
		t.Fatalf("set send policy: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "redaction.policy")
	if code != 0 || strings.TrimSpace(out) != "send" {
		t.Fatalf("get policy = %q code=%d", out, code)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "redaction.policy", "bogus")
	if code == 0 || !strings.Contains(errOut, "ask") {
		t.Fatalf("invalid policy accepted: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "reset", "--scope", "user")
	if code != 0 || !strings.Contains(out, "reset: user") {
		t.Fatalf("user reset: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "policy: ask") {
		t.Fatalf("status after reset: code=%d out=%q", code, out)
	}
	for _, legacy := range [][]string{
		{"config", "redaction.disable", "true"},
		{"config", "redaction.disable"},
		{"config", "redaction.style", "format"},
	} {
		code, _, errOut = runMainWithIO(t, "", legacy...)
		if code == 0 {
			t.Errorf("legacy command %v unexpectedly succeeded", legacy)
		}
	}
	code, _, errOut = runMainWithIO(t, "", "redaction", "policy", "mask", "--scope", "session")
	if code != 2 || !strings.Contains(errOut, "interactive") {
		t.Fatalf("session scope CLI: code=%d err=%q", code, errOut)
	}
}

// TestRedactionStatusMatchesEffectivePolicy is the BUG 0061 regression test:
// the status of an always-enabled engine reports the effective policy and its
// source (project store overriding the user policy) instead of "disabled".
func TestRedactionStatusMatchesEffectivePolicy(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(ws)

	code, out, errOut := runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "redaction: enabled") || !strings.Contains(out, "effective-source: user") {
		t.Fatalf("default status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.policy", "send")
	if code != 0 || !strings.Contains(out, "send") {
		t.Fatalf("set user send: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "policy", "mask", "--scope", "project")
	if code != 0 || !strings.Contains(out, "effective-policy: mask") {
		t.Fatalf("set project mask: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "status")
	if code != 0 || strings.Contains(out, "redaction: disabled") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, want := range []string{
		"redaction: enabled",
		"policy: send",
		"effective-policy: mask",
		"effective-source: project",
		"project-policy: mask",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("status missing %q:\n%s", want, out)
		}
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "status", "--json")
	if code != 0 || !strings.Contains(out, `"enabled": true`) || !strings.Contains(out, `"effective-source": "project"`) {
		t.Fatalf("status json: code=%d out=%q err=%q", code, out, errOut)
	}
	// The project store is the only override: reset restores the user policy.
	code, out, errOut = runMainWithIO(t, "", "redaction", "reset", "--scope", "project")
	if code != 0 {
		t.Fatalf("reset project: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "effective-policy: send") || !strings.Contains(out, "effective-source: user") {
		t.Fatalf("status after reset: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestRedactionFilePathGrammarCLI is the S2 CLI contract (D-130 5.2): the
// redaction command owns redaction.yaml through projects.<workspace>.policy,
// unset deletes the store when it becomes empty and the removed markers
// spellings point at the config.yaml leaves.
func TestRedactionFilePathGrammarCLI(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(ws)
	path := "projects." + ws + ".policy"
	if code, out, errOut := runMainWithIO(t, "", "redaction", path); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("redaction %s before set: code=%d out=%q err=%q", path, code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "redaction", path, "mask"); code != 0 || !strings.Contains(out, "redaction:"+path+": mask") {
		t.Fatalf("redaction %s mask: code=%d out=%q err=%q", path, code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, config.RedactionPolicyFileName)); err != nil {
		t.Fatalf("redaction.yaml missing after set: %v", err)
	}
	if code, out, errOut := runMainWithIO(t, "", "redaction", path); code != 0 || strings.TrimSpace(out) != "mask" {
		t.Fatalf("redaction %s get: code=%d out=%q err=%q", path, code, out, errOut)
	}
	if code, _, errOut := runMainWithIO(t, "", "redaction", path, "bogus"); code != 1 || !strings.Contains(errOut, "invalid redaction policy") {
		t.Fatalf("invalid policy: code=%d err=%q", code, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "redaction", "unset", path); code != 0 || !strings.Contains(out, "reset: redaction:"+path) {
		t.Fatalf("redaction unset %s: code=%d out=%q err=%q", path, code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, config.RedactionPolicyFileName)); !os.IsNotExist(err) {
		t.Fatalf("redaction.yaml not removed after unset: %v", err)
	}
	// Removed marker spellings fail closed with the config.yaml hint.
	for _, tc := range []struct{ token, want string }{
		{"markers", "use: we config redaction.markers.*"},
		{"style", "use: we config redaction.style"},
	} {
		code, out, errOut := runMainWithIO(t, "", "redaction", tc.token)
		if code != 2 || out != "" || !strings.Contains(errOut, tc.want) {
			t.Errorf("we redaction %s: code=%d out=%q err=%q want %q", tc.token, code, out, errOut, tc.want)
		}
	}
	// The config.yaml leaves stay reachable through the config command.
	if code, out, errOut := runMainWithIO(t, "", "config", "redaction.markers.prefix", "##"); code != 0 {
		t.Fatalf("config redaction.markers.prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "config", "redaction.markers.prefix"); code != 0 || strings.TrimSpace(out) != "##" {
		t.Fatalf("config redaction.markers.prefix get: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "redaction_policy_test.go"
