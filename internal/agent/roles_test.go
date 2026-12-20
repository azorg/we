// File: "roles_test.go"

package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRolesAndResolveModel(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "reviewer.md"), []byte("---\nname: reviewer\nmodel: local/qwen:high\ndescription: reviews code\nmax-steps: 5\nmax-tokens: 1024\nmax-duration: 2s\n---\n\nYou are a strict reviewer.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "helper.md"), []byte("Be helpful.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	roles := LoadRoles(root)
	if len(roles) != 2 || roles[0].Name != "helper" || roles[1].Name != "reviewer" {
		t.Fatalf("roles = %+v", roles)
	}
	r, ok := FindRole(roles, "reviewer")
	if !ok || r.Model != "local/qwen:high" || r.MaxSteps != 5 || r.MaxTokens != 1024 || r.MaxDurationSeconds != 2 || r.SystemPrompt != "You are a strict reviewer." {
		t.Errorf("reviewer role = %+v ok=%v", r, ok)
	}
	if got := ResolveModel("call/model", r.Model, "parent/model", "default/model"); got != "call/model" {
		t.Errorf("explicit call priority = %q", got)
	}
	if got := ResolveModel("", r.Model, "parent/model", "default/model"); got != "local/qwen:high" {
		t.Errorf("role priority = %q", got)
	}
	if got := ResolveModel("", "", "parent/model", "default/model"); got != "parent/model" {
		t.Errorf("parent priority = %q", got)
	}
	if got := ResolveModel("", "", "", "default/model"); got != "default/model" {
		t.Errorf("default priority = %q", got)
	}
}

// EOF: "roles_test.go"
