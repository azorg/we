// File: "project_cache_test.go"

package perm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeProjectFile creates a project-local .we/permissions.yaml with the given
// number of deny rules and returns its path.
func writeProjectFile(t *testing.T, ws string, rules int) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(ws, ".we"), 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("rules:\n")
	for i := 0; i < rules; i++ {
		fmt.Fprintf(&b, "- tool: bash\n  resource: \"rm %d\"\n  effect: deny\n", i)
	}
	path := filepath.Join(ws, ".we", DefaultPermissionsFile)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestProjectLocalCacheAvoidsReparse verifies that repeated decisions do not
// re-read and re-parse the project-local permissions file on every call.
func TestProjectLocalCacheAvoidsReparse(t *testing.T) {
	ws := t.TempDir()
	writeProjectFile(t, ws, 200)
	svc, err := NewService(t.TempDir(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if effect, _, ok := svc.Decide("bash", "rm 1"); !ok || effect != Deny {
		t.Fatalf("first decision = %q, ok=%v, want deny", effect, ok)
	}
	allocs := testing.AllocsPerRun(10, func() {
		if rules := svc.loadProjectLocal(); len(rules) != 200 {
			t.Fatalf("cached project-local rules = %d, want 200", len(rules))
		}
	})
	if allocs > 50 {
		t.Fatalf("project-local permission lookup allocates %.0f objects per call, want <=50 (file is reparsed)", allocs)
	}
}

// TestProjectLocalCacheInvalidation verifies that an external change of the
// project-local file, including a same-size edit, is observed after mtime
// changes, and that deny/ask rules still narrow while allow stays ignored.
func TestProjectLocalCacheInvalidation(t *testing.T) {
	ws := t.TempDir()
	path := writeProjectFile(t, ws, 2)
	svc, err := NewService(t.TempDir(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if effect, _, ok := svc.Decide("bash", "rm 0"); !ok || effect != Deny {
		t.Fatalf("initial decision = %q, ok=%v, want deny", effect, ok)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Same-size edit: the first rule's resource changes from "rm 0" to "rm 9".
	changed := strings.Replace(string(data), `resource: "rm 0"`, `resource: "rm 9"`, 1)
	if changed == string(data) || len(changed) != len(data) {
		t.Fatalf("project file did not contain the expected rule:\n%s", data)
	}
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := svc.Decide("bash", "rm 0"); ok {
		t.Fatal("cached decision ignored an external same-size project-file change")
	}
	if effect, _, ok := svc.Decide("bash", "rm 9"); !ok || effect != Deny {
		t.Fatalf("decision after external same-size change = %q, ok=%v, want deny", effect, ok)
	}
	addAllow := fmt.Appendf(nil, "%s- tool: read\n  resource: \"**\"\n  effect: allow\n", data)
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(path, addAllow, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := svc.Decide("read", "notes.txt"); ok {
		t.Fatal("allow rule from project file was not ignored")
	}
}

// EOF: "project_cache_test.go"
