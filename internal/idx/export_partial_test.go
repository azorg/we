// File: "export_partial_test.go"

package idx

import (
	"bytes"
	"strings"
	"testing"
)

// TestStoreExportProjectionPartial verifies that a partial non-projection
// language file does not block the v2 export while structural queries still
// refuse partial input, and that a partial Go file still blocks export.
func TestStoreExportProjectionPartial(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/exportpartial\n\ngo 1.27.0\n")
	writeFile(t, root, "good.go", "package exportpartial\n\nfunc Good() {}\n")
	writeFile(t, root, "guide.md", "# Guide\n")
	writeFile(t, root, "broken.c", "int broken(void) {\n")
	if _, err := Build(root); err != nil {
		t.Fatalf("Build with partial C: %v", err)
	}
	raw, err := ExportJSON(root)
	if err != nil {
		t.Fatalf("ExportJSON with partial C: %v", err)
	}
	if !bytes.Contains(raw, []byte("good.go")) || bytes.Contains(raw, []byte("broken.c")) {
		t.Fatalf("export projection = %s, want good.go only", raw)
	}
	if _, err := Run(root, "sym", "Good", 10); err == nil || !strings.Contains(err.Error(), "partial") {
		t.Fatalf("sym with partial C: got %v, want partial refusal", err)
	}
	writeFile(t, root, "broken.go", "package exportpartial\n\nfunc Broken() {\n")
	if _, err := Build(root); err != nil {
		t.Fatalf("Build with partial Go: %v", err)
	}
	if _, err := ExportJSON(root); err == nil || !strings.Contains(err.Error(), "partial") {
		t.Fatalf("ExportJSON with partial Go: got %v, want partial refusal", err)
	}
}

// EOF: "export_partial_test.go"
