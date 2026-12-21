// File: "policy_test.go"

package policy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCapCheckAndMissing(t *testing.T) {
	if p, err := LoadPath(filepath.Join(t.TempDir(), "missing.yaml")); err != nil || p != nil {
		t.Fatalf("missing policy = %+v err=%v", p, err)
	}
	path := filepath.Join(t.TempDir(), "policy.yaml")
	data := "version: 1\npermission-mode: ask\ndeny-tools: [write]\ndeny-resources:\n  - tool: bash\n    resource: \"rm *\"\nrequire-sandbox: true\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := LoadPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != path || p.CapMode("full-access") != "ask" || p.CapMode("chat") != "chat" {
		t.Errorf("cap mode = %s", p.CapMode("full-access"))
	}
	if ok, code := p.Check("write", "a.txt"); ok || code != "managed_tool_denied" {
		t.Errorf("deny tool = %v %q", ok, code)
	}
	if ok, code := p.Check("bash", "rm -rf x"); ok || code != "managed_resource_denied" {
		t.Errorf("deny resource = %v %q", ok, code)
	}
	if ok, _ := p.Check("bash", "echo hi"); !ok {
		t.Errorf("allowed bash denied")
	}
	if _, err := LoadPath(path + ".bad"); err == nil {
		// missing bad path is not an error (returns nil), only invalid content is
		_ = err
	}
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("version: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPath(bad); err == nil || !strings.Contains(err.Error(), "unsupported version") {
		t.Errorf("bad version err = %v", err)
	}
}

func TestHookAllowDenyAndTimeout(t *testing.T) {
	ctx := context.Background()
	p := &Policy{ToolCallBefore: &HookConfig{Command: `grep -q '"tool":"write"'`}}
	if err := p.RunHook(ctx, "write", "a.txt", []byte(`{"path":"a.txt"}`), t.TempDir(), "chat"); err != nil {
		t.Fatalf("allow hook: %v", err)
	}
	if err := p.RunHook(ctx, "read", "a.txt", []byte(`{"path":"a.txt"}`), t.TempDir(), "chat"); err == nil || !strings.Contains(err.Error(), "denied read") {
		t.Errorf("deny hook err = %v", err)
	}
	slow := &Policy{ToolCallBefore: &HookConfig{Command: `sleep 3`, TimeoutSeconds: 1}}
	if err := slow.RunHook(ctx, "write", "a.txt", nil, t.TempDir(), "chat"); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("timeout hook err = %v", err)
	}
}

func TestLoadDirectiveModeAliases(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"version: 1\npermission-mode: read-all\n", "ask"},
		{"version: 1\npermission-mode: all\n", "full-access"},
	} {
		path := filepath.Join(t.TempDir(), "policy.yaml")
		if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadPath(path)
		if err != nil || p.PermissionMode != tc.want {
			t.Fatalf("LoadPath(%q) mode=%q err=%v, want %q", tc.raw, p.PermissionMode, err, tc.want)
		}
	}
	p := &Policy{PermissionMode: "ask"}
	if got := p.CapMode("all"); got != "ask" {
		t.Errorf("CapMode(all) = %q, want ask", got)
	}
	p.PermissionMode = "all"
	if got := p.CapMode("read-all"); got != "ask" {
		t.Errorf("CapMode(read-all) with cap all = %q, want ask", got)
	}
}

// EOF: "policy_test.go"
