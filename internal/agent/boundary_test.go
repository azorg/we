// File: "boundary_test.go"

package agent

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadRolesBoundaryInputs(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		".md":         "No usable name.",
		"ignored.txt": "Not a role.",
		"short.md":    "---\r\n# Limits\r\n\r\ninvalid line\r\nname: 'alpha'\r\ndescription: \"short task\"\r\nmodel: local/model:high\r\nmax-steps: -1\r\nmax-tokens: invalid\r\nmax-duration: 1ms\r\n---\r\nDo the short task.\r\n",
		"seconds.md":  "---\nmax-duration: 3\n---\nTask in seconds.\n",
		"invalid.md":  "---\nmax-duration: -1s\n---\nNo valid duration.\n",
		"partial.md":  "---\r\nname: not-a-role-name\r\nNo closing delimiter.\r\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "directory.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	want := []Role{
		{Name: "alpha", Description: "short task", Model: "local/model:high", MaxDurationSeconds: 1, SystemPrompt: "Do the short task.", Path: filepath.Join(root, "short.md")},
		{Name: "invalid", SystemPrompt: "No valid duration.", Path: filepath.Join(root, "invalid.md")},
		{Name: "partial", SystemPrompt: "---\nname: not-a-role-name\nNo closing delimiter.", Path: filepath.Join(root, "partial.md")},
		{Name: "seconds", MaxDurationSeconds: 3, SystemPrompt: "Task in seconds.", Path: filepath.Join(root, "seconds.md")},
	}
	got := LoadRoles(" \t", filepath.Join(root, "missing"), root, root)
	if !slices.Equal(got, want) {
		t.Fatalf("LoadRoles = %+v, want %+v", got, want)
	}
	if role, ok := FindRole(got, "Alpha"); ok || role != (Role{}) {
		t.Errorf("FindRole(Alpha) = (%+v, %v), want zero role and false", role, ok)
	}
}

func TestResolveModelWhitespace(t *testing.T) {
	if got := ResolveModel(" \t", "  local/model  ", "parent/model", "default/model"); got != "local/model" {
		t.Errorf("ResolveModel with whitespace = %q, want local/model", got)
	}
	if got := ResolveModel(" ", "\t", "\n", ""); got != "" {
		t.Errorf("ResolveModel with blank candidates = %q, want empty", got)
	}
}

// EOF: "boundary_test.go"
