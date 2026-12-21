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

	code, out, errOut := runMainWithIO(t, "", "config", "permissions", "allow", "read", "README.md", "--project", ws)
	if code != 0 || !strings.Contains(out, "rule added") {
		t.Fatalf("allow: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "deny", "bash", "rm -rf *", "--project", ws)
	if code != 0 || !strings.Contains(out, "deny bash") {
		t.Fatalf("deny: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "allow", "bash", "git status *", "--scope", "user", "--project", ws)
	if code != 0 || !strings.Contains(out, "[user]") {
		t.Fatalf("allow user: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "list", "--project", ws, "--json")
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
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "revoke", "bash", "rm -rf *", "--project", ws)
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
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "revoke", readID, "--project", ws)
	if code != 0 || !strings.Contains(out, "rules removed: 1") {
		t.Fatalf("revoke id: code=%d out=%q err=%q", code, out, errOut)
	}
	// Reset project leaves user rule.
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "reset", "--scope", "project", "--project", ws)
	if code != 0 {
		t.Fatalf("reset project: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "list", "--project", ws, "--json")
	if code != 0 || strings.Count(out, `"tool"`) != 1 {
		t.Errorf("after project reset list = %q err=%q", out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "reset", "--scope", "all", "--project", ws)
	if code != 0 || !strings.Contains(out, "rules reset: 1") {
		t.Errorf("reset all: code=%d out=%q err=%q", code, out, errOut)
	}
	// Mode show/set persists chat/full-access.
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "mode")
	if code != 0 || !strings.Contains(out, "permission-mode: chat") {
		t.Errorf("mode show: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "mode", "full-access")
	if code != 0 || !strings.Contains(out, "permission-mode: full-access") {
		t.Errorf("mode set: code=%d out=%q err=%q", code, out, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil || !strings.Contains(string(raw), "permission-mode: full-access") {
		t.Errorf("config permission-mode = %q err=%v", raw, err)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "permissions", "mode", "bogus")
	if code != 2 || !strings.Contains(errOut, "invalid mode") {
		t.Errorf("mode bogus: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "permissions", "allow")
	if code != 2 || !strings.Contains(errOut, "tool name is required") {
		t.Errorf("allow missing tool: code=%d err=%q", code, errOut)
	}
}

func Test_Main_PermissionsDirectivesAndModeAliases(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")

	code, out, errOut := runMainWithIO(t, "", "config", "permissions", "read-all", "--project", ws)
	if code != 0 || strings.Count(out, "rule added:") != 4 || !strings.Contains(out, `"**"`) {
		t.Fatalf("read-all: code=%d out=%q err=%q", code, out, errOut)
	}
	decoded := func(raw string) []struct {
		Tool     string `json:"tool"`
		Resource string `json:"resource"`
		Effect   string `json:"effect"`
		Scope    string `json:"scope"`
	} {
		var payload struct {
			Rules []struct {
				Tool     string `json:"tool"`
				Resource string `json:"resource"`
				Effect   string `json:"effect"`
				Scope    string `json:"scope"`
			} `json:"rules"`
		}
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			t.Fatalf("list decode: %v raw=%q", err, raw)
		}
		return payload.Rules
	}
	code, raw, errOut := runMainWithIO(t, "", "config", "permissions", "list", "--project", ws, "--json")
	if code != 0 {
		t.Fatalf("list: code=%d err=%q", code, errOut)
	}
	rules := decoded(raw)
	if len(rules) != 4 {
		t.Fatalf("read-all rules = %d, want 4: %+v", len(rules), rules)
	}
	for _, r := range rules {
		if r.Resource != "**" || r.Effect != "allow" {
			t.Errorf("read-all rule = %+v", r)
		}
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "revoke", "read-all", "--project", ws)
	if code != 0 || !strings.Contains(out, "rules removed: 4") {
		t.Fatalf("revoke read-all: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "all", "--scope", "user", "--project", ws)
	if code != 0 || strings.Count(out, "rule added:") != 7 {
		t.Fatalf("all: code=%d out=%q err=%q", code, out, errOut)
	}
	code, raw, errOut = runMainWithIO(t, "", "config", "permissions", "list", "--project", ws, "--json")
	if code != 0 || len(decoded(raw)) != 7 {
		t.Fatalf("list all: code=%d raw=%q err=%q", code, raw, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "revoke", "all", "--project", ws)
	if code != 0 || !strings.Contains(out, "rules removed: 7") {
		t.Fatalf("revoke all: code=%d out=%q err=%q", code, out, errOut)
	}
	// allow/deny expand directives in the same service.
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "allow", "read-all", "--scope", "session", "--project", ws)
	if code != 0 || strings.Count(out, "rule added:") != 4 {
		t.Fatalf("allow read-all: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "deny", "all", "--scope", "project", "--project", ws)
	if code != 0 || strings.Count(out, "rule added:") != 7 || !strings.Contains(out, "deny") {
		t.Fatalf("deny all: code=%d out=%q err=%q", code, out, errOut)
	}
	code, raw, errOut = runMainWithIO(t, "", "config", "permissions", "list", "--project", ws, "--json")
	if code != 0 || len(decoded(raw)) != 7 || decoded(raw)[0].Effect != "deny" {
		t.Fatalf("list deny all: code=%d raw=%q err=%q", code, raw, errOut)
	}
	// Mode aliases normalize to canonical ask/full-access and persist.
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "mode", "read-all")
	if code != 0 || !strings.Contains(out, "permission-mode: ask") {
		t.Fatalf("mode read-all: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "permissions", "mode", "all")
	if code != 0 || !strings.Contains(out, "permission-mode: full-access") {
		t.Fatalf("mode all: code=%d out=%q err=%q", code, out, errOut)
	}
	rawCfg, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil || !strings.Contains(string(rawCfg), "permission-mode: full-access") {
		t.Errorf("config permission-mode = %q err=%v", rawCfg, err)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:permission-mode", "read-all")
	if code != 0 {
		t.Fatalf("config set read-all: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "get", "config:permission-mode")
	if code != 0 || strings.TrimSpace(out) != "ask" {
		t.Fatalf("config get read-all: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "permissions_test.go"
