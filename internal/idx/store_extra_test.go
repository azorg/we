// File: "store_extra_test.go"

package idx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

// TestStoreValidationHelpers covers delta and path validation branches.
func TestStoreValidationHelpers(t *testing.T) {
	valid := storeFile{
		path: "a.go", revision: "rev", format: "go", kind: "go", lines: 3,
		symbols:  []storeSymbol{{name: "A", kind: "func", start: 1, end: 2}},
		sections: []snapshotSection{{"Title", 1, 1, 3}},
		imports:  []string{"fmt"},
	}
	if err := validateStoreFiles(nil, []storeFile{valid}); err != nil {
		t.Fatalf("valid delta rejected: %v", err)
	}
	for _, tc := range []struct {
		name    string
		removed []string
		changed []storeFile
	}{
		{"removed_dot", []string{"."}, nil},
		{"removed_abs", []string{"/abs"}, nil},
		{"removed_dup", []string{"a.go", "a.go"}, nil},
		{"changed_dup_removed", []string{"a.go"}, []storeFile{valid}},
		{"changed_dot", nil, []storeFile{{path: "."}}},
		{"empty_revision", nil, []storeFile{{path: "a.go", format: "go"}}},
		{"empty_format", nil, []storeFile{{path: "a.go", revision: "r"}}},
		{"negative_lines", nil, []storeFile{{path: "a.go", revision: "r", format: "go", lines: -1}}},
		{"symbol_name", nil, []storeFile{{path: "a.go", revision: "r", format: "go", lines: 3, symbols: []storeSymbol{{name: "", kind: "func", start: 1, end: 1}}}}},
		{"symbol_kind", nil, []storeFile{{path: "a.go", revision: "r", format: "go", lines: 3, symbols: []storeSymbol{{name: "A", kind: "", start: 1, end: 1}}}}},
		{"symbol_start", nil, []storeFile{{path: "a.go", revision: "r", format: "go", lines: 3, symbols: []storeSymbol{{name: "A", kind: "func", start: 0, end: 1}}}}},
		{"symbol_order", nil, []storeFile{{path: "a.go", revision: "r", format: "go", lines: 3, symbols: []storeSymbol{{name: "A", kind: "func", start: 2, end: 1}}}}},
		{"symbol_end", nil, []storeFile{{path: "a.go", revision: "r", format: "go", lines: 1, symbols: []storeSymbol{{name: "A", kind: "func", start: 1, end: 2}}}}},
		{"section_title", nil, []storeFile{{path: "a.md", revision: "r", format: "doc", lines: 2, sections: []snapshotSection{{"", 1, 1, 1}}}}},
		{"section_start", nil, []storeFile{{path: "a.md", revision: "r", format: "doc", lines: 2, sections: []snapshotSection{{"T", 1, 0, 1}}}}},
		{"section_order", nil, []storeFile{{path: "a.md", revision: "r", format: "doc", lines: 2, sections: []snapshotSection{{"T", 1, 2, 1}}}}},
		{"section_end", nil, []storeFile{{path: "a.md", revision: "r", format: "doc", lines: 1, sections: []snapshotSection{{"T", 1, 1, 2}}}}},
		{"empty_import", nil, []storeFile{{path: "a.go", revision: "r", format: "go", lines: 1, imports: []string{""}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateStoreFiles(tc.removed, tc.changed); err == nil {
				t.Fatalf("invalid delta accepted: %+v", tc)
			}
		})
	}
}

// TestStorePathAndEqualityHelpers covers small pure helpers.
func TestStorePathAndEqualityHelpers(t *testing.T) {
	for _, p := range []string{"", "/abs", "a/", "a//b", "a/../b", "a/./b", ".", ".."} {
		if fsValidPath(p) {
			t.Errorf("fsValidPath(%q) = true, want false", p)
		}
	}
	for _, p := range []string{"a", "a.go", "dir/a.go"} {
		if !fsValidPath(p) {
			t.Errorf("fsValidPath(%q) = false, want true", p)
		}
	}
	base := storeFile{
		path: "a.go", revision: "r", format: "go", kind: "go", pkg: "p", title: "T",
		size: 1, mtime: 2, lines: 3,
		symbols:  []storeSymbol{{name: "A", kind: "func", owner: "T", doc: "d", start: 1, end: 2}},
		sections: []snapshotSection{{"S", 1, 1, 3}},
		imports:  []string{"fmt"},
	}
	if !sameStoreFile(base, base) {
		t.Fatal("identical files differ")
	}
	mutations := []func(*storeFile){
		func(f *storeFile) { f.path = "b.go" },
		func(f *storeFile) { f.revision = "r2" },
		func(f *storeFile) { f.format = "doc" },
		func(f *storeFile) { f.pkg = "q" },
		func(f *storeFile) { f.kind = "doc" },
		func(f *storeFile) { f.title = "U" },
		func(f *storeFile) { f.size = 9 },
		func(f *storeFile) { f.mtime = 9 },
		func(f *storeFile) { f.lines = 9 },
		func(f *storeFile) { f.partial = true },
		func(f *storeFile) { f.symbols = nil },
		func(f *storeFile) { f.symbols[0].name = "B" },
		func(f *storeFile) { f.sections = nil },
		func(f *storeFile) { f.sections[0].title = "U" },
		func(f *storeFile) { f.imports = nil },
		func(f *storeFile) { f.imports[0] = "os" },
	}
	for i, mutate := range mutations {
		other := base
		other.symbols = slices.Clone(base.symbols)
		other.sections = slices.Clone(base.sections)
		other.imports = slices.Clone(base.imports)
		mutate(&other)
		if sameStoreFile(base, other) {
			t.Errorf("mutation %d considered equal", i)
		}
	}
	if got := declExtent(Decl{Line: 0, End: 0}, 0); got != [2]int{1, 1} {
		t.Errorf("declExtent zero = %v", got)
	}
	if got := declExtent(Decl{Line: 5, End: 2}, 3); got != [2]int{3, 3} {
		t.Errorf("declExtent clamp = %v", got)
	}
	if got := declExtent(Decl{Line: 2, End: 9}, 3); got != [2]int{2, 3} {
		t.Errorf("declExtent end clamp = %v", got)
	}
	if err := partialError("sym", nil); err != nil {
		t.Errorf("partialError(nil) = %v", err)
	}
	msg := partialError("export", []string{"a", "b", "c", "d"}).Error()
	if msg == "" || !slices.Contains([]string{"a", "b", "c"}, "a") {
		t.Errorf("partialError = %q", msg)
	}
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "main.go", "package x\n\nfunc X() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	if st := Stats(root); st.State != "fresh" {
		t.Fatalf("Stats = %+v", st)
	}
	//nolint:staticcheck // nil context tolerance is the behavior under test
	if _, err := ExportJSONContext(nil, root); err != nil {
		t.Fatalf("ExportJSONContext nil ctx: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ExportContext(ctx, root); err == nil {
		t.Fatal("canceled ExportContext succeeded")
	}
}

// TestStoreCorruptionHandling refuses partial or corrupted snapshots.
func TestStoreCorruptionAndHelperCoverage(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/corrupt\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package corrupt\n\nfunc Probe() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	abs := canonicalMust(t, root)
	h, err := openStoreHandle(abs, storeRead)
	if err != nil {
		t.Fatal(err)
	}
	if h.Path() != cache {
		t.Errorf("handle path = %q, want %q", h.Path(), cache)
	}
	if err := h.CleanupFailed(); err != nil {
		t.Errorf("CleanupFailed on existing store = %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Errorf("second Close = %v", err)
	}
	// Corrupt bytes keep the file policy valid but fail SQLite checks.
	if err := os.WriteFile(cache, []byte("not a sqlite database at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fresh, msg, err := Check(root); err != nil || fresh || msg == "" {
		t.Fatalf("Check corrupt = %v, %q, %v", fresh, msg, err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("Load corrupt succeeded")
	}
	if _, err := Run(root, "sym", "Probe", 10); err == nil {
		t.Fatal("Run corrupt succeeded")
	}
	if _, err := ExportJSON(root); err == nil {
		t.Fatal("ExportJSON corrupt succeeded")
	}
	if st := Inspect(root); st.State != "error" {
		t.Errorf("Inspect corrupt state = %q, want error", st.State)
	}
	// CleanupFailed removes a newly created empty database.
	freshRoot := t.TempDir()
	writeFile(t, freshRoot, "main.go", "package corrupt\n\nfunc Nope() {}\n")
	t.Setenv("WEIDX_CACHE", t.TempDir())
	freshAbs := canonicalMust(t, freshRoot)
	hw, err := openStoreHandle(freshAbs, storeWrite)
	if err != nil {
		t.Fatal(err)
	}
	if err := hw.CleanupFailed(); err != nil {
		t.Fatalf("CleanupFailed created: %v", err)
	}
	if err := hw.Close(); err != nil {
		t.Fatal(err)
	}
	freshCache, _ := CachePath(freshRoot)
	if _, err := os.Stat(freshCache); !os.IsNotExist(err) {
		t.Errorf("empty created database remains: %v", err)
	}
	// Reset publication preflight rejection and rollback.
	hw2, err := openStoreHandle(freshAbs, storeWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hw2.Close() }()
	meta := storeMetaCurrent(freshAbs, "", "", time.Now().UTC(), captureSourceAnalysis())
	meta.generation = 2
	if err := publishStoreReset(context.Background(), hw2, meta, nil, nil); err == nil {
		t.Fatal("reset with wrong generation accepted")
	}
	meta.generation = 1
	if err := publishStoreReset(context.Background(), hw2, meta, nil, nil); err == nil {
		t.Fatal("reset with nil verify accepted")
	}
	if err := publishStoreReset(context.Background(), hw2, meta, nil, func() error { return errors.New("verify rejected") }); err == nil {
		t.Fatal("reset with rejected verify accepted")
	}
	if err := publishStoreReset(context.Background(), hw2, meta, nil, func() error { return nil }); err != nil {
		t.Fatalf("reset publish: %v", err)
	}
	if err := hw2.CheckLimits(); err != nil {
		t.Fatalf("CheckLimits after reset: %v", err)
	}
}

// TestStoreFreshnessBranchMatrix covers freshness rejection branches.
func TestStoreFreshnessBranchMatrix(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/branches\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package branches\n\nfunc Probe() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	abs := canonicalMust(t, root)
	base, err := readStoreSnapshot(context.Background(), abs)
	if err != nil {
		t.Fatal(err)
	}
	if fresh, reason, err := verifyFreshness(context.Background(), abs, base); err != nil || !fresh || reason != "" {
		t.Fatalf("baseline freshness = %v, %q, %v", fresh, reason, err)
	}
	if fresh, _, err := verifyFreshness(context.Background(), abs, nil); err != nil || fresh {
		t.Fatalf("nil snapshot freshness = %v, %v", fresh, err)
	}
	tests := []struct {
		name   string
		mutate func(*storeSnapshot)
	}{
		{"root", func(s *storeSnapshot) { s.meta.root = "/other" }},
		{"schema", func(s *storeSnapshot) { s.meta.schemaVersion = 99 }},
		{"policy", func(s *storeSnapshot) { s.meta.policy = "old" }},
		{"analyzer", func(s *storeSnapshot) { s.meta.analyzerVersion = "old" }},
		{"formats", func(s *storeSnapshot) { s.meta.formats = "old" }},
		{"unpublished", func(s *storeSnapshot) { s.meta.generation = 0 }},
		{"head", func(s *storeSnapshot) { s.meta.head = "different" }},
		{"module", func(s *storeSnapshot) { s.meta.module = "different" }},
		{"file_set", func(s *storeSnapshot) { s.files = append(s.files, storeFile{path: "x.go"}) }},
		{"file_content", func(s *storeSnapshot) { s.files[0].revision = "different" }},
		{"file_size", func(s *storeSnapshot) { s.files[0].size++ }},
		{"file_mtime", func(s *storeSnapshot) { s.files[0].mtime++ }},
		{"file_format", func(s *storeSnapshot) { s.files[0].format = "other" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clone := *base
			clone.files = slices.Clone(base.files)
			tc.mutate(&clone)
			fresh, reason, err := verifyFreshness(context.Background(), abs, &clone)
			if err != nil || fresh || reason == "" {
				t.Fatalf("mutation %s: fresh=%v reason=%q err=%v", tc.name, fresh, reason, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := verifyFreshness(ctx, abs, base); err == nil {
		t.Fatal("canceled freshness check succeeded")
	}
	// Missing metadata table and missing store states are reported without error.
	conn := openStoreDebug(t, root, sqlite.OpenReadWrite)
	if err := sqlitex.Execute(conn, "DELETE FROM meta", nil); err != nil {
		t.Fatal(err)
	}
	if fresh, msg, err := Check(root); err != nil || fresh || !strings.Contains(msg, "invalid") {
		t.Fatalf("Check without meta = %v, %q, %v", fresh, msg, err)
	}
	if st := Inspect(root); st.State != "error" {
		t.Errorf("Inspect without meta = %+v", st)
	}
}

// TestStoreSmallBranches covers utility error branches.
func TestStoreSmallBranches(t *testing.T) {
	if classifySourceWith("a.xyz", "", captureSourceAnalysis().classify) != "" {
		t.Error("unknown format not empty")
	}
	if normalizeStoreErr(nil) != nil {
		t.Error("normalizeStoreErr(nil) != nil")
	}
	plain := errors.New("plain")
	if normalizeStoreErr(plain) != plain {
		t.Error("normalizeStoreErr changed plain error")
	}
	if isStoreBusy(plain) {
		t.Error("isStoreBusy(plain) = true")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := storeLoadFreshIndex(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled storeLoadFreshIndex = %v", err)
	}
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WEIDX_CACHE", blocker)
	root := t.TempDir()
	writeFile(t, root, "main.go", "package x\n\nfunc X() {}\n")
	if _, err := Build(root); err == nil {
		t.Fatal("Build with blocked cache succeeded")
	}
	if _, err := ExportContext(context.Background(), root); err == nil {
		t.Fatal("Export with blocked cache succeeded")
	}
	t.Setenv("WEIDX_CACHE", t.TempDir())
	snap := &storeSnapshot{meta: storeMeta{root: "/r", module: "m", head: "h"}, files: []storeFile{
		{path: "a.go", format: "go", kind: "go", lines: 1, symbols: []storeSymbol{{name: "A", kind: "func", start: 1, end: 1}}},
		{path: "b.rs", format: "rust", kind: "go", lines: 1, symbols: []storeSymbol{{name: "B", kind: "func", start: 1, end: 1}}},
	}}
	projection := exportProjection(snap)
	if len(projection.Decls) != 1 || projection.Decls[0].Name != "A" {
		t.Fatalf("export projection did not filter non-legacy format: %+v", projection.Decls)
	}
	cache := filepath.Join(t.TempDir(), "index.db")
	if err := os.WriteFile(cache, []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storePostPublishCheck(cache); err != nil {
		t.Fatalf("clean post publish check: %v", err)
	}
	if err := os.WriteFile(cache+"-journal", []byte("j"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storePostPublishCheck(cache); err == nil {
		t.Fatal("leftover journal accepted")
	}
	if err := os.Remove(cache + "-journal"); err != nil {
		t.Fatal(err)
	}
	oldLimit := storeMaxBytes
	defer func() { storeMaxBytes = oldLimit }()
	storeMaxBytes = 1
	if err := storePostPublishCheck(cache); err == nil {
		t.Fatal("over-limit store accepted")
	}
}

// TestStoreCorruptRows rejects inconsistent persisted rows.
func TestStoreCorruptRows(t *testing.T) {
	makeRoot := func(t *testing.T) string {
		t.Helper()
		root := t.TempDir()
		t.Setenv("WEIDX_CACHE", t.TempDir())
		writeFile(t, root, "main.go", "package x\n\nfunc X() {}\n")
		writeFile(t, root, "guide.md", "# Title\n\n## Section\n")
		if _, err := Build(root); err != nil {
			t.Fatal(err)
		}
		return root
	}
	for _, tc := range []struct {
		name string
		sql  string
	}{
		{"orphan_symbol", `INSERT INTO symbols(path, ordinal, name, kind, owner, start_line, end_line, doc) VALUES ('missing.go', 0, 'X', 'func', '', 1, 1, '')`},
		{"symbol_out_of_range", `UPDATE symbols SET end_line = 99`},
		{"orphan_section", `INSERT INTO sections(path, ordinal, title, level, start_line, end_line) VALUES ('missing.md', 0, 'T', 1, 1, 1)`},
		{"section_out_of_range", `UPDATE sections SET end_line = 99 WHERE path IN (SELECT path FROM files)`},
		{"orphan_import", `INSERT INTO imports(path, ordinal, name) VALUES ('missing.go', 0, 'fmt')`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := makeRoot(t)
			conn := openStoreDebug(t, root, sqlite.OpenReadWrite)
			if err := sqlitex.Execute(conn, tc.sql, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(root); err == nil {
				t.Fatalf("Load accepted corrupt rows (%s)", tc.name)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := recoverStoreSnapshot(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled recoverStoreSnapshot = %v", err)
	}
}

// EOF: "store_extra_test.go"
