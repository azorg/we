// File: "theme_migrate_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeLegacyKeysLoadAndMigrate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.yaml")
	body := "# custom theme\nname: custom\nheader: \"38;5;39;1\"\nuserMessageText: \"38;5;39;1\"\nuserMessageBg: \"48;5;236\"\nmdHeading: \"38;5;75;1\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	th, ok := parseThemeFile(path, "custom")
	if !ok || th.UserMessageText != "38;5;39;1" || th.UserMessageBg != "48;5;236" || th.MDHeading != "38;5;75;1" {
		t.Fatalf("legacy theme = %+v ok=%v", th, ok)
	}
	changed, err := MigrateThemeFile(path)
	if err != nil || !changed {
		t.Fatalf("MigrateThemeFile = %v, %v", changed, err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	for _, old := range []string{"userMessageText", "userMessageBg", "mdHeading"} {
		if strings.Contains(text, old) {
			t.Errorf("migrated theme still has %q:\n%s", old, text)
		}
	}
	if !strings.Contains(text, "user-message-text:") || !strings.Contains(text, "md-heading:") || !strings.Contains(text, "# custom theme") {
		t.Errorf("migrated theme = %q", text)
	}
	th, ok = parseThemeFile(path, "custom")
	if !ok || th.UserMessageText != "38;5;39;1" || th.MDHeading != "38;5;75;1" {
		t.Fatalf("canonical theme = %+v ok=%v", th, ok)
	}
}

// EOF: "theme_migrate_test.go"
