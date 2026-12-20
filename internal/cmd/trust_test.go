// File: "trust_test.go"

package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func Test_Main_TrustCommands(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "config", "trust", "status", ws)
	if code != 0 || !strings.Contains(out, "decision: ask") {
		t.Fatalf("trust status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "trust", "allow", ws)
	if code != 0 || !strings.Contains(out, "trust trusted:") {
		t.Fatalf("trust allow: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "trust", "status", ws, "--json")
	var payload map[string]string
	if code != 0 || json.Unmarshal([]byte(out), &payload) != nil || payload["decision"] != "trusted" {
		t.Errorf("status json = %q", out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "trust", "deny", ws)
	if code != 0 || !strings.Contains(out, "trust denied:") {
		t.Errorf("deny: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "trust", "list")
	if code != 0 || !strings.Contains(out, "denied") {
		t.Errorf("list: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "trust", "reset", ws)
	if code != 0 || !strings.Contains(out, "trust reset:") {
		t.Errorf("reset: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "trust", "status", ws)
	if code != 0 || !strings.Contains(out, "decision: ask") {
		t.Errorf("after reset: code=%d out=%q", code, out)
	}
}

// EOF: "trust_test.go"

func TestDefaultProjectTrustConfig(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	if projectTrusted(ws) {
		t.Fatal("default project trust must be ask (untrusted) without decision")
	}
	if code, _, errOut := runMainWithIO(t, "", "config", "set", "config:default-project-trust", "trusted"); code != 0 {
		t.Fatalf("config set: %s", errOut)
	}
	if !projectTrusted(ws) {
		t.Fatal("default-project-trust=trusted did not apply")
	}
	if _, err := resolveProjectTrust(ws, false, true); err != nil {
		t.Fatal(err)
	}
	if ok, _ := resolveProjectTrust(ws, false, true); ok {
		t.Fatal("--no-approve must override default-project-trust=trusted")
	}
	if code, _, errOut := runMainWithIO(t, "", "config", "set", "config:default-project-trust", "denied"); code != 0 {
		t.Fatalf("config set denied: %s", errOut)
	}
	if projectTrusted(ws) {
		t.Fatal("default-project-trust=denied did not apply")
	}
}
