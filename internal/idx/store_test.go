// File: "store_test.go"

package idx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

// openStoreDebug opens the store database directly for assertions.
func openStoreDebug(t *testing.T, root string, flags sqlite.OpenFlags) *sqlite.Conn {
	t.Helper()
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := sqlite.OpenConn(cache, flags)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return conn
}

// queryStoreText returns one text result from the store database.
func queryStoreText(t *testing.T, conn *sqlite.Conn, sql string, args ...any) string {
	t.Helper()
	got := ""
	err := sqlitex.Execute(conn, sql, &sqlitex.ExecOptions{Args: args, ResultFunc: func(stmt *sqlite.Stmt) error {
		got = stmt.ColumnText(0)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestStoreFilesAndMetadata verifies the SQLite files, modes, schema metadata
// and absence of source text in the store.
func TestStoreFilesAndMetadata(t *testing.T) {
	t.Setenv("WE_IDX_ANALYZERS_DIR", t.TempDir())
	root := writeFixture(t)
	cacheBase := t.TempDir()
	t.Setenv("WEIDX_CACHE", cacheBase)
	index, err := Build(root)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if index.SchemaVersion != SchemaVersion {
		t.Errorf("schema = %d, want %d", index.SchemaVersion, SchemaVersion)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cache, ".db") {
		t.Errorf("store path = %q, want .db", cache)
	}
	info, err := os.Lstat(cache)
	if err != nil {
		t.Fatalf("stat store: %v", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Errorf("store file mode = %v, want regular 0600", info.Mode())
	}
	dirInfo, err := os.Lstat(filepath.Dir(cache))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Errorf("store dir mode = %o, want 0700", dirInfo.Mode().Perm())
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(cache + suffix); !os.IsNotExist(err) {
			t.Errorf("sidecar %s left behind: %v", suffix, err)
		}
	}
	legacy, err := LegacyCachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("legacy v2 cache unexpectedly created: %v", err)
	}
	conn := openStoreDebug(t, root, sqlite.OpenReadOnly)
	if got := queryStoreText(t, conn, `SELECT schema_version FROM meta WHERE id = 1`); got != "1" {
		t.Errorf("schema_version = %q, want 1", got)
	}
	if got := queryStoreText(t, conn, `SELECT generation FROM meta WHERE id = 1`); got != "1" {
		t.Errorf("generation = %q, want 1", got)
	}
	canonical, _ := canonicalRoot(root)
	if got := queryStoreText(t, conn, `SELECT root FROM meta WHERE id = 1`); got != canonical {
		t.Errorf("meta.root = %q, want %q", got, canonical)
	}
	if got := queryStoreText(t, conn, `SELECT policy FROM meta WHERE id = 1`); got != storePolicyVersion {
		t.Errorf("meta.policy = %q, want %q", got, storePolicyVersion)
	}
	if got := queryStoreText(t, conn, `SELECT analyzer_version FROM meta WHERE id = 1`); got != storeAnalyzerVersion {
		t.Errorf("meta.analyzer_version = %q, want %q", got, storeAnalyzerVersion)
	}
	if got := queryStoreText(t, conn, `SELECT formats FROM meta WHERE id = 1`); got != storeFormats {
		t.Errorf("meta.formats = %q, want %q", got, storeFormats)
	}
	// Raw source statements are not stored, only names/ranges/doc lines.
	raw, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`return strings.TrimSpace(v)`)) {
		t.Error("store contains raw source text")
	}
	fresh, msg, err := Check(root)
	if err != nil || !fresh || !strings.HasPrefix(msg, "index ok") {
		t.Fatalf("Check = %v, %q, %v", fresh, msg, err)
	}
	st := Inspect(root)
	if st.State != "fresh" || st.SchemaVersion != SchemaVersion || st.StorageSchema != StorageSchemaVersion || st.CacheBytes <= 0 {
		t.Errorf("Inspect = %+v", st)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Built.Equal(index.Built) || !slices.Equal(loaded.Decls, index.Decls) || !slices.Equal(loaded.Docs, index.Docs) {
		t.Errorf("Load differs from Build")
	}
}

// TestStoreRootIsolation keeps snapshots of different roots isolated.
func TestStoreRootIsolation(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, rootA, "a.go", "package demo\n\nfunc OnlyA() {}\n")
	writeFile(t, rootB, "b.go", "package demo\n\nfunc OnlyB() {}\n")
	if _, err := Build(rootA); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(rootB); err != nil {
		t.Fatal(err)
	}
	pathA, err := CachePath(rootA)
	if err != nil {
		t.Fatal(err)
	}
	pathB, err := CachePath(rootB)
	if err != nil {
		t.Fatal(err)
	}
	if pathA == pathB {
		t.Fatal("different roots share one store path")
	}
	// Copy A's database over B's path: B must never expose A's records.
	rawA, err := os.ReadFile(pathA)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, rawA, 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, _, err := Check(rootB); err != nil || ok {
		t.Fatalf("Check after copy = %v, %v; want stale/invalid", ok, err)
	}
	resp, err := Run(rootB, "sym", "OnlyA", 10)
	if err != nil || resp.Count != 0 {
		t.Fatalf("root B leaked root A records: %+v, %v", resp, err)
	}
	resp, err = Run(rootB, "sym", "OnlyB", 10)
	if err != nil || resp.Count != 1 {
		t.Fatalf("root B rebuild = %+v, %v", resp, err)
	}
}

// TestStoreFreshnessOperations covers create, modify, rename and delete parity.
func TestStoreFreshnessOperations(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/fresh\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package fresh\n\nfunc Alpha() {}\n")
	writeFile(t, root, "guide.md", "# Alpha Guide\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	checkFresh := func(want bool) {
		t.Helper()
		fresh, msg, err := Check(root)
		if err != nil || fresh != want {
			t.Fatalf("Check = %v, %q, %v; want %v", fresh, msg, err, want)
		}
	}

	// Create.
	writeFile(t, root, "extra.go", "package fresh\n\n// Beta docs.\nfunc Beta() {}\n")
	checkFresh(false)
	resp, err := Run(root, "sym", "Beta", 10)
	if err != nil || resp.Count != 1 || !strings.Contains(resp.Text(), "extra.go:4") {
		t.Fatalf("create: %+v, %v", resp, err)
	}
	checkFresh(true)

	// Modify.
	writeFile(t, root, "extra.go", "package fresh\n\n// Gamma docs.\nfunc Gamma() {}\n")
	checkFresh(false)
	if resp, err = Run(root, "sym", "Beta", 10); err != nil || resp.Count != 0 {
		t.Fatalf("old symbol after modify: %+v, %v", resp, err)
	}
	if resp, err = Run(root, "sym", "Gamma", 10); err != nil || resp.Count != 1 {
		t.Fatalf("new symbol after modify: %+v, %v", resp, err)
	}
	checkFresh(true)

	// Rename.
	if err := os.Rename(filepath.Join(root, "extra.go"), filepath.Join(root, "renamed.go")); err != nil {
		t.Fatal(err)
	}
	checkFresh(false)
	resp, err = Run(root, "sym", "Gamma", 10)
	if err != nil || resp.Count != 1 || !strings.Contains(resp.Text(), "renamed.go:") {
		t.Fatalf("rename: %+v, %v", resp, err)
	}

	// Delete.
	if err := os.Remove(filepath.Join(root, "renamed.go")); err != nil {
		t.Fatal(err)
	}
	checkFresh(false)
	if resp, err = Run(root, "sym", "Gamma", 10); err != nil || resp.Count != 0 {
		t.Fatalf("delete: %+v, %v", resp, err)
	}
	// Every action works after refresh.
	for _, action := range []string{"search", "sym", "refs", "file", "map", "docs", "stats"} {
		query := "Alpha"
		if action == "map" || action == "docs" || action == "stats" {
			query = ""
		}
		if _, err := Run(root, action, query, 20); err != nil {
			t.Errorf("action %s after refresh: %v", action, err)
		}
	}
}

// TestStoreMetadataChanges invalidates stale snapshots on HEAD, policy,
// analyzer version, format set and schema changes.
func TestStoreMetadataChanges(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/meta\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package meta\n\nfunc Probe() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	mutate := func(sql string) {
		t.Helper()
		conn := openStoreDebug(t, root, sqlite.OpenReadWrite)
		if err := sqlitex.Execute(conn, sql, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, sql string
	}{
		{"policy", "UPDATE meta SET policy = 'other'"},
		{"analyzer", "UPDATE meta SET analyzer_version = 'old'"},
		{"formats", "UPDATE meta SET formats = 'old'"},
		{"schema", "UPDATE meta SET schema_version = 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Build(root); err != nil {
				t.Fatal(err)
			}
			mutate(tc.sql)
			if fresh, _, err := Check(root); err != nil || fresh {
				t.Fatalf("Check after %s mutation = %v, %v; want stale/invalid", tc.name, fresh, err)
			}
			resp, err := Run(root, "sym", "Probe", 10)
			if err != nil || resp.Count != 1 {
				t.Fatalf("Run after %s mutation = %+v, %v", tc.name, resp, err)
			}
			if fresh, msg, err := Check(root); err != nil || !fresh {
				t.Fatalf("Check after rebuild = %v, %q, %v", fresh, msg, err)
			}
		})
	}
}

// TestStorePartialAnalysis verifies AC-IDX-005 storage behaviour.
func TestStorePartialAnalysis(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/partial\n\ngo 1.27.0\n")
	writeFile(t, root, "good.go", "package partial\n\nfunc Good() {}\n")
	writeFile(t, root, "guide.md", "# Guide\n")
	writeFile(t, root, "broken.go", "package partial\n\nfunc Broken() {\n")
	if _, err := Build(root); err != nil {
		t.Fatalf("Build with partial input: %v", err)
	}
	snap, err := readStoreSnapshot(context.Background(), canonicalMust(t, root))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(snap.partial, []string{"broken.go"}) {
		t.Fatalf("partial files = %v, want [broken.go]", snap.partial)
	}
	for _, action := range []string{"search", "sym", "map"} {
		query := "Good"
		if action == "map" {
			query = ""
		}
		if _, err := Run(root, action, query, 10); err == nil || !strings.Contains(err.Error(), "partial") {
			t.Errorf("%s with partial input: got %v, want partial error", action, err)
		}
	}
	if _, err := Run(root, "file", "broken.go", 10); err == nil || !strings.Contains(err.Error(), "partial") {
		t.Errorf("file broken.go with partial input: got %v, want partial error", err)
	}
	// A clean neighbour file and its documents do not depend on the partial Go file.
	if resp, err := Run(root, "file", "good.go", 10); err != nil || resp.Count == 0 || !strings.Contains(resp.Text(), "func Good") {
		t.Errorf("file good.go with partial neighbour: %+v, %v", resp, err)
	}
	if resp, err := Run(root, "docs", "Guide", 10); err != nil || resp.Count != 1 {
		t.Errorf("docs with partial Go neighbour: %+v, %v", resp, err)
	}
	if _, err := ExportJSON(root); err == nil {
		t.Error("ExportJSON succeeded with partial input")
	}
	resp, err := Run(root, "refs", "Broken", 10)
	if err != nil || resp.Count == 0 {
		t.Fatalf("literal refs must not depend on partial status: %+v, %v", resp, err)
	}
	// Fix the file: partial is cleared and old records are gone.
	writeFile(t, root, "broken.go", "package partial\n\nfunc Fixed() {}\n")
	resp, err = Run(root, "search", "Fixed", 10)
	if err != nil || resp.Count != 1 {
		t.Fatalf("search after fix: %+v, %v", resp, err)
	}
	resp, err = Run(root, "sym", "Broken", 10)
	if err != nil || resp.Count != 0 {
		t.Fatalf("old partial symbol leaked: %+v, %v", resp, err)
	}
	if _, err := ExportJSON(root); err != nil {
		t.Fatalf("export after fix: %v", err)
	}
}

// canonicalMust resolves a root or fails the test.
func canonicalMust(t *testing.T, root string) string {
	t.Helper()
	abs, err := canonicalRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// TestStorePermissionRevocation removes inaccessible records from queries.
func TestStorePermissionRevocation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/perm\n\ngo 1.27.0\n")
	path := filepath.Join(root, "private.go")
	writeFile(t, root, "private.go", "package perm\n\n// PrivateSymbol docs.\nfunc PrivateSymbol() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	if resp, err := Run(root, "sym", "PrivateSymbol", 10); err != nil || resp.Count != 1 {
		t.Fatalf("initial sym: %+v, %v", resp, err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(path, 0o600) }()
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("process can still read a mode-000 file")
	}
	resp, err := Run(root, "sym", "PrivateSymbol", 10)
	if err != nil || resp.Count != 0 {
		t.Fatalf("revoked access leaked records: %+v, %v", resp, err)
	}
	projection, err := Export(root)
	if err != nil {
		// An explicit refusal is acceptable; leaking the record is not.
		if strings.Contains(err.Error(), "PrivateSymbol") {
			t.Fatalf("unexpected error detail: %v", err)
		}
	} else {
		for _, d := range projection.Decls {
			if d.Name == "PrivateSymbol" || d.File == "private.go" {
				t.Fatalf("revoked record exported: %+v", d)
			}
		}
		for _, f := range projection.Files {
			if f.Path == "private.go" {
				t.Fatalf("revoked file metadata exported: %+v", f)
			}
		}
		if raw, merr := ExportJSON(root); merr == nil && bytes.Contains(raw, []byte("private.go")) {
			t.Fatalf("revoked file path leaked in export JSON: %s", raw)
		}
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err = Run(root, "sym", "PrivateSymbol", 10)
	if err != nil || resp.Count != 1 {
		t.Fatalf("restored access: %+v, %v", resp, err)
	}
}

// TestStoreExportV2Compatibility compares export with the legacy v2 rebuild
// for empty, mixed and module workspaces.
func TestStoreExportV2Compatibility(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{"empty", map[string]string{}},
		{"mixed", map[string]string{
			"go.mod":    "module example.com/mixed\n\ngo 1.27.0\n",
			"main.go":   "package main\n\n// Main docs.\nfunc Main() {}\n\nconst N = 1\n",
			"guide.md":  "# Guide\n\n## Section\n\nText.\n",
			"notes.txt": "Title\n=====\n\nBody.\n",
			"tool.py":   "def probe():\n    pass\n",
		}},
		{"module", map[string]string{
			"go.mod":          "module example.com/mod\n\ngo 1.27.0\n",
			"pkg/a/a.go":      "package a\n\nimport \"strings\"\n\nfunc A() { _ = strings.TrimSpace }\n",
			"pkg/a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range tc.files {
				writeFile(t, root, rel, content)
			}
			t.Setenv("WEIDX_CACHE", t.TempDir())
			if _, err := Build(root); err != nil {
				t.Fatal(err)
			}
			exported, err := Export(root)
			if err != nil {
				t.Fatal(err)
			}
			legacy, err := rebuild(context.Background(), canonicalMust(t, root), nil)
			if err != nil {
				t.Fatal(err)
			}
			legacy.Built = exported.Built
			wantJSON, err := json.Marshal(legacy)
			if err != nil {
				t.Fatal(err)
			}
			gotJSON, err := json.Marshal(exported)
			if err != nil {
				t.Fatal(err)
			}
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("export differs from v2:\ngot  %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}

// TestStoreExportRedactsSecrets masks secret-like values in exported docs.
func TestStoreExportRedactsSecrets(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	data, err := ExportJSON(root)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("sk-abcdefghijklmnopqrstuvwx")) || bytes.Contains(data, []byte("supersecretvalue")) {
		t.Fatalf("export leaked secret: %s", data)
	}
	if !bytes.Contains(data, []byte("[redacted]")) {
		t.Fatal("export did not mask secret values")
	}
}

// TestStoreMigrationAndRollback preserves v2 across new build and rollback.
func TestStoreMigrationAndRollback(t *testing.T) {
	root := t.TempDir()
	cacheDir := t.TempDir()
	t.Setenv("WEIDX_CACHE", cacheDir)
	writeFile(t, root, "go.mod", "module example.com/mig\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package mig\n\nfunc OldName() {}\n")
	abs := canonicalMust(t, root)
	legacyPath, err := LegacyCachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the previous client: build v2 JSON with the legacy writer.
	oldIndex, err := rebuild(context.Background(), abs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveIndex(context.Background(), legacyPath, oldIndex); err != nil {
		t.Fatal(err)
	}
	legacyBytes, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	// New client builds SQLite from sources without touching v2.
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(legacyPath); err != nil || !bytes.Equal(got, legacyBytes) {
		t.Fatalf("v2 cache modified by migration: %v", err)
	}
	writeFile(t, root, "main.go", "package mig\n\nfunc NewName() {}\n")
	if resp, err := Run(root, "sym", "NewName", 10); err != nil || resp.Count != 1 {
		t.Fatalf("new client query: %+v, %v", resp, err)
	}
	if got, err := os.ReadFile(legacyPath); err != nil || !bytes.Equal(got, legacyBytes) {
		t.Fatalf("v2 cache modified by refresh: %v", err)
	}
	// Old client still reads its v2 cache.
	loaded, err := loadIndex(legacyPath)
	if err != nil || len(loaded.Decls) != 1 || loaded.Decls[0].Name != "OldName" {
		t.Fatalf("old v2 reader: %+v, %v", loaded, err)
	}
	// Rollback: old client explicitly rebuilds v2 from the tree.
	rolled, err := rebuild(context.Background(), abs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveIndex(context.Background(), legacyPath, rolled); err != nil {
		t.Fatal(err)
	}
	loaded, err = loadIndex(legacyPath)
	if err != nil || len(loaded.Decls) != 1 || loaded.Decls[0].Name != "NewName" {
		t.Fatalf("rollback rebuild: %+v, %v", loaded, err)
	}
}

// TestStoreCancelAndRollback keeps confirmed snapshots on cancel or verify error.
func TestStoreCancelAndRollback(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/tx\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package tx\n\nfunc Base() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	abs := canonicalMust(t, root)
	base, err := readStoreSnapshot(context.Background(), abs)
	if err != nil {
		t.Fatal(err)
	}
	// Prepare a staged publication that must roll back.
	newFile := storeFile{
		path: "main.go", revision: "rev2", format: "go", kind: "go", lines: 4,
		symbols: []storeSymbol{{name: "Changed", kind: "func", start: 3, end: 3}},
	}
	nextMeta := base.meta
	nextMeta.generation = base.meta.generation + 1
	for _, tc := range []struct {
		name string
		ctx  func() (context.Context, context.CancelFunc)
	}{
		{"verify_error", func() (context.Context, context.CancelFunc) {
			return context.WithCancel(context.Background())
		}},
		{"canceled", func() (context.Context, context.CancelFunc) {
			return context.WithCancel(context.Background())
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := openStoreHandle(abs, storeWrite)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := tc.ctx()
			defer cancel()
			verify := func() error {
				if tc.name == "canceled" {
					cancel()
					return nil
				}
				return errors.New("verify rejected")
			}
			err = publishStoreDelta(ctx, h, base.stamp(), nextMeta, nil, []storeFile{newFile}, verify)
			if err == nil {
				t.Fatal("publication unexpectedly succeeded")
			}
			if cerr := h.Close(); cerr != nil && !errors.Is(err, context.Canceled) {
				t.Fatal(cerr)
			}
			got, rerr := readStoreSnapshot(context.Background(), abs)
			if rerr != nil {
				t.Fatal(rerr)
			}
			if got.meta.generation != base.meta.generation {
				t.Fatalf("generation advanced after rollback: %d", got.meta.generation)
			}
			if len(got.index.Decls) != 1 || got.index.Decls[0].Name != "Base" {
				t.Fatalf("old snapshot changed: %+v", got.index.Decls)
			}
		})
	}
	// Pre-canceled context does not create a new cache.
	freshRoot := t.TempDir()
	writeFile(t, freshRoot, "main.go", "package tx\n\nfunc Nope() {}\n")
	freshCache := t.TempDir()
	t.Setenv("WEIDX_CACHE", freshCache)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunContext(ctx, freshRoot, "sym", "Nope", 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled Run = %v, want context.Canceled", err)
	}
	if entries, err := os.ReadDir(freshCache); err != nil || len(entries) != 0 {
		t.Fatalf("pre-canceled cache artifacts: %v, %v", entries, err)
	}
}

// TestStoreReaderWriterConcurrency verifies pinned readers and writer conflicts.
func TestStoreReaderWriterConcurrency(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/conc\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package conc\n\nfunc First() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	abs := canonicalMust(t, root)
	before, err := readStoreSnapshot(context.Background(), abs)
	if err != nil {
		t.Fatal(err)
	}
	// Two independent readers see the same confirmed generation.
	r1, err := readStoreSnapshot(context.Background(), abs)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := readStoreSnapshot(context.Background(), abs)
	if err != nil {
		t.Fatal(err)
	}
	if r1.meta.generation != before.meta.generation || r2.meta.generation != before.meta.generation {
		t.Fatal("readers disagree on generation")
	}
	// Stage a writer and keep it uncommitted while a reader looks.
	writeFile(t, root, "main.go", "package conc\n\nfunc Second() {}\n")
	scan, err := scanWorkspace(context.Background(), abs)
	if err != nil {
		t.Fatal(err)
	}
	files, err := buildStoreFiles(context.Background(), scan, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	nextMeta := before.meta
	nextMeta.generation = before.meta.generation + 1
	nextMeta.built = time.Now().UTC()
	h, err := openStoreHandle(abs, storeWrite)
	if err != nil {
		t.Fatal(err)
	}
	staged := make(chan struct{})
	release := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- publishStoreDelta(context.Background(), h, before.stamp(), nextMeta, nil, files, func() error {
			close(staged)
			<-release
			return nil
		})
	}()
	select {
	case <-staged:
	case err := <-result:
		t.Fatalf("writer did not stage: %v", err)
	}
	// Reader during staged write sees the old confirmed generation.
	during, rerr := readStoreSnapshot(context.Background(), abs)
	if rerr != nil {
		close(release)
		_ = h.Close()
		t.Fatalf("reader during staged writer: %v", rerr)
	}
	if during.meta.generation != before.meta.generation || len(during.index.Decls) != 1 || during.index.Decls[0].Name != "First" {
		close(release)
		_ = h.Close()
		t.Fatalf("reader saw uncommitted state: %+v", during.index.Decls)
	}
	// A competing writer conflicts while the first one holds the lock.
	competitor, cerr := openStoreHandle(abs, storeWrite)
	if cerr != nil {
		close(release)
		_ = h.Close()
		t.Fatal(cerr)
	}
	compErr := publishStoreDelta(context.Background(), competitor, before.stamp(), nextMeta, nil, files, func() error { return nil })
	if !isStoreBusy(compErr) && !errors.Is(compErr, errSnapshotStale) {
		close(release)
		_ = h.Close()
		_ = competitor.Close()
		t.Fatalf("competing writer = %v, want busy or stale", compErr)
	}
	_ = competitor.Close()
	close(release)
	if err := <-result; err != nil {
		_ = h.Close()
		t.Fatalf("staged writer commit: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := readStoreSnapshot(context.Background(), abs)
	if err != nil {
		t.Fatal(err)
	}
	if after.meta.generation != nextMeta.generation || len(after.index.Decls) != 1 || after.index.Decls[0].Name != "Second" {
		t.Fatalf("committed snapshot = gen %d %+v", after.meta.generation, after.index.Decls)
	}
}

// TestStoreCrashRecovery recovers the last confirmed generation after a child
// process exits inside a write transaction.
func TestStoreCrashRecovery(t *testing.T) {
	if os.Getenv("WEIDX_CRASH_CHILD") != "" {
		cache, err := CachePath(os.Getenv("WEIDX_CRASH_ROOT"))
		if err != nil {
			os.Exit(90)
		}
		conn, err := sqlite.OpenConn(cache, sqlite.OpenReadWrite)
		if err != nil {
			os.Exit(91)
		}
		_ = sqlitex.Execute(conn, "PRAGMA cache_size = 1", nil)
		_ = sqlitex.Execute(conn, "PRAGMA foreign_keys = ON", nil)
		if err := sqlitex.Execute(conn, "BEGIN IMMEDIATE", nil); err != nil {
			os.Exit(92)
		}
		_ = sqlitex.Execute(conn, "UPDATE meta SET generation = 999", nil)
		_ = sqlitex.Execute(conn, "DELETE FROM symbols", nil)
		for i := 0; i < 200; i++ {
			_ = sqlitex.Execute(conn, "INSERT INTO symbols(path, ordinal, name, kind, owner, start_line, end_line, doc) SELECT path, 1000 + ?, 'Uncommitted', 'func', '', 1, 1, '' FROM files LIMIT 1", &sqlitex.ExecOptions{Args: []any{i}})
		}
		os.Exit(42)
	}
	root := t.TempDir()
	cache := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	writeFile(t, root, "go.mod", "module example.com/crash\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package crash\n\nfunc Confirmed() {}\n")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestStoreCrashRecovery$")
	cmd.Env = append(os.Environ(), "WEIDX_CRASH_CHILD=1", "WEIDX_CRASH_ROOT="+root)
	out, err := cmd.CombinedOutput()
	// The child exits with 42; any other failure is a fixture problem.
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
		t.Fatalf("crash child: %v output=%s", err, out)
	}
	// A dirty snapshot is not reported fresh before recovery.
	if fresh, _, cerr := Check(root); cerr != nil || fresh {
		t.Fatalf("Check after crash = %v, %v; want not fresh", fresh, cerr)
	}
	// No uncommitted generation may be visible; recovery returns confirmed data.
	resp, rerr := Run(root, "sym", "Confirmed", 10)
	if rerr != nil {
		t.Fatalf("Run after crash: %v", rerr)
	}
	if resp.Count != 1 || !strings.Contains(resp.Text(), "Confirmed") {
		t.Fatalf("confirmed snapshot lost: %+v", resp)
	}
	resp, rerr = Run(root, "sym", "Uncommitted", 10)
	if rerr != nil || resp.Count != 0 {
		t.Fatalf("uncommitted data visible: %+v, %v", resp, rerr)
	}
	conn := openStoreDebug(t, root, sqlite.OpenReadOnly)
	if got := queryStoreText(t, conn, `SELECT generation FROM meta WHERE id = 1`); got == "999" {
		t.Fatal("uncommitted metadata became visible")
	}
	cachePath, _ := CachePath(root)
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(cachePath + suffix); !os.IsNotExist(err) {
			t.Errorf("sidecar %s remains after recovery: %v", suffix, err)
		}
	}
}

// EOF: "store_test.go"
