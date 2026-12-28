// File: "disk_test.go"
package idxsqlite

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

const dbName = "index.db"

var errPreflight = errors.New("fixture path refused by preflight")

func fixture(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	must(t, os.Mkdir(dir, 0o700))
	path := filepath.Join(dir, dbName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	must(t, err)
	must(t, f.Close())
	return dir
}

// preflight checks only a harness-owned directory and an exact fixture name.
// Its Lstat observations are not bound to any subsequent SQLite open.
func preflight(dir, name string) (string, error) {
	if name != dbName {
		return "", errPreflight
	}
	root, err := os.Lstat(dir)
	if err != nil || !root.IsDir() || (runtime.GOOS == "linux" && root.Mode().Perm() != 0o700) {
		return "", errPreflight
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS == "linux" && info.Mode().Perm() != 0o600) {
		return "", errPreflight
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(path + suffix); !errors.Is(err, fs.ErrNotExist) {
			return "", errPreflight
		}
	}
	return path, nil
}

func open(t *testing.T, dir string, flags sqlite.OpenFlags) *sqlite.Conn {
	t.Helper()
	path, err := preflight(dir, dbName)
	must(t, err)
	conn, err := sqlite.OpenConn(path, flags)
	must(t, err)
	conn.SetBusyTimeout(0)
	t.Cleanup(func() { must(t, conn.Close()) })
	return conn
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func exec(t *testing.T, conn *sqlite.Conn, query string, args ...any) {
	t.Helper()
	must(t, sqlitex.Execute(conn, query, &sqlitex.ExecOptions{Args: args}))
}

func mode(t *testing.T, conn *sqlite.Conn, query string) {
	t.Helper()
	got, err := sqlitex.ResultText(conn.Prep(query))
	must(t, err)
	if got != "delete" {
		t.Fatalf("journal mode = %q, want delete", got)
	}
}

func seed(t *testing.T, dir string) *sqlite.Conn {
	t.Helper()
	conn := open(t, dir, sqlite.OpenReadWrite)
	mode(t, conn, "PRAGMA journal_mode=DELETE")
	exec(t, conn, "BEGIN IMMEDIATE")
	exec(t, conn, "CREATE TABLE meta (generation INTEGER NOT NULL)")
	exec(t, conn, "CREATE TABLE records (id INTEGER PRIMARY KEY, value TEXT NOT NULL)")
	exec(t, conn, "INSERT INTO meta VALUES (1)")
	exec(t, conn, "INSERT INTO records VALUES (1, 'alpha'), (2, 'beta')")
	exec(t, conn, "COMMIT")
	return conn
}

func snapshot(t *testing.T, conn *sqlite.Conn, generation int, values ...string) {
	t.Helper()
	gotGeneration, err := sqlitex.ResultInt(conn.Prep("SELECT generation FROM meta"))
	must(t, err)
	var got []string
	must(t, sqlitex.Execute(conn, "SELECT value FROM records ORDER BY id", &sqlitex.ExecOptions{
		ResultFunc: func(s *sqlite.Stmt) error {
			got = append(got, s.ColumnText(0))
			return nil
		},
	}))
	if gotGeneration != generation || !slices.Equal(got, values) {
		t.Fatalf("snapshot = (%d, %q), want (%d, %q)", gotGeneration, got, generation, values)
	}
}

func names(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	must(t, err)
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("directory entries = %q, want %q", got, want)
	}
}

func linuxMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	if runtime.GOOS != "linux" {
		return
	}
	info, err := os.Lstat(path)
	must(t, err)
	if info.Mode() != want {
		t.Fatalf("%s mode = %v, want %v", filepath.Base(path), info.Mode(), want)
	}
}

func TestGenerationTransactions(t *testing.T) {
	dir := fixture(t)
	writer := seed(t, dir)
	reader := open(t, dir, sqlite.OpenReadOnly)
	mode(t, reader, "PRAGMA journal_mode")
	linuxMode(t, dir, fs.ModeDir|0o700)
	linuxMode(t, filepath.Join(dir, dbName), 0o600)

	stage := func(expected int, value string) {
		t.Helper()
		exec(t, writer, "BEGIN IMMEDIATE")
		exec(t, writer, "UPDATE meta SET generation = generation + 1 WHERE generation = ?", expected)
		if writer.Changes() != 1 {
			t.Fatal("generation update did not affect exactly one row")
		}
		exec(t, writer, "DELETE FROM records WHERE id = 2")
		exec(t, writer, "UPDATE records SET value = ? WHERE id = 1", value)
		snapshot(t, writer, expected+1, value)
		names(t, dir, dbName, dbName+"-journal")
		linuxMode(t, filepath.Join(dir, dbName+"-journal"), 0o600)
	}
	stage(1, "discarded")
	exec(t, reader, "BEGIN")
	snapshot(t, reader, 1, "alpha", "beta")
	exec(t, reader, "COMMIT")
	exec(t, writer, "ROLLBACK")
	names(t, dir, dbName)
	snapshot(t, writer, 1, "alpha", "beta")

	exec(t, reader, "BEGIN")
	snapshot(t, reader, 1, "alpha", "beta")
	stage(1, "published")
	err := sqlitex.Execute(writer, "COMMIT", nil)
	if sqlite.ErrCode(err) != sqlite.ResultBusy {
		t.Fatalf("commit with active reader: got %v, want SQLITE_BUSY", err)
	}
	snapshot(t, reader, 1, "alpha", "beta")
	exec(t, reader, "COMMIT")
	exec(t, writer, "COMMIT")
	names(t, dir, dbName)
	exec(t, reader, "BEGIN")
	snapshot(t, reader, 2, "published")
	exec(t, reader, "COMMIT")

	exec(t, writer, "BEGIN IMMEDIATE")
	exec(t, writer, "UPDATE meta SET generation = generation + 1 WHERE generation = 1")
	if writer.Changes() != 0 {
		t.Fatal("stale generation matched")
	}
	exec(t, writer, "ROLLBACK")
	reopened := open(t, dir, sqlite.OpenReadOnly)
	snapshot(t, reopened, 2, "published")
}

func TestNonmutatingReader(t *testing.T) {
	dir := fixture(t)
	t.Run("seed and close writer", func(t *testing.T) { seed(t, dir) })
	path := filepath.Join(dir, dbName)
	before, err := os.ReadFile(path)
	must(t, err)
	info, err := os.Stat(path)
	must(t, err)
	names(t, dir, dbName)
	if !t.Run("read only", func(t *testing.T) {
		reader := open(t, dir, sqlite.OpenReadOnly)
		mode(t, reader, "PRAGMA journal_mode")
		exec(t, reader, "BEGIN")
		snapshot(t, reader, 1, "alpha", "beta")
		exec(t, reader, "COMMIT")
		err := sqlitex.Execute(reader, "UPDATE meta SET generation = 99", nil)
		if sqlite.ErrCode(err) != sqlite.ResultReadOnly {
			t.Fatalf("reader update: got %v, want SQLITE_READONLY", err)
		}
		names(t, dir, dbName)
	}) {
		t.FailNow()
	}
	check, err := os.ReadFile(path)
	must(t, err)
	after, err := os.Stat(path)
	must(t, err)
	if !bytes.Equal(before, check) || after.Mode() != info.Mode() || !after.ModTime().Equal(info.ModTime()) {
		t.Fatal("read-only probe changed database bytes, mode, or modification time")
	}
	names(t, dir, dbName)
}

func TestPreflightRefusal(t *testing.T) {
	refused := func(t *testing.T, dir, name string) {
		t.Helper()
		if path, err := preflight(dir, name); path != "" || !errors.Is(err, errPreflight) {
			t.Fatalf("preflight(%q) = %q, %v; want refusal", name, path, err)
		}
	}
	t.Run("lexical names", func(t *testing.T) {
		dir := fixture(t)
		got, err := preflight(dir, dbName)
		must(t, err)
		if got != filepath.Join(dir, dbName) {
			t.Fatalf("unexpected fixture path %q", got)
		}
		for _, name := range []string{
			"", "other.db", "./index.db", "../index.db", "sub/index.db", `sub\index.db`,
			filepath.Join(dir, dbName), "file:index.db?mode=ro", "index.db:stream", "index.db\x00",
		} {
			refused(t, dir, name)
		}
	})
	t.Run("missing or nonregular database", func(t *testing.T) {
		dir := fixture(t)
		path := filepath.Join(dir, dbName)
		must(t, os.Remove(path))
		refused(t, dir, dbName)
		must(t, os.Mkdir(path, 0o700))
		refused(t, dir, dbName)
	})
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		t.Run(suffix, func(t *testing.T) {
			dir := fixture(t)
			path := filepath.Join(dir, dbName+suffix)
			must(t, os.WriteFile(path, []byte("synthetic"), 0o600))
			refused(t, dir, dbName)
		})
	}
	t.Run("Linux modes and link leaves", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("Linux mode and symlink fixtures do not test Windows ACLs or reparse points")
		}
		dir := fixture(t)
		path := filepath.Join(dir, dbName)
		must(t, os.Chmod(dir, 0o755))
		refused(t, dir, dbName)
		must(t, os.Chmod(dir, 0o700))
		must(t, os.Chmod(path, 0o644))
		refused(t, dir, dbName)
		must(t, os.Chmod(path, 0o600))
		for _, suffix := range []string{"-journal", "-wal", "-shm"} {
			must(t, os.Symlink("missing", path+suffix))
			refused(t, dir, dbName)
			must(t, os.Remove(path+suffix))
		}
		must(t, os.Rename(path, filepath.Join(dir, "fixture-target")))
		must(t, os.Symlink("fixture-target", path))
		refused(t, dir, dbName)
	})
}

// EOF: "disk_test.go"
