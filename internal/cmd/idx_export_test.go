// File: "idx_export_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idx"
)

// TestMain_IdxExport writes a v2-compatible snapshot and refuses partial input.
func TestMain_IdxExport(t *testing.T) {
	root := writeCmdIdxFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if code, out, errOut := runMainWithIO(t, "", "idx", "build", "--root", root); code != 0 || errOut != "" {
		t.Fatalf("build: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "idx", "export", "--root", root)
	if code != 0 || errOut != "" {
		t.Fatalf("export: code=%d out=%q err=%q", code, out, errOut)
	}
	var exported idx.Index
	if err := json.Unmarshal([]byte(out), &exported); err != nil {
		t.Fatalf("export JSON: %v out=%q", err, out)
	}
	if exported.SchemaVersion != idx.SchemaVersion || exported.Root == "" || len(exported.Decls) == 0 || len(exported.Docs) == 0 {
		t.Fatalf("exported index = %+v", exported)
	}
	if !strings.Contains(out, `"schema-version": 2`) && !strings.Contains(out, `"schema-version":2`) {
		t.Errorf("export missing schema-version 2: %s", out)
	}
	// Secret-like doc values are masked in the export.
	if strings.Contains(out, "orlscmhabzoewwnp") {
		t.Errorf("export leaked secret: %s", out)
	}
	// Export must be atomic on partial input: no stdout JSON.
	if err := os.WriteFile(filepath.Join(root, "broken.go"), []byte("package cmdfixture\n\nfunc Broken() {\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "export", "--root", root)
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "we idx export: ") || !strings.Contains(errOut, "partial") {
		t.Fatalf("partial export: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "sym", "Helper", "--root", root)
	if code != 1 || out != "" || !strings.Contains(errOut, "partial") {
		t.Fatalf("partial sym: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "refs", "Broken", "--root", root)
	if code != 0 || !strings.Contains(out, "broken.go:3") {
		t.Fatalf("partial refs: code=%d out=%q err=%q", code, out, errOut)
	}
	// Usage errors exit 2.
	code, _, errOut = runMainWithIO(t, "", "idx", "export", "--bad")
	if code != 2 || !strings.Contains(errOut, "flag provided but not defined") {
		t.Errorf("bad flag: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "idx", "export", "--root", root, "extra")
	if code != 2 || !strings.Contains(errOut, "unexpected argument") {
		t.Errorf("extra arg: code=%d err=%q", code, errOut)
	}
	// Help mentions export.
	code, out, errOut = runMainWithIO(t, "", "idx", "--help")
	if code != 0 || errOut != "" || !strings.Contains(out, "export") {
		t.Errorf("help: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "idx_export_test.go"
