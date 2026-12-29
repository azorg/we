// File: "helper_branches_test.go"

package idx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIndexHelperBranches covers small legacy and utility branches used by
// the compatibility helpers.
func TestIndexHelperBranches(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/helpers\n\ngo 1.27.0\n")
	nested := filepath.Join(root, "pkg", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := FindRoot(nested); err != nil || got != root {
		t.Fatalf("FindRoot(nested) = %q, %v; want %q", got, err, root)
	}
	if got, err := FindRoot(""); err != nil || !filepath.IsAbs(got) {
		t.Fatalf("FindRoot empty = %q, %v; want absolute cwd", got, err)
	}
	outside := t.TempDir()
	if got, err := FindRoot(outside); err != nil || got != outside {
		t.Fatalf("FindRoot(outside) = %q, %v; want %q", got, err, outside)
	}

	cur := map[string]FileMeta{"a.go": {Path: "a.go", Size: 1, ModTime: 2}}
	if !sameSnapshot(cur, []FileMeta{{Path: "a.go", Size: 1, ModTime: 2}}) {
		t.Fatal("sameSnapshot equal snapshots differ")
	}
	for _, files := range [][]FileMeta{
		{},
		{{Path: "b.go", Size: 1, ModTime: 2}},
		{{Path: "a.go", Size: 3, ModTime: 2}},
		{{Path: "a.go", Size: 1, ModTime: 3}},
	} {
		if sameSnapshot(cur, files) {
			t.Fatalf("sameSnapshot accepted %+v", files)
		}
	}

	abs, err := canonicalRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	built, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if !idxFresh(context.Background(), abs, built) {
		t.Fatal("idxFresh rejected a fresh index")
	}
	if idxFresh(context.Background(), abs, nil) ||
		idxFresh(context.Background(), abs, &Index{SchemaVersion: 99, Root: abs}) ||
		idxFresh(context.Background(), abs, &Index{SchemaVersion: SchemaVersion, Root: "/other"}) {
		t.Fatal("idxFresh accepted an invalid index")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if idxFresh(ctx, abs, built) {
		t.Fatal("idxFresh accepted a canceled context")
	}
	if got := FormatMCPError(-32602, "bad params"); got != "-32602 bad params" {
		t.Fatalf("FormatMCPError = %q", got)
	}
	for _, tc := range []struct{ pkg, module, want string }{
		{"example.com/m/pkg", "example.com/m", "pkg"},
		{"example.com/m", "example.com/m", "."},
		{"other/pkg", "example.com/m", "other/pkg"},
		{"", "", "."},
		{"pkg", "", "pkg"},
	} {
		if got := shortPackage(tc.pkg, tc.module); got != tc.want {
			t.Errorf("shortPackage(%q, %q) = %q; want %q", tc.pkg, tc.module, got, tc.want)
		}
	}
	if got, err := LegacyCachePath(root); err != nil || !strings.HasSuffix(got, ".json") {
		t.Fatalf("LegacyCachePath = %q, %v; want .json path", got, err)
	}
}

// EOF: "helper_branches_test.go"
