// File: "main_test.go"

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idx"
)

// writeMapFixture creates a minimal Go+Markdown workspace for map checks.
func writeMapFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":            "module example.com/mapfixture\n\ngo 1.27.0\n",
		"main.go":           "package main\n\n// main runs the program.\nfunc main() {}\n",
		"docs/guide.md":     "# Guide Title\n\nBody.\n",
		"docs/reference.md": "# Reference\n\nMore body.\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestCheckMapsFlow verifies missing, fresh and drifted map states.
func TestCheckMapsFlow(t *testing.T) {
	root := writeMapFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	drift, err := check(root)
	if err != nil {
		t.Fatalf("check on fresh workspace: %v", err)
	}
	if len(drift) != 3 {
		t.Fatalf("fresh workspace drift = %v, want 3 missing maps", drift)
	}
	ind, err := idx.Build(root)
	if err != nil {
		t.Fatalf("idx.Build: %v", err)
	}
	if err := idx.WriteMaps(ind.Root, ind); err != nil {
		t.Fatalf("idx.WriteMaps: %v", err)
	}
	if drift, err = check(root); err != nil || len(drift) != 0 {
		t.Fatalf("after make index: drift = %v err=%v, want none", drift, err)
	}
	// A new document must drift DOCS.txt.
	guide := filepath.Join(root, "docs", "extra.md")
	if err := os.WriteFile(guide, []byte("# Extra\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err = check(root)
	if err != nil {
		t.Fatalf("check after add: %v", err)
	}
	if len(drift) != 1 || !strings.Contains(drift[0], "DOCS.txt") {
		t.Fatalf("after adding a doc drift = %v, want DOCS.txt only", drift)
	}
}

// EOF: "main_test.go"
