// File: "store_test.go"

package idxstore

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// testStore creates a Store rooted in a fresh temporary directory and returns
// the store and its base directory.
func testStore(t *testing.T, quota int64) (*Store, string) {
	t.Helper()
	parent := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	base := filepath.Join(parent, "we-idx")
	s, err := New(Options{BaseDir: base, QuotaBytes: quota})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s, base
}

// testRoot creates a resolved temporary workspace root.
func testRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	return root
}

// mustHash returns the root hash for a workspace root.
func mustHash(t *testing.T, root string) string {
	t.Helper()
	hash, err := rootHash(root)
	if err != nil {
		t.Fatalf("rootHash(%q): %v", root, err)
	}
	return hash
}

// mustOpen opens a database for providerID and root.
func mustOpen(t *testing.T, s *Store, providerID, root string) *DB {
	t.Helper()
	db, err := s.Open(context.Background(), providerID, root)
	if err != nil {
		t.Fatalf("Open(%s): %v", providerID, err)
	}
	return db
}

// mustExec runs one statement and fails the test on error.
func mustExec(t *testing.T, db *DB, query string, args ...any) (int64, int64) {
	t.Helper()
	changes, lastID, err := db.Exec(context.Background(), query, args)
	if err != nil {
		t.Fatalf("Exec(%q): %v", query, err)
	}
	return changes, lastID
}

// queryInts returns the first column of every row as int64 values.
func queryInts(t *testing.T, db *DB, query string, args ...any) []int64 {
	t.Helper()
	rows, err := db.Query(context.Background(), query, args, 0)
	if err != nil {
		t.Fatalf("Query(%q): %v", query, err)
	}
	values := make([]int64, 0, len(rows))
	for _, row := range rows {
		for _, value := range row {
			n, ok := value.(int64)
			if !ok {
				t.Fatalf("Query(%q) value = %T, want int64", query, value)
			}
			values = append(values, n)
		}
	}
	return values
}

func TestPathDeterministicAndIsolation(t *testing.T) {
	s, base := testStore(t, 0)
	root := testRoot(t)
	path1, err := s.Path("lang-go", root)
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	path2, err := s.Path("lang-go", root)
	if err != nil {
		t.Fatalf("Path repeat: %v", err)
	}
	if path1 != path2 {
		t.Fatalf("Path not deterministic: %q != %q", path1, path2)
	}
	want := filepath.Join(base, mustHash(t, root), "lang-go.sqlite")
	if path1 != want {
		t.Fatalf("Path = %q, want %q", path1, want)
	}
	if !strings.HasPrefix(path1, base+string(filepath.Separator)) {
		t.Fatalf("Path = %q outside base %q", path1, base)
	}

	link := filepath.Join(t.TempDir(), "root-link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	linked, err := s.Path("lang-go", link)
	if err != nil {
		t.Fatalf("Path(symlink): %v", err)
	}
	if linked != path1 {
		t.Fatalf("Path(symlink) = %q, want %q", linked, path1)
	}

	otherRoot := testRoot(t)
	otherPath, err := s.Path("lang-go", otherRoot)
	if err != nil {
		t.Fatalf("Path(other root): %v", err)
	}
	if otherPath == path1 {
		t.Fatalf("different roots share path %q", path1)
	}
	otherProvider, err := s.Path("lang-rust", root)
	if err != nil {
		t.Fatalf("Path(other provider): %v", err)
	}
	if otherProvider == path1 {
		t.Fatalf("different providers share path %q", path1)
	}

	missing := filepath.Join(t.TempDir(), "not-created-yet")
	missingPath, err := s.Path("lang-go", missing)
	if err != nil {
		t.Fatalf("Path(missing root): %v", err)
	}
	absMissing, err := filepath.Abs(missing)
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	wantMissingHash, err := rootHash(filepath.Clean(absMissing))
	if err != nil {
		t.Fatalf("rootHash(missing): %v", err)
	}
	if missingPath != filepath.Join(base, wantMissingHash, "lang-go.sqlite") {
		t.Fatalf("Path(missing root) = %q", missingPath)
	}
	missingAgain, err := s.Path("lang-go", missing)
	if err != nil || missingAgain != missingPath {
		t.Fatalf("Path(missing root) repeat = %q, %v", missingAgain, err)
	}

	valid := []string{"a", "go", "lang-2", "c-family", "x" + strings.Repeat("y", 62)}
	for _, id := range valid {
		if _, err := s.Path(id, root); err != nil {
			t.Fatalf("Path(valid %q): %v", id, err)
		}
	}
	invalid := []string{"", "A", "1abc", "-abc", "a_b", "a b", "a/b", "a.b", strings.Repeat("a", 65)}
	for _, id := range invalid {
		if _, err := s.Path(id, root); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Path(invalid %q) err = %v, want ErrInvalidPath", id, err)
		}
	}
	if _, err := s.Path("lang-go", ""); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("Path(empty root) err = %v, want ErrInvalidPath", err)
	}
}

func TestNewValidationAndDefaults(t *testing.T) {
	if _, err := New(Options{BaseDir: "relative/path"}); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("New(relative) err = %v, want ErrInvalidPath", err)
	}
	if _, err := New(Options{BaseDir: string(filepath.Separator)}); !errors.Is(err, ErrBoundary) {
		t.Fatalf("New(root) err = %v, want ErrBoundary", err)
	}
	fileBase := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(fileBase, nil, 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := New(Options{BaseDir: fileBase}); !errors.Is(err, ErrBoundary) {
		t.Fatalf("New(file base) err = %v, want ErrBoundary", err)
	}
	linkBase := filepath.Join(t.TempDir(), "link")
	realBase := t.TempDir()
	if err := os.Symlink(realBase, linkBase); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := New(Options{BaseDir: linkBase}); !errors.Is(err, ErrSymlink) {
		t.Fatalf("New(symlink base) err = %v, want ErrSymlink", err)
	}

	s, err := New(Options{})
	if err != nil {
		t.Fatalf("New(default): %v", err)
	}
	if s.quotaBytes != DefaultQuotaBytes {
		t.Fatalf("default quota = %d, want %d", s.quotaBytes, DefaultQuotaBytes)
	}
	s, err = New(Options{QuotaBytes: -5})
	if err != nil || s.quotaBytes != DefaultQuotaBytes {
		t.Fatalf("negative quota = %d, %v", s.quotaBytes, err)
	}
	s, err = New(Options{QuotaBytes: 1 << 40})
	if err != nil || s.quotaBytes != maxQuotaBytes {
		t.Fatalf("huge quota = %d, %v", s.quotaBytes, err)
	}
	s, err = New(Options{QuotaBytes: 2 << 30})
	if err != nil || s.quotaBytes != 2<<30 {
		t.Fatalf("2 GiB quota = %d, %v", s.quotaBytes, err)
	}

	envBase := filepath.Join(t.TempDir(), "env-base")
	t.Setenv(envStoreDir, envBase)
	s, err = New(Options{})
	if err != nil {
		t.Fatalf("New(env): %v", err)
	}
	if s.baseDir != filepath.Clean(envBase) {
		t.Fatalf("env baseDir = %q, want %q", s.baseDir, filepath.Clean(envBase))
	}

	t.Setenv(envStoreDir, "relative-env")
	if _, err := New(Options{}); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("New(relative env) err = %v, want ErrInvalidPath", err)
	}

	t.Setenv(envStoreDir, "")
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	s, err = New(Options{})
	if err != nil {
		t.Fatalf("New(XDG): %v", err)
	}
	if want := filepath.Join(cache, "we-idx"); s.baseDir != want {
		t.Fatalf("XDG baseDir = %q, want %q", s.baseDir, want)
	}

	t.Setenv("XDG_CACHE_HOME", "relative-cache")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	s, err = New(Options{})
	if err != nil {
		t.Fatalf("New(home): %v", err)
	}
	if want := filepath.Join(home, ".cache", "we-idx"); s.baseDir != want {
		t.Fatalf("home baseDir = %q, want %q", s.baseDir, want)
	}
}

func TestOpenModesAndRoundTrip(t *testing.T) {
	s, base := testStore(t, 0)
	root := testRoot(t)
	ctx := context.Background()
	db := mustOpen(t, s, "lang-go", root)

	if runtime.GOOS != "windows" {
		checks := []struct {
			path string
			perm os.FileMode
		}{
			{base, 0o700},
			{filepath.Join(base, mustHash(t, root)), 0o700},
			{db.path, 0o600},
		}
		for _, check := range checks {
			info, err := os.Lstat(check.path)
			if err != nil {
				t.Fatalf("Lstat(%q): %v", check.path, err)
			}
			if info.Mode().Perm() != check.perm {
				t.Fatalf("%q mode = %04o, want %04o", check.path, info.Mode().Perm(), check.perm)
			}
		}
	}
	if strings.HasPrefix(db.path, root+string(filepath.Separator)) {
		t.Fatalf("store path %q is inside workspace root", db.path)
	}

	mustExec(t, db, `CREATE TABLE items (
		id INTEGER PRIMARY KEY,
		name TEXT,
		score REAL,
		data BLOB,
		note TEXT
	)`)
	changes, lastID := mustExec(t, db,
		`INSERT INTO items(name, score, data, note) VALUES(?, ?, ?, ?)`,
		"alpha", 1.5, []byte{1, 2, 3}, nil)
	if changes != 1 || lastID != 1 {
		t.Fatalf("insert = %d changes, lastID %d; want 1, 1", changes, lastID)
	}
	changes, lastID = mustExec(t, db,
		`INSERT INTO items(name, score, data, note) VALUES(?, ?, ?, ?)`,
		"beta", 2.5, nil, "note")
	if changes != 1 || lastID != 2 {
		t.Fatalf("insert = %d changes, lastID %d; want 1, 2", changes, lastID)
	}

	rows, err := db.Query(ctx, `SELECT id, name, score, data, note FROM items ORDER BY id`, nil, 0)
	if err != nil {
		t.Fatalf("Query items: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("Query items returned %d rows, want 2", len(rows))
	}
	if rows[0]["id"] != int64(1) || rows[0]["name"] != "alpha" || rows[0]["score"] != 1.5 {
		t.Fatalf("row 0 = %#v", rows[0])
	}
	if blob, ok := rows[0]["data"].([]byte); !ok || !reflect.DeepEqual(blob, []byte{1, 2, 3}) {
		t.Fatalf("row 0 data = %#v", rows[0]["data"])
	}
	if value, present := rows[0]["note"]; !present || value != nil {
		t.Fatalf("row 0 note = %#v present=%v, want nil", value, present)
	}
	if rows[1]["name"] != "beta" || rows[1]["note"] != "note" {
		t.Fatalf("row 1 = %#v", rows[1])
	}
	if value, present := rows[1]["data"]; !present || value != nil {
		t.Fatalf("row 1 data = %#v present=%v, want nil", value, present)
	}

	params, err := db.Query(ctx,
		`SELECT ? AS a, ? AS b, ? AS c, ? AS d, ? AS e, ? AS f, ? AS g`,
		[]any{nil, true, 7, int64(8), 1.25, "s", []byte("b")}, 0)
	if err != nil {
		t.Fatalf("Query params: %v", err)
	}
	if len(params) != 1 {
		t.Fatalf("Query params returned %d rows", len(params))
	}
	wantParams := map[string]any{
		"a": nil, "b": int64(1), "c": int64(7), "d": int64(8),
		"e": 1.25, "f": "s", "g": []byte("b"),
	}
	if !reflect.DeepEqual(params[0], wantParams) {
		t.Fatalf("Query params = %#v, want %#v", params[0], wantParams)
	}

	filtered, err := db.Query(ctx, `SELECT name FROM items WHERE id = ?`, []any{int64(1)}, 0)
	if err != nil || len(filtered) != 1 || filtered[0]["name"] != "alpha" {
		t.Fatalf("Query filter = %#v, %v", filtered, err)
	}
	empty, err := db.Query(ctx, `SELECT id FROM items WHERE id = ?`, []any{int64(999)}, 0)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("Query empty = %#v, %v", empty, err)
	}
	if _, err := db.Query(ctx, `SELECT id FROM items`, nil, 1); err == nil || !strings.Contains(err.Error(), "row limit") {
		t.Fatalf("Query maxRows=1 err = %v, want row limit", err)
	}
	if rows, err := db.Query(ctx, `SELECT id FROM items`, nil, -5); err != nil || len(rows) != 2 {
		t.Fatalf("Query maxRows=-5 = %d rows, %v", len(rows), err)
	}
	if _, err := db.Query(ctx, `SELECT ?`, []any{1, 2}, 0); err == nil {
		t.Fatal("Query parameter count mismatch = nil, want error")
	}
	if _, err := db.Query(ctx, `SELECT ?`, []any{math.NaN()}, 0); err == nil {
		t.Fatal("Query NaN parameter = nil, want error")
	}
	if _, err := db.Query(ctx, `SELECT ?`, []any{struct{}{}}, 0); err == nil {
		t.Fatal("Query unsupported parameter = nil, want error")
	}
	if _, _, err := db.Exec(ctx, `SELECT 1`, nil); err == nil || !strings.Contains(err.Error(), "use Query") {
		t.Fatalf("Exec returning rows err = %v, want use Query", err)
	}
	if _, _, err := db.Exec(ctx, `CREATE TABLE x(a); CREATE TABLE y(b)`, nil); err == nil {
		t.Fatal("Exec multiple statements = nil, want error")
	}
	if _, _, err := db.Exec(ctx, `PRAGMA max_page_count = 1`, nil); err == nil {
		t.Fatal("Exec PRAGMA = nil, want error")
	}

	version, err := db.UserVersion(ctx)
	if err != nil || version != 0 {
		t.Fatalf("UserVersion = %d, %v; want 0", version, err)
	}
	if err := db.SetUserVersion(ctx, 3); err != nil {
		t.Fatalf("SetUserVersion(3): %v", err)
	}
	if version, err = db.UserVersion(ctx); err != nil || version != 3 {
		t.Fatalf("UserVersion = %d, %v; want 3", version, err)
	}
	if err := db.SetUserVersion(ctx, -1); err == nil {
		t.Fatal("SetUserVersion(-1) = nil, want error")
	}
	if err := db.SetUserVersion(ctx, int64(dbUserVersionMax)+1); err == nil {
		t.Fatal("SetUserVersion(overflow) = nil, want error")
	}

	if err := db.Begin(ctx); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if err := db.Begin(ctx); err == nil {
		t.Fatal("Begin inside active transaction = nil, want error")
	}
	mustExec(t, db, `INSERT INTO items(name, score) VALUES(?, ?)`, "gamma", 3.5)
	if err := db.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := db.Commit(ctx); err == nil {
		t.Fatal("Commit without transaction = nil, want error")
	}
	if err := db.Rollback(ctx); err == nil {
		t.Fatal("Rollback without transaction = nil, want error")
	}
	if err := db.Begin(ctx); err != nil {
		t.Fatalf("Begin 2: %v", err)
	}
	mustExec(t, db, `INSERT INTO items(name, score) VALUES(?, ?)`, "delta", 4.5)
	if err := db.Rollback(ctx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	rows, err = db.Query(ctx, `SELECT name FROM items ORDER BY id`, nil, 0)
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows after rollback = %d, %v; want 3", len(rows), err)
	}
	if err := db.Begin(ctx); err != nil {
		t.Fatalf("Begin 3: %v", err)
	}
	if err := db.SetUserVersion(ctx, 4); err != nil {
		t.Fatalf("SetUserVersion in tx: %v", err)
	}
	if err := db.Commit(ctx); err != nil {
		t.Fatalf("Commit 3: %v", err)
	}

	dbPath := db.path
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close repeat: %v", err)
	}
	if _, _, err := db.Exec(ctx, `DELETE FROM items`, nil); !errors.Is(err, errDBClosed) {
		t.Fatalf("Exec after Close = %v, want errDBClosed", err)
	}
	if _, err := db.Query(ctx, `SELECT 1`, nil, 0); !errors.Is(err, errDBClosed) {
		t.Fatalf("Query after Close = %v, want errDBClosed", err)
	}
	if err := db.Begin(ctx); !errors.Is(err, errDBClosed) {
		t.Fatalf("Begin after Close = %v, want errDBClosed", err)
	}
	if err := db.Commit(ctx); !errors.Is(err, errDBClosed) {
		t.Fatalf("Commit after Close = %v, want errDBClosed", err)
	}
	if err := db.Rollback(ctx); !errors.Is(err, errDBClosed) {
		t.Fatalf("Rollback after Close = %v, want errDBClosed", err)
	}
	if _, err := db.UserVersion(ctx); !errors.Is(err, errDBClosed) {
		t.Fatalf("UserVersion after Close = %v, want errDBClosed", err)
	}
	if err := db.SetUserVersion(ctx, 1); !errors.Is(err, errDBClosed) {
		t.Fatalf("SetUserVersion after Close = %v, want errDBClosed", err)
	}

	if runtime.GOOS != "windows" {
		if err := os.Chmod(dbPath, 0o666); err != nil {
			t.Fatalf("chmod: %v", err)
		}
	}
	reopened := mustOpen(t, s, "lang-go", root)
	if rows, err := reopened.Query(ctx, `SELECT id FROM items ORDER BY id`, nil, 0); err != nil || len(rows) != 3 {
		t.Fatalf("reopened rows = %d, %v; want 3", len(rows), err)
	}
	if version, err := reopened.UserVersion(ctx); err != nil || version != 4 {
		t.Fatalf("reopened UserVersion = %d, %v; want 4", version, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Lstat(reopened.path)
		if err != nil {
			t.Fatalf("Lstat reopened: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("reopened mode = %04o, want 0600", info.Mode().Perm())
		}
	}
	if err := reopened.Close(); err != nil {
		t.Fatalf("Close reopened: %v", err)
	}
}

func TestSQLValidation(t *testing.T) {
	cases := []struct {
		query   string
		wantErr bool
	}{
		{"", true},
		{strings.Repeat("a", dbMaxSQLLength+1), true},
		{"-- comment only", true},
		{"SELECT 1 -- trailing", false},
		{"SELECT /* unterminated", true},
		{"SELECT /* ok */ 1", false},
		{"SELECT 'unterminated", true},
		{"SELECT 'it''s'", false},
		{"SELECT 1; 'x'", true},
		{"SELECT [unterminated", true},
		{"SELECT [a]", false},
		{"SELECT 1; [x]", true},
		{"SELECT 1;;", true},
		{"SELECT 1; ?", true},
		{"SELECT 1; SELECT 2", true},
		{"SELECT 'pragma' AS \"attach\"", false},
		{"SELECT `select` FROM t", false},
		{"SELECT $x", false},
		{"PRAGMA user_version", true},
		{"ATTACH DATABASE 'x' AS y", true},
		{"VACUUM", true},
		{"SELECT load_extension('x')", true},
		{"BEGIN", true},
		{"COMMIT", true},
		{"ROLLBACK", true},
		{"SAVEPOINT s", true},
		{"RELEASE s", true},
		{"END", true},
		{"SELECT CASE WHEN 1 THEN 2 END", false},
	}
	for _, tc := range cases {
		err := validateUserSQL(tc.query)
		if (err != nil) != tc.wantErr {
			t.Fatalf("validateUserSQL(%q) = %v, wantErr %v", tc.query, err, tc.wantErr)
		}
	}
}

func TestQuotaSidecarAccounting(t *testing.T) {
	const quota = 64 << 10
	s, _ := testStore(t, quota)
	if s.quotaBytes != quota {
		t.Fatalf("quota = %d, want %d", s.quotaBytes, quota)
	}
	root := testRoot(t)
	ctx := context.Background()
	db := mustOpen(t, s, "prov", root)
	mustExec(t, db, `CREATE TABLE t(v INTEGER)`)
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(1))

	sidecarPath := db.path + "-shm"
	if err := os.WriteFile(sidecarPath, make([]byte, quota), 0o600); err != nil {
		t.Fatalf("write fake sidecar: %v", err)
	}
	if err := db.Begin(ctx); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(2))
	if err := db.Commit(ctx); !errors.Is(err, ErrQuota) {
		t.Fatalf("Commit with fake sidecar = %v, want ErrQuota", err)
	}
	if values := queryInts(t, db, `SELECT v FROM t ORDER BY v`); !reflect.DeepEqual(values, []int64{1}) {
		t.Fatalf("rows after rejected commit = %v, want [1]", values)
	}
	if err := db.Rollback(ctx); err == nil {
		t.Fatal("Rollback after rejected commit = nil, want error")
	}

	if _, _, err := db.Exec(ctx, `INSERT INTO t(v) VALUES(?)`, []any{int64(3)}); !errors.Is(err, ErrQuota) {
		t.Fatalf("autocommit Exec with fake sidecar = %v, want ErrQuota", err)
	}
	if values := queryInts(t, db, `SELECT v FROM t ORDER BY v`); !reflect.DeepEqual(values, []int64{1}) {
		t.Fatalf("rows after rejected autocommit = %v, want [1]", values)
	}
	if err := db.SetUserVersion(ctx, 7); !errors.Is(err, ErrQuota) {
		t.Fatalf("SetUserVersion with fake sidecar = %v, want ErrQuota", err)
	}
	if version, err := db.UserVersion(ctx); err != nil || version != 0 {
		t.Fatalf("UserVersion after rejected set = %d, %v; want 0", version, err)
	}

	if err := os.Remove(sidecarPath); err != nil {
		t.Fatalf("remove fake sidecar: %v", err)
	}
	if _, _, err := db.Exec(ctx, `INSERT INTO t(v) VALUES(?)`, []any{int64(4)}); err != nil {
		t.Fatalf("Exec after removing sidecar: %v", err)
	}
	if values := queryInts(t, db, `SELECT v FROM t ORDER BY v`); !reflect.DeepEqual(values, []int64{1, 4}) {
		t.Fatalf("rows after recovery = %v, want [1 4]", values)
	}

	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write victim: %v", err)
	}
	if err := os.Symlink(victim, sidecarPath); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if err := db.Begin(ctx); err != nil {
		t.Fatalf("Begin with symlink sidecar: %v", err)
	}
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(5))
	if err := db.Commit(ctx); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Commit with symlink sidecar = %v, want ErrSymlink", err)
	}
	if values := queryInts(t, db, `SELECT v FROM t ORDER BY v`); !reflect.DeepEqual(values, []int64{1, 4}) {
		t.Fatalf("rows after symlink sidecar rejection = %v, want [1 4]", values)
	}
	if err := os.Remove(sidecarPath); err != nil {
		t.Fatalf("remove symlink sidecar: %v", err)
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "keep" {
		t.Fatalf("victim = %q, %v; want keep", data, err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestInternalHelpers(t *testing.T) {
	s, _ := testStore(t, 0)
	root := testRoot(t)
	db := mustOpen(t, s, "prov", root)
	ctx := context.Background()
	var noCtx context.Context
	if err := checkCtx(noCtx); err != nil {
		t.Fatalf("checkCtx(nil) = %v, want nil", err)
	}
	if err := checkCtx(ctx); err != nil {
		t.Fatalf("checkCtx(background) = %v, want nil", err)
	}
	rollbackLocked(nil)
	if err := execInternal(db.conn, `NOT SQL`); err == nil {
		t.Fatal("execInternal(invalid SQL) = nil, want error")
	}
	if err := execInternal(db.conn, `SELECT 1; SELECT 2`); err == nil {
		t.Fatal("execInternal(two statements) = nil, want error")
	}
	if err := execInternal(db.conn, `SELECT * FROM missing_table`); err == nil {
		t.Fatal("execInternal(missing table) = nil, want error")
	}
	if _, err := queryInternalInt(db.conn, `SELECT * FROM missing_table`); err == nil {
		t.Fatal("queryInternalInt(missing table) = nil, want error")
	}
	if _, err := queryInternalInt(db.conn, `SELECT 1 WHERE 0`); err == nil {
		t.Fatal("queryInternalInt(no rows) = nil, want error")
	}
	if _, err := db.Query(ctx, `SELECT * FROM missing_table`, nil, 0); err == nil {
		t.Fatal("Query(missing table) = nil, want error")
	}
	if _, err := db.Query(ctx, `SELECT FROM`, nil, 0); err == nil {
		t.Fatal("Query(syntax error) = nil, want error")
	}
	cctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if rows, err := db.Query(cctx, `SELECT 1 AS one`, nil, 20000); err != nil || len(rows) != 1 {
		t.Fatalf("Query(maxRows cap) = %#v, %v", rows, err)
	}
	var noCtxStart context.Context
	if err := db.Begin(noCtxStart); err != nil {
		t.Fatalf("Begin(nil): %v", err)
	}
	mustExec(t, db, `CREATE TABLE t(v INTEGER)`)
	if err := db.Commit(noCtxStart); err != nil {
		t.Fatalf("Commit(nil): %v", err)
	}
	if err := db.Begin(cctx); err != nil {
		t.Fatalf("Begin(cancelable): %v", err)
	}
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(1))
	if err := db.Commit(cctx); err != nil {
		t.Fatalf("Commit(cancelable): %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestMapSQLError(t *testing.T) {
	if err := mapSQLError(nil); err != nil {
		t.Fatalf("mapSQLError(nil) = %v, want nil", err)
	}
	plain := errors.New("plain")
	if err := mapSQLError(plain); err != plain {
		t.Fatalf("mapSQLError(plain) = %v, want same error", err)
	}
}

func TestQuotaSQLiteFull(t *testing.T) {
	const quota = 32 << 10
	s, _ := testStore(t, quota)
	root := testRoot(t)
	ctx := context.Background()
	db := mustOpen(t, s, "prov", root)
	mustExec(t, db, `CREATE TABLE t(v BLOB)`)
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, []byte("ok"))
	big := make([]byte, 128<<10)
	if _, _, err := db.Exec(ctx, `INSERT INTO t(v) VALUES(?)`, []any{big}); !errors.Is(err, ErrQuota) {
		t.Fatalf("oversized Exec = %v, want ErrQuota", err)
	}
	if values := queryInts(t, db, `SELECT count(*) AS n FROM t`); !reflect.DeepEqual(values, []int64{1}) {
		t.Fatalf("rows after SQLITE_FULL = %v, want [1]", values)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestQuotaSQLiteFullExplicitCleanup(t *testing.T) {
	ctx := context.Background()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	for _, cleanup := range []string{"rollback", "commit", "canceled commit"} {
		t.Run(cleanup, func(t *testing.T) {
			s, _ := testStore(t, 32<<10)
			db := mustOpen(t, s, "prov", testRoot(t))
			t.Cleanup(func() {
				if err := db.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
			})
			mustExec(t, db, `CREATE TABLE t(id INTEGER PRIMARY KEY, v BLOB)`)
			mustExec(t, db, `INSERT INTO t(id) VALUES(1)`)
			if err := db.Begin(ctx); err != nil {
				t.Fatalf("Begin: %v", err)
			}
			mustExec(t, db, `INSERT INTO t(id) VALUES(2)`)
			if _, _, err := db.Exec(ctx, `INSERT INTO t(v) VALUES(zeroblob(131072))`, nil); !errors.Is(err, ErrQuota) {
				t.Fatalf("oversized Exec = %v, want ErrQuota", err)
			}
			if !db.conn.AutocommitEnabled() {
				t.Fatal("SQLite did not auto-rollback after SQLITE_FULL")
			}

			switch cleanup {
			case "rollback":
				if err := db.Rollback(canceled); err != nil {
					t.Errorf("Rollback after SQLite auto-rollback = %v, want nil", err)
				}
			case "commit":
				if err := db.Commit(ctx); err == nil || err.Error() != "no active transaction" {
					t.Errorf("Commit after SQLite auto-rollback = %v, want no active transaction", err)
				}
			case "canceled commit":
				if err := db.Commit(canceled); !errors.Is(err, context.Canceled) {
					t.Errorf("Commit with canceled context = %v, want context.Canceled", err)
				}
			}

			if err := db.Begin(ctx); err != nil {
				t.Fatalf("Begin on reused handle: %v", err)
			}
			mustExec(t, db, `INSERT INTO t(id) VALUES(3)`)
			if err := db.Commit(ctx); err != nil {
				t.Fatalf("Commit on reused handle: %v", err)
			}
			if ids := queryInts(t, db, `SELECT id FROM t ORDER BY id`); !reflect.DeepEqual(ids, []int64{1, 3}) {
				t.Fatalf("rows after cleanup and reuse = %v, want [1 3]", ids)
			}
		})
	}
}

func TestTotalBytesRemoveProviders(t *testing.T) {
	s, base := testStore(t, 0)
	root := testRoot(t)
	ctx := context.Background()
	db := mustOpen(t, s, "alpha", root)
	mustExec(t, db, `CREATE TABLE t(v INTEGER)`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	dbPath, err := s.Path("alpha", root)
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	info, err := os.Lstat(dbPath)
	if err != nil {
		t.Fatalf("Lstat db: %v", err)
	}
	dbSize := info.Size()
	for name, size := range map[string]int{
		dbPath + "-wal":     100,
		dbPath + "-journal": 50,
		dbPath + "-shm":     25,
	} {
		if err := os.WriteFile(name, make([]byte, size), 0o600); err != nil {
			t.Fatalf("write sidecar %s: %v", name, err)
		}
	}
	total, err := s.TotalBytes("alpha", root)
	if err != nil {
		t.Fatalf("TotalBytes: %v", err)
	}
	if want := dbSize + 175; total != want {
		t.Fatalf("TotalBytes = %d, want %d", total, want)
	}

	walPath := dbPath + "-wal"
	if err := os.Remove(walPath); err != nil {
		t.Fatalf("remove wal: %v", err)
	}
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write victim: %v", err)
	}
	if err := os.Symlink(victim, walPath); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := s.TotalBytes("alpha", root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("TotalBytes with symlink sidecar = %v, want ErrSymlink", err)
	}
	if err := s.Remove("alpha", root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Remove with symlink sidecar = %v, want ErrSymlink", err)
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "keep" {
		t.Fatalf("victim = %q, %v; want keep", data, err)
	}
	if err := os.Remove(walPath); err != nil {
		t.Fatalf("remove symlink: %v", err)
	}
	if err := s.Remove("alpha", root); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	for _, path := range storeFiles(dbPath) {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Lstat(%q) after Remove = %v, want not exist", path, err)
		}
	}
	if total, err := s.TotalBytes("alpha", root); err != nil || total != 0 {
		t.Fatalf("TotalBytes after Remove = %d, %v; want 0", total, err)
	}
	if err := s.Remove("alpha", root); err != nil {
		t.Fatalf("Remove repeat: %v", err)
	}
	if total, err := s.TotalBytes("missing-provider", root); err != nil || total != 0 {
		t.Fatalf("TotalBytes missing = %d, %v; want 0", total, err)
	}

	if providers, err := s.Providers(root); err != nil || len(providers) != 0 {
		t.Fatalf("Providers empty = %#v, %v", providers, err)
	}
	for _, id := range []string{"zeta", "alpha", "beta"} {
		other := mustOpen(t, s, id, root)
		if err := other.Close(); err != nil {
			t.Fatalf("Close %s: %v", id, err)
		}
	}
	hash := mustHash(t, root)
	dir := filepath.Join(base, hash)
	if err := os.WriteFile(filepath.Join(dir, "Bad.sqlite"), nil, 0o600); err != nil {
		t.Fatalf("write invalid provider file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o600); err != nil {
		t.Fatalf("write notes: %v", err)
	}
	providers, err := s.Providers(root)
	if err != nil {
		t.Fatalf("Providers: %v", err)
	}
	if want := []string{"alpha", "beta", "zeta"}; !reflect.DeepEqual(providers, want) {
		t.Fatalf("Providers = %v, want %v", providers, want)
	}
	otherRoot := testRoot(t)
	if providers, err := s.Providers(otherRoot); err != nil || len(providers) != 0 {
		t.Fatalf("Providers(other root) = %#v, %v", providers, err)
	}

	for _, call := range []func() error{
		func() error { _, err := s.Path("Bad", root); return err },
		func() error { _, err := s.TotalBytes("Bad", root); return err },
		func() error { return s.Remove("Bad", root) },
		func() error { _, err := s.Open(ctx, "Bad", root); return err },
	} {
		if err := call(); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("invalid provider call err = %v, want ErrInvalidPath", err)
		}
	}
	if _, err := s.Providers(""); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("Providers(empty root) err = %v, want ErrInvalidPath", err)
	}

	symBase := filepath.Join(t.TempDir(), "sym-base")
	if err := os.Mkdir(symBase, 0o700); err != nil {
		t.Fatalf("mkdir sym-base: %v", err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(symBase, hash)); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	symStore, err := New(Options{BaseDir: symBase})
	if err != nil {
		t.Fatalf("New(symBase): %v", err)
	}
	if _, err := symStore.Providers(root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Providers(symlink dir) err = %v, want ErrSymlink", err)
	}
	fileBase := filepath.Join(t.TempDir(), "file-base")
	if err := os.Mkdir(fileBase, 0o700); err != nil {
		t.Fatalf("mkdir file-base: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fileBase, hash), nil, 0o600); err != nil {
		t.Fatalf("write hash file: %v", err)
	}
	fileStore, err := New(Options{BaseDir: fileBase})
	if err != nil {
		t.Fatalf("New(fileBase): %v", err)
	}
	if _, err := fileStore.Providers(root); !errors.Is(err, ErrBoundary) {
		t.Fatalf("Providers(file dir) err = %v, want ErrBoundary", err)
	}
}

// TestStatusProbeRevalidatesMissingStore checks that a cached, unconnected
// handle does not hide boundary errors or a database published by another handle.
func TestStatusProbeRevalidatesMissingStore(t *testing.T) {
	ctx := context.Background()
	probe := WithStatusProbe(ctx)
	s, _ := testStore(t, 0)
	root := testRoot(t)
	db, err := s.Open(probe, "prov", root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	path, err := s.Path("prov", root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const schema = "SELECT name FROM sqlite_master WHERE name = 'meta'"
	if rows, err := db.Query(probe, schema, nil, 1); err != nil || len(rows) != 0 {
		t.Fatalf("cold schema query = %v, %v; want no rows", rows, err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cold query created or could not inspect database: %v", err)
	}
	if _, err := db.Query(probe, "SELECT * FROM meta", nil, 1); err == nil {
		t.Fatal("missing table query succeeded")
	}

	sidecar := path + "-wal"
	if err := os.Mkdir(sidecar, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(probe, "prov", root); !errors.Is(err, ErrBoundary) {
		t.Fatalf("status open with non-regular sidecar = %v, want ErrBoundary", err)
	}
	if _, err := db.Query(probe, schema, nil, 1); !errors.Is(err, ErrBoundary) {
		t.Fatalf("status query with non-regular sidecar = %v, want ErrBoundary", err)
	}
	if _, _, err := db.Exec(ctx, "CREATE TABLE meta(value INTEGER)", nil); !errors.Is(err, ErrBoundary) {
		t.Fatalf("deferred write with non-regular sidecar = %v, want ErrBoundary", err)
	}
	if err := os.Remove(sidecar); err != nil {
		t.Fatal(err)
	}

	writer := mustOpen(t, s, "prov", root)
	defer func() { _ = writer.Close() }()
	mustExec(t, writer, "CREATE TABLE meta(value INTEGER)")
	if rows, err := db.Query(probe, schema, nil, 1); err != nil || len(rows) != 1 || rows[0]["name"] != "meta" {
		t.Fatalf("status query after external build = %v, %v; want meta table", rows, err)
	}
}

func TestOpenRejections(t *testing.T) {
	ctx := context.Background()
	root := testRoot(t)
	hash := mustHash(t, root)

	parent := t.TempDir()
	real := filepath.Join(parent, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatalf("mkdir real: %v", err)
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	s, err := New(Options{BaseDir: filepath.Join(link, "sub")})
	if err != nil {
		t.Fatalf("New(link component): %v", err)
	}
	if _, err := s.Open(ctx, "prov", root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Open(symlink ancestor) err = %v, want ErrSymlink", err)
	}

	// Helper that prepares a base directory with the per-root dir present.
	prepared := func(t *testing.T) (*Store, string) {
		t.Helper()
		store, base := testStore(t, 0)
		dir := filepath.Join(base, hash)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir dir: %v", err)
		}
		if err := os.Chmod(base, 0o700); err != nil {
			t.Fatalf("chmod base: %v", err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatalf("chmod dir: %v", err)
		}
		return store, dir
	}

	store, dir := prepared(t)
	if err := os.Remove(dir); err != nil {
		t.Fatalf("remove root dir: %v", err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Open(symlink root dir) err = %v, want ErrSymlink", err)
	}

	store, dir = prepared(t)
	target := filepath.Join(t.TempDir(), "target.sqlite")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "prov.sqlite")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Open(symlink db) err = %v, want ErrSymlink", err)
	}

	store, dir = prepared(t)
	if err := os.Symlink(target, filepath.Join(dir, "prov.sqlite-wal")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Open(symlink sidecar) err = %v, want ErrSymlink", err)
	}

	store, dir = prepared(t)
	if err := os.Mkdir(filepath.Join(dir, "prov.sqlite"), 0o700); err != nil {
		t.Fatalf("mkdir db path: %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrBoundary) {
		t.Fatalf("Open(non-regular db) err = %v, want ErrBoundary", err)
	}

	store, dir = prepared(t)
	if err := os.Mkdir(filepath.Join(dir, "prov.sqlite-journal"), 0o700); err != nil {
		t.Fatalf("mkdir sidecar path: %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrBoundary) {
		t.Fatalf("Open(non-regular sidecar) err = %v, want ErrBoundary", err)
	}

	store, dir = prepared(t)
	if err := os.Symlink(target, filepath.Join(dir, "prov.sqlite-shm")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Open(symlink shm sidecar) err = %v, want ErrSymlink", err)
	}

	store, dir = prepared(t)
	if err := os.WriteFile(filepath.Join(dir, "prov.sqlite-journal"), nil, 0o600); err != nil {
		t.Fatalf("write journal sidecar: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "prov.sqlite-wal"), nil, 0o600); err != nil {
		t.Fatalf("write wal sidecar: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "prov.sqlite-shm"), nil, 0o600); err != nil {
		t.Fatalf("write shm sidecar: %v", err)
	}
	db, err := store.Open(ctx, "prov", root)
	if err != nil {
		t.Fatalf("Open(regular sidecars): %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close(regular sidecars): %v", err)
	}

	store, dir = prepared(t)
	if err := os.Remove(dir); err != nil {
		t.Fatalf("remove root dir: %v", err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatalf("write root dir as file: %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrBoundary) {
		t.Fatalf("Open(non-dir root dir) err = %v, want ErrBoundary", err)
	}

	openBase := filepath.Join(t.TempDir(), "open-base")
	if err := os.Mkdir(openBase, 0o755); err != nil {
		t.Fatalf("mkdir open-base: %v", err)
	}
	if err := os.Chmod(openBase, 0o755); err != nil {
		t.Fatalf("chmod open-base: %v", err)
	}
	store, err = New(Options{BaseDir: openBase})
	if err != nil {
		t.Fatalf("New(open-base): %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrBoundary) {
		t.Fatalf("Open(0755 base) err = %v, want ErrBoundary", err)
	}

	ww := filepath.Join(t.TempDir(), "ww")
	if err := os.Mkdir(ww, 0o777); err != nil {
		t.Fatalf("mkdir ww: %v", err)
	}
	if err := os.Chmod(ww, 0o777); err != nil {
		t.Fatalf("chmod ww: %v", err)
	}
	store, err = New(Options{BaseDir: filepath.Join(ww, "store")})
	if err != nil {
		t.Fatalf("New(ww): %v", err)
	}
	if _, err := store.Open(ctx, "prov", root); !errors.Is(err, ErrBoundary) {
		t.Fatalf("Open(world-writable ancestor) err = %v, want ErrBoundary", err)
	}

	if runtime.GOOS != "windows" {
		store, err = New(Options{BaseDir: filepath.Join(t.TempDir(), "ancestor", "store")})
		if err != nil {
			t.Fatalf("New(ancestor): %v", err)
		}
		db, oerr := store.Open(ctx, "prov", root)
		if oerr != nil {
			t.Fatalf("Open(created ancestor chain): %v", oerr)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("Close(created ancestor): %v", err)
		}

		groupDir := filepath.Join(t.TempDir(), "group-writable")
		if err := os.Mkdir(groupDir, 0o770); err != nil {
			t.Fatalf("mkdir group-writable: %v", err)
		}
		if err := os.Chmod(groupDir, 0o770); err != nil {
			t.Fatalf("chmod group-writable: %v", err)
		}
		store, err = New(Options{BaseDir: filepath.Join(groupDir, "store")})
		if err != nil {
			t.Fatalf("New(group-writable): %v", err)
		}
		db, oerr = store.Open(ctx, "prov", root)
		if oerr != nil {
			t.Fatalf("Open(group-writable ancestor): %v", oerr)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("Close(group-writable): %v", err)
		}
	}
}

func TestContextCancellation(t *testing.T) {
	s, base := testStore(t, 0)
	root := testRoot(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Open(ctx, "prov", root); !errors.Is(err, context.Canceled) {
		t.Fatalf("Open(cancelled) err = %v, want context.Canceled", err)
	}
	if _, err := os.Lstat(base); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Lstat(base) after cancelled Open = %v, want not exist", err)
	}

	db := mustOpen(t, s, "prov", root)
	mustExec(t, db, `CREATE TABLE t(v INTEGER)`)
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(1))
	if _, _, err := db.Exec(ctx, `INSERT INTO t(v) VALUES(?)`, []any{int64(2)}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Exec(cancelled) err = %v, want context.Canceled", err)
	}
	if _, err := db.Query(ctx, `SELECT v FROM t`, nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("Query(cancelled) err = %v, want context.Canceled", err)
	}
	if err := db.Begin(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Begin(cancelled) err = %v, want context.Canceled", err)
	}
	if err := db.SetUserVersion(ctx, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("SetUserVersion(cancelled) err = %v, want context.Canceled", err)
	}
	if _, err := db.UserVersion(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("UserVersion(cancelled) err = %v, want context.Canceled", err)
	}

	if err := db.Begin(context.Background()); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(3))
	if err := db.Commit(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Commit(cancelled) err = %v, want context.Canceled", err)
	}
	if err := db.Rollback(context.Background()); err == nil {
		t.Fatal("Rollback after cancelled Commit = nil, want no active transaction error")
	}
	if values := queryInts(t, db, `SELECT v FROM t ORDER BY v`); !reflect.DeepEqual(values, []int64{1}) {
		t.Fatalf("rows after cancelled Commit = %v, want [1]", values)
	}

	if err := db.Begin(context.Background()); err != nil {
		t.Fatalf("Begin 2: %v", err)
	}
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(4))
	if err := db.Rollback(ctx); err != nil {
		t.Fatalf("Rollback(cancelled ctx) = %v, want nil", err)
	}
	if values := queryInts(t, db, `SELECT v FROM t ORDER BY v`); !reflect.DeepEqual(values, []int64{1}) {
		t.Fatalf("rows after cancelled Rollback = %v, want [1]", values)
	}
	if err := db.Begin(context.Background()); err != nil {
		t.Fatalf("Begin 3: %v", err)
	}
	mustExec(t, db, `INSERT INTO t(v) VALUES(?)`, int64(5))
	if err := db.Close(); err != nil {
		t.Fatalf("Close with active tx: %v", err)
	}
	reopened := mustOpen(t, s, "prov", root)
	if values := queryInts(t, reopened, `SELECT v FROM t ORDER BY v`); !reflect.DeepEqual(values, []int64{1}) {
		t.Fatalf("rows after Close with active tx = %v, want [1]", values)
	}
	if err := reopened.Close(); err != nil {
		t.Fatalf("Close reopened: %v", err)
	}
}

// TestQuotaEnvOverride checks the WEIDX_QUOTA_MB override for the configured
// and default quota.
func TestQuotaEnvOverride(t *testing.T) {
	t.Setenv("WEIDX_QUOTA_MB", "3")
	store, err := New(Options{BaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if store.quotaBytes != 3<<20 {
		t.Fatalf("quota = %d, want %d", store.quotaBytes, 3<<20)
	}
	// A valid environment value wins over an explicit quota option.
	store, err = New(Options{BaseDir: t.TempDir(), QuotaBytes: 1 << 20})
	if err != nil || store.quotaBytes != 3<<20 {
		t.Fatalf("env quota must win over explicit option: %v %d", err, store.quotaBytes)
	}
	t.Setenv("WEIDX_QUOTA_MB", "0")
	if _, err := New(Options{BaseDir: t.TempDir()}); err != nil {
		t.Fatalf("invalid env quota must be ignored: %v", err)
	}
	store, err = New(Options{BaseDir: t.TempDir(), QuotaBytes: 1 << 20})
	if err != nil || store.quotaBytes != 1<<20 {
		t.Fatalf("explicit quota ignored: %v %d", err, store.quotaBytes)
	}
}

// TestQuotaOptionsWithoutEnv checks that Options.QuotaBytes applies when
// WEIDX_QUOTA_MB is unset or empty.
func TestQuotaOptionsWithoutEnv(t *testing.T) {
	t.Setenv("WEIDX_QUOTA_MB", "")
	store, err := New(Options{BaseDir: t.TempDir(), QuotaBytes: 2 << 20})
	if err != nil || store.quotaBytes != 2<<20 {
		t.Fatalf("explicit quota without env: %v %d", err, store.quotaBytes)
	}
	if store, err = New(Options{BaseDir: t.TempDir()}); err != nil || store.quotaBytes != DefaultQuotaBytes {
		t.Fatalf("default quota without env: %v %d", err, store.quotaBytes)
	}
}

// TestInterruptedQueryReleasesTransaction checks that a cancelled query rolls
// back its read transaction so the next call on the same handle succeeds.
func TestInterruptedQueryReleasesTransaction(t *testing.T) {
	store, _ := testStore(t, 1<<20)
	root := testRoot(t)
	db := mustOpen(t, store, "alpha", root)
	defer func() { _ = db.Close() }()
	mustExec(t, db, "CREATE TABLE t(x INTEGER)")
	mustExec(t, db, "INSERT INTO t(x) VALUES(1)")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	heavy := `WITH RECURSIVE cnt(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM cnt WHERE x < 50000000) SELECT count(*) FROM cnt`
	if _, err := db.Query(ctx, heavy, nil, 10); err == nil {
		t.Fatal("interrupted query succeeded")
	}
	rows, err := db.Query(context.Background(), "SELECT x FROM t", nil, 10)
	if err != nil {
		t.Fatalf("query after cancellation: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows after cancellation = %d, want 1", len(rows))
	}
}

// TestQuotaAcrossProviders checks that the quota covers the sum over all
// provider databases and sidecars of one workspace root.
func TestQuotaAcrossProviders(t *testing.T) {
	const quota = 96 << 10
	store, _ := testStore(t, quota)
	root := testRoot(t)
	ctx := context.Background()
	first := mustOpen(t, store, "alpha", root)
	defer func() { _ = first.Close() }()
	second := mustOpen(t, store, "beta", root)
	defer func() { _ = second.Close() }()
	for _, db := range []*DB{first, second} {
		mustExec(t, db, `CREATE TABLE t(v BLOB)`)
	}
	blob := make([]byte, 1000)
	for i := 0; i < 55; i++ {
		if _, _, err := first.Exec(ctx, `INSERT INTO t(v) VALUES(?)`, []any{blob}); err != nil {
			t.Fatalf("alpha insert %d: %v", i, err)
		}
	}
	if total, err := store.TotalBytes("alpha", root); err != nil || total == 0 {
		t.Fatalf("alpha TotalBytes = %d, %v", total, err)
	}
	var rejected bool
	for i := 0; i < 55; i++ {
		if _, _, err := second.Exec(ctx, `INSERT INTO t(v) VALUES(?)`, []any{blob}); err != nil {
			if errors.Is(err, ErrQuota) {
				rejected = true
				break
			}
			t.Fatalf("beta insert %d: %v", i, err)
		}
	}
	if !rejected {
		total, _ := store.TotalBytes("alpha", root)
		other, _ := store.TotalBytes("beta", root)
		t.Fatalf("quota across providers not enforced: alpha=%d beta=%d quota=%d", total, other, quota)
	}
	total, err := store.TotalBytes("alpha", root)
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.TotalBytes("beta", root)
	if err != nil {
		t.Fatal(err)
	}
	if total+other > quota {
		t.Fatalf("store bytes alpha=%d beta=%d exceed quota %d", total, other, quota)
	}
	if rows := queryInts(t, first, `SELECT count(*) FROM t`); len(rows) != 1 || rows[0] != 55 {
		t.Fatalf("alpha rows = %v, want 55", rows)
	}
}

// EOF: "store_test.go"
