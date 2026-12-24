// File: "td030_permissions_test.go"

package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/perm"
)

func TestPermissionsCLIManagedListingAndScopedReset(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Chdir(ws)
	t.Setenv("WE_AGENT_DIR", agent)
	policy := filepath.Join(t.TempDir(), "policy.yaml")
	writeCLIFixture(t, policy, "version: 1\npermission-mode: ask\ndeny-tools: [write]\ndeny-resources:\n  - tool: read\n    resource: private.txt\n")
	t.Setenv("WE_MANAGED_POLICY", policy)
	run := func(wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", append([]string{"permissions"}, args...)...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	canonical, err := filepath.EvalSymlinks(ws)
	if err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("workspace: %s\nmode: chat\nrules:\n", canonical)
	managed := "  [managed] deny write \"*\" id=\n  [managed] deny read \"private.txt\" id=\n"
	run(0, prefix+managed, "", "list")
	code, out, stderr := runMainWithIO(t, "", "permissions", "allow", "read", "notes.txt", "--scope", "user", "--json")
	var rule perm.Rule
	if err := json.Unmarshal([]byte(out), &rule); err != nil || code != 0 || stderr != "" || rule.ID == "" || rule.Effect != perm.Allow || rule.Scope != perm.User || rule.Resource != "notes.txt" || rule.Tool != "read" {
		t.Fatalf("allow = %d, %q, %q (%v)", code, out, stderr, err)
	}
	run(0, prefix+fmt.Sprintf("  [user] allow read \"notes.txt\" id=%s\n", rule.ID)+managed, "", "list", "--scope", "user")
	run(0, prefix+managed, "", "list", "--scope", "project")
	run(0, "{\n  \"removed\": 0\n}\n", "", "reset", "--scope", "project", "--json")
	run(0, "{\n  \"removed\": 1\n}\n", "", "revoke", rule.ID, "--json")
	run(0, prefix+managed, "", "list")
	run(0, "{\n  \"permission-mode\": \"ask\"\n}\n", "", "mode", "read-all", "--json")
	run(0, "{\n  \"permission-mode\": \"ask\"\n}\n", "", "mode", "--json")
}

func TestPermissionsCLIInvalidInputDoesNotCreateRules(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_MANAGED_POLICY", "")
	t.Chdir(t.TempDir())
	for _, sub := range []string{"list", "allow", "deny", "read-all", "revoke", "reset", "mode"} {
		t.Run(sub, func(t *testing.T) {
			code, out, stderr := runMainWithIO(t, "", "permissions", sub, "--bad")
			assertCLIResult(t, code, out, stderr, 2, "", "we permissions "+sub+": flag provided but not defined: -bad\n")
		})
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"allow", "read", "--scope", "all"}, "allow: --scope must be session, project, or user"},
		{[]string{"read-all", "--scope", "once"}, "read-all: --scope must be session, project, or user"},
		{[]string{"revoke"}, "revoke: rule id or tool name is required"},
		{[]string{"list", "--scope", "nowhere"}, `list: perm: invalid scope "nowhere" (once|session|project|user)`},
		{[]string{"revoke", "read", "--scope", "nowhere"}, `revoke: perm: invalid scope "nowhere" (once|session|project|user)`},
		{[]string{"reset", "--scope", "nowhere"}, `reset: perm: invalid scope "nowhere" (once|session|project|user)`},
	} {
		code, out, stderr := runMainWithIO(t, "", append([]string{"permissions"}, tc.args...)...)
		assertCLIResult(t, code, out, stderr, 2, "", "we permissions "+tc.want+"\n")
	}
	entries, err := os.ReadDir(agent)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid commands changed agent dir: %v, %v", entries, err)
	}
	ws, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runMainWithIO(t, "", "permissions", "list")
	assertCLIResult(t, code, out, stderr, 0, "workspace: "+ws+"\nmode: chat\nrules: none\n", "")
}

// EOF: "td030_permissions_test.go"
