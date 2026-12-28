// File: "freshness_acceptance_test.go"

//go:build idx_storage_acceptance

package idx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStorageFreshnessSameSizeAndMtime(t *testing.T) {
	for _, fixture := range []struct{ name, path, action, source string }{
		{"go", "a.go", "sym", "package demo\nfunc Probe() {}\n"},
		{"markdown", "a.md", "docs", "# Probe\n"},
	} {
		for _, mode := range []string{"rewrite", "replace"} {
			t.Run(fixture.name+"/"+mode, func(t *testing.T) {
				root := t.TempDir()
				t.Setenv("WEIDX_CACHE", t.TempDir())
				path := filepath.Join(root, fixture.path)
				if err := os.WriteFile(path, []byte(fixture.source), 0600); err != nil {
					t.Fatal(err)
				}
				stamp := time.Unix(1_700_000_000, 123_456_700)
				if err := os.Chtimes(path, stamp, stamp); err != nil {
					t.Fatal(err)
				}
				initial := freshnessHits(t, root, fixture.action, "Probe")
				if len(initial) != 1 || initial[0].Path != fixture.path || !freshnessCheck(t, root) {
					t.Fatalf("initial query did not seed a fresh snapshot for %s: %+v", fixture.path, initial)
				}

				rewriteWithRestoredMtime(t, path, fixture.source, mode == "replace")
				for attempt := 1; attempt <= 2; attempt++ {
					if freshnessCheck(t, root) {
						t.Errorf("Check #%d reported fresh after the edit; want stale without refreshing", attempt)
					}
				}
				// The first ordinary query must refresh, without an explicit Build.
				warmNew := freshnessHits(t, root, fixture.action, "Other")
				if !freshnessCheck(t, root) {
					t.Error("Check reported stale after the first query; want fresh")
				}
				warmOld := freshnessHits(t, root, fixture.action, "Probe")

				// Build the reference snapshot from scratch without touching the warm cache.
				t.Setenv("WEIDX_CACHE", t.TempDir())
				if _, err := Build(root); err != nil {
					t.Fatal(err)
				}
				cleanNew := freshnessHits(t, root, fixture.action, "Other")
				cleanOld := freshnessHits(t, root, fixture.action, "Probe")
				if len(cleanNew) != 1 || cleanNew[0].Path != fixture.path || len(cleanOld) != 0 {
					t.Fatalf("invalid clean-build reference: Other=%+v Probe=%+v", cleanNew, cleanOld)
				}
				if !slices.Equal(warmNew, cleanNew) || !slices.Equal(warmOld, cleanOld) {
					t.Errorf("ordinary query disagrees with clean build: got Other=%+v Probe=%+v; want Other=%+v Probe=%+v", warmNew, warmOld, cleanNew, cleanOld)
				}
			})
		}
	}
}

func rewriteWithRestoredMtime(t *testing.T, path, original string, replace bool) {
	t.Helper()
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(original, "Probe", "Other", 1)
	if updated == original || len(updated) != len(original) {
		t.Fatal("fixture edit must change bytes without changing length")
	}
	target := path
	if replace {
		target += ".stage"
	}
	if err := os.WriteFile(target, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(target, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	if replace {
		if err := os.Rename(target, path); err != nil {
			t.Fatal(err)
		}
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("fixture metadata changed: size %d -> %d, mtime %v -> %v", before.Size(), after.Size(), before.ModTime(), after.ModTime())
	}
}

func freshnessCheck(t *testing.T, root string) bool {
	t.Helper()
	fresh, _, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	return fresh
}

func freshnessHits(t *testing.T, root, action, query string) []Hit {
	t.Helper()
	response, err := Run(root, action, query, DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	return response.Hits
}

// EOF: "freshness_acceptance_test.go"
