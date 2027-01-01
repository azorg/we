// File: "ext_index_copy_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copyExtensionDir copies the manifest, the entry script and every Lua module
// of one repository extension into dst, skipping test and documentation files.
// Multi-file Lua extensions resolve modules through the sandboxed require, so
// fixtures must carry the whole module set (SPEC REQ-EXT-075).
func copyExtensionDir(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read extension %s: %v", src, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		switch {
		case name == "manifest.yaml" || name == "manifest.json":
		case strings.HasSuffix(name, ".lua") && !strings.HasSuffix(name, "_test.lua"):
		default:
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatalf("read extension %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// EOF: "ext_index_copy_test.go"
