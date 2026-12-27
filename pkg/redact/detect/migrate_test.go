// File: "migrate_test.go"

package detect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyLibraryAliasesLoadAndMigrateFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.yaml")
	body := `# custom library
version: 1
name: user
templates:
  - id: email
    kind: EMAIL
    pattern: "[a-z]+@[a-z]+"
    validate_full: true
    ignore_case: true
    context:
      before_any: ["mail"]
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	lib, err := LoadFile(path)
	if err != nil || len(lib.Templates) != 1 || !lib.Templates[0].ValidateFull || !lib.Templates[0].IgnoreCase ||
		lib.Templates[0].Context == nil || len(lib.Templates[0].Context.BeforeAny) != 1 {
		t.Fatalf("legacy library = %+v err=%v", lib, err)
	}
	changed, err := MigrateLegacyYAMLFile(path)
	if err != nil || !changed {
		t.Fatalf("MigrateLegacyYAMLFile = %v, %v", changed, err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	for _, old := range []string{"validate_full", "ignore_case", "before_any"} {
		if strings.Contains(text, old) {
			t.Errorf("migrated redaction library still has %q:\n%s", old, text)
		}
	}
	if !strings.Contains(text, "validate-full: true") || !strings.Contains(text, "ignore-case: true") || !strings.Contains(text, "before-any: [\"mail\"]") || !strings.Contains(text, "# custom library") {
		t.Errorf("migrated redaction library = %q", text)
	}
}

// EOF: "migrate_test.go"
