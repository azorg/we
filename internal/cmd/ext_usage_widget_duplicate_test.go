// File: "ext_usage_widget_duplicate_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBundledExtensionsNoUsageCostWidget guards BUG 0102: the built-in TUI
// footer already shows session tokens and cost, so bundled Lua extensions must
// not duplicate those metrics in a widget above the editor.
func TestBundledExtensionsNoUsageCostWidget(t *testing.T) {
	if _, err := os.Stat(filepath.Join("..", "..", "extensions", "usage-status")); !os.IsNotExist(err) {
		t.Fatalf("extensions/usage-status must stay removed (duplicated footer usage/cost): %v", err)
	}
	paths, err := filepath.Glob(filepath.Join("..", "..", "extensions", "*", "main.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no bundled extensions found")
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(text, "setWidget") {
			continue
		}
		for _, label := range []string{`"Usage: `, `"Cost: `, `"Energy: `} {
			if strings.Contains(text, label) {
				t.Errorf("%s: widget duplicates footer metrics (%s)", path, label)
			}
		}
	}
}

// EOF: "ext_usage_widget_duplicate_test.go"
