// File: "boundary_test.go"

package policy

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadManagedPolicyFromEnvironment(t *testing.T) {
	t.Setenv("WE_MANAGED_POLICY", " \t")
	if got, want := DefaultPath(), filepath.Join("/etc/we", "policy.yaml"); got != want {
		t.Errorf("DefaultPath with blank override = %q, want %q", got, want)
	}
	path := filepath.Join(t.TempDir(), "managed.JSON")
	t.Setenv("WE_MANAGED_POLICY", " "+path+" ")
	if got := DefaultPath(); got != path {
		t.Errorf("DefaultPath with override = %q, want %q", got, path)
	}
	if p, err := Load(); p != nil || err != nil {
		t.Errorf("Load with missing file = (%+v, %v), want (nil, nil)", p, err)
	}
	const data = `{"permission-mode":" acceptedits ","deny-tools":["write"],"deny-resources":[{"tool":"read","resource":"private/*"}],"require-sandbox":true,"tool-call-before":{"command":"true","timeout-seconds":2}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	want := &Policy{
		Version:        1,
		PermissionMode: "accept-edits",
		DenyTools:      []string{"write"},
		DenyResources:  []DenyRule{{Tool: "read", Resource: "private/*"}},
		RequireSandbox: true,
		ToolCallBefore: &HookConfig{Command: "true", TimeoutSeconds: 2},
		Source:         path,
	}
	p, err := Load()
	if err != nil || !reflect.DeepEqual(p, want) {
		t.Fatalf("Load = (%#v, %v), want (%#v, nil)", p, err, want)
	}
	if got := p.CapMode("full-access"); got != "accept-edits" {
		t.Errorf("CapMode(full-access) = %q, want accept-edits", got)
	}
}

func TestLoadPathRejectsInvalidPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, data, wantError string
	}{
		{"invalid mode", `{"permission-mode":"unsupported"}`, `policy: invalid permission-mode "unsupported"`},
		{"blank command", `{"tool-call-before":{"command":" \t"}}`, "policy: tool-call-before.command is required"},
		{"negative timeout", `{"tool-call-before":{"command":"true","timeout-seconds":-1}}`, "policy: tool-call-before.timeout-seconds must be non-negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "policy.json")
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := LoadPath(path); got != nil || err == nil || err.Error() != tc.wantError {
				t.Errorf("LoadPath = (%+v, %v), want (nil, %q)", got, err, tc.wantError)
			}
		})
	}
}

func TestLoadPathRejectsMalformedJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"version":`), 0o600); err != nil {
		t.Fatal(err)
	}
	var syntax *json.SyntaxError
	if got, err := LoadPath(path); got != nil || !errors.As(err, &syntax) || !strings.HasPrefix(err.Error(), "policy: decode "+path+": ") {
		t.Errorf("LoadPath = (%+v, %v), want nil policy and wrapped decode error for %q", got, err, path)
	}
}

// EOF: "boundary_test.go"
