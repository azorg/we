// File: "redaction_templates_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactionTemplatesSettingsFileWriteAndOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	path := filepath.Join(dir, "redaction-templates.yaml")

	code, out, errOut := runMainWithIO(t, "", "redaction", "templates", "--write")
	if code != 0 || !strings.Contains(out, "redaction templates written") || !strings.Contains(out, path) {
		t.Fatalf("templates --write: code=%d out=%q err=%q", code, out, errOut)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "version: 1") {
		t.Fatalf("templates file missing/empty: %v %q", err, data)
	}
	// Existing file is protected unless --force is given.
	code, _, errOut = runMainWithIO(t, "", "redaction", "templates", "--write")
	if code == 0 || !strings.Contains(errOut, "already exists") {
		t.Fatalf("second --write must fail closed: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "templates", "--write", "--force")
	if code != 0 || !strings.Contains(out, "redaction templates written") {
		t.Fatalf("--force write: code=%d out=%q err=%q", code, out, errOut)
	}

	// The settings file replaces the embedded baseline: an edited file with
	// only one custom template stops masking email and masks the custom tag.
	custom := "version: 1\ntemplates:\n  - id: custom\n    kind: CUSTOM\n    pattern: 'TAG-([0-9]{4})'\n    capture: 1\n    replace:\n      kind: digits\n"
	if err := os.WriteFile(path, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com TAG-1234")
	if code != 0 || !strings.Contains(out, "alice@example.com") || strings.Contains(out, "1234") {
		t.Fatalf("settings file must replace embedded: code=%d out=%q err=%q", code, out, errOut)
	}
	// Removing the settings file restores the embedded baseline.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com")
	if code != 0 || strings.Contains(out, "alice@example.com") {
		t.Fatalf("embedded baseline not restored: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "redaction_templates_test.go"
