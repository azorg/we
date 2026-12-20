// File: "permissions_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_Main_PermissionsUnifiedCLI(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")

	code, out, errOut := runMainWithIO(t, "", "permissions", "allow", "read", "README.md", "--project", ws)
	if code != 0 || !strings.Contains(out, "rule added") {
		t.Fatalf("allow: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "deny", "bash", "rm -rf *", "--project", ws)
	if code != 0 || !strings.Contains(out, "deny bash") {
		t.Fatalf("deny: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "allow", "bash", "git status *", "--scope", "user", "--project", ws)
	if code != 0 || !strings.Contains(out, "[user]") {
		t.Fatalf("allow user: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "list", "--project", ws, "--json")
	if code != 0 {
		t.Fatalf("list json: code=%d err=%q", code, errOut)
	}
	var payload struct {
		Workspace string `json:"workspace"`
		Mode      string `json:"mode"`
		Rules     []struct {
			ID       string `json:"id"`
			Tool     string `json:"tool"`
			Resource string `json:"resource"`
			Effect   string `json:"effect"`
			Source   string `json:"source"`
		} `json:"rules"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("list json decode: %v out=%q", err, out)
	}
	if len(payload.Rules) != 3 || payload.Mode != "chat" {
		t.Errorf("list = %+v", payload)
	}
	if payload.Rules[0].Source == "" || payload.Rules[0].ID == "" {
		t.Errorf("rule missing source/id: %+v", payload.Rules[0])
	}
	// Revoke by tool/resource.
	code, out, errOut = runMainWithIO(t, "", "permissions", "revoke", "bash", "rm -rf *", "--project", ws)
	if code != 0 || !strings.Contains(out, "rules removed: 1") {
		t.Fatalf("revoke: code=%d out=%q err=%q", code, out, errOut)
	}
	// Revoke by id (pick the remaining read rule).
	readID := ""
	for _, r := range payload.Rules {
		if r.Tool == "read" {
			readID = r.ID
		}
	}
	if readID == "" {
		t.Fatalf("read rule id missing: %+v", payload.Rules)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "revoke", readID, "--project", ws)
	if code != 0 || !strings.Contains(out, "rules removed: 1") {
		t.Fatalf("revoke id: code=%d out=%q err=%q", code, out, errOut)
	}
	// Reset project leaves user rule.
	code, out, errOut = runMainWithIO(t, "", "permissions", "reset", "--scope", "project", "--project", ws)
	if code != 0 {
		t.Fatalf("reset project: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "list", "--project", ws, "--json")
	if code != 0 || strings.Count(out, `"tool"`) != 1 {
		t.Errorf("after project reset list = %q err=%q", out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "reset", "--scope", "all", "--project", ws)
	if code != 0 || !strings.Contains(out, "rules reset: 1") {
		t.Errorf("reset all: code=%d out=%q err=%q", code, out, errOut)
	}
	// Mode show/set persists chat/full-access.
	code, out, errOut = runMainWithIO(t, "", "permissions", "mode")
	if code != 0 || !strings.Contains(out, "permission-mode: chat") {
		t.Errorf("mode show: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "mode", "full-access")
	if code != 0 || !strings.Contains(out, "permission-mode: full-access") {
		t.Errorf("mode set: code=%d out=%q err=%q", code, out, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil || !strings.Contains(string(raw), "permission-mode: full-access") {
		t.Errorf("config permission-mode = %q err=%v", raw, err)
	}
	code, _, errOut = runMainWithIO(t, "", "permissions", "mode", "bogus")
	if code != 2 || !strings.Contains(errOut, "invalid mode") {
		t.Errorf("mode bogus: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "permissions", "allow")
	if code != 2 || !strings.Contains(errOut, "tool name is required") {
		t.Errorf("allow missing tool: code=%d err=%q", code, errOut)
	}
}

// EOF: "permissions_test.go"
