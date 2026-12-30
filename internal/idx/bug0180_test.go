// File: "bug0180_test.go"
package idx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBUG0180FullRebuildJournalBound rebuilds in place a store whose database
// fits the limit while its rollback journal does not fit the headroom.
func TestBUG0180FullRebuildJournalBound(t *testing.T) {
	root := writeBUG0180Corpus(t)
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cache)
	if err != nil {
		t.Fatal(err)
	}
	oldLimit := storeMaxBytes
	t.Cleanup(func() { storeMaxBytes = oldLimit })
	// The database stays within the limit; the database plus a rollback journal
	// holding most of its pages does not.
	storeMaxBytes = info.Size() + info.Size()/8
	ix, err := Build(root)
	if err != nil {
		t.Fatalf("in-place full rebuild beside a journal beyond the headroom: %v", err)
	}
	if len(ix.Files) != 400 {
		t.Fatalf("rebuilt files = %d, want 400", len(ix.Files))
	}
	if err := storePostPublishCheck(cache); err != nil {
		t.Fatalf("store after rebuild: %v", err)
	}
	resp, err := Run(root, "sym", "Probe399_7", 10)
	if err != nil || resp.Count != 1 {
		t.Fatalf("query after rebuild: %+v, %v", resp, err)
	}
	if _, err := Load(root); err != nil {
		t.Fatalf("load after rebuild: %v", err)
	}
}

// TestBUG0180DatabaseOverLimitFails keeps the fail-closed bound on the database itself.
func TestBUG0180DatabaseOverLimitFails(t *testing.T) {
	root := writeBUG0180Corpus(t)
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cache)
	if err != nil {
		t.Fatal(err)
	}
	oldLimit := storeMaxBytes
	t.Cleanup(func() { storeMaxBytes = oldLimit })
	storeMaxBytes = info.Size() - 1
	if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("rebuild over the database limit = %v, want limit error", err)
	}
}

// TestBUG0180StoreSizeError covers the database and journal bounds separately.
func TestBUG0180StoreSizeError(t *testing.T) {
	oldLimit := storeMaxBytes
	t.Cleanup(func() { storeMaxBytes = oldLimit })
	storeMaxBytes = 1 << 20
	if err := storeSizeError(1<<20, 0); err != nil {
		t.Fatalf("database at limit: %v", err)
	}
	if err := storeSizeError(1<<20+1, 0); err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("database over limit = %v, want limit error", err)
	}
	// A rollback journal is bounded by the database it restores, not by the
	// headroom under the limit.
	const db = 900 << 10
	if err := storeSizeError(db, db+4096); err != nil {
		t.Fatalf("journal of a full rewrite: %v", err)
	}
	if err := storeSizeError(db, storeJournalBound(db)); err != nil {
		t.Fatalf("journal at the bound: %v", err)
	}
	if err := storeSizeError(db, storeJournalBound(db)+1); err == nil {
		t.Fatal("oversized journal accepted")
	}
	// A cold build writes the journal header before the database has a page.
	if err := storeSizeError(0, 1024); err != nil {
		t.Fatalf("journal header beside an empty database: %v", err)
	}
	if err := storeSizeError(0, storeJournalBound(0)+1); err == nil {
		t.Fatal("oversized journal beside an empty database accepted")
	}
}

// writeBUG0180Corpus writes enough Go files to span many database pages.
func writeBUG0180Corpus(t *testing.T) string {
	t.Helper()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if os.Getenv("WE_IDX_ANALYZERS_DIR") == "" {
		t.Setenv("WE_IDX_ANALYZERS_DIR", t.TempDir())
	}
	root := t.TempDir()
	for i := 0; i < 400; i++ {
		body := "package probe\n\n"
		for j := 0; j < 8; j++ {
			body += fmt.Sprintf("// Comment%d documents the next declaration.\nfunc Probe%d_%d() {}\n\n", j, i, j)
		}
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("p%03d.go", i)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// EOF: "bug0180_test.go"
