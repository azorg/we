// File: "core_test.go"

package sqlitecore

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

var errStaleGeneration = errors.New("stale generation")

const targetPath = "target.go"

type replacement struct {
	version string
	symbols []string
}

func exec(conn *sqlite.Conn, query string, args ...any) error {
	return sqlitex.ExecuteTransient(conn, query, &sqlitex.ExecOptions{Args: args})
}

// publish applies one synthetic file change. A nil replacement deletes the file.
// beforeCommit is a test-only observation point after all writes are staged.
func publish(ctx context.Context, conn *sqlite.Conn, expected int64, next *replacement, beforeCommit func()) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := exec(conn, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	defer func() {
		if conn.AutocommitEnabled() {
			return
		}
		if rollbackErr := exec(conn, `ROLLBACK`); rollbackErr != nil {
			err = errors.Join(err, fmt.Errorf("rollback: %w", rollbackErr))
		}
	}()

	if err := exec(conn, `UPDATE meta SET generation = generation + 1 WHERE id = 1 AND generation = ?`, expected); err != nil {
		return err
	}
	if conn.Changes() != 1 {
		return errStaleGeneration
	}
	if err := exec(conn, `DELETE FROM files WHERE path = ?`, targetPath); err != nil {
		return err
	}
	if next != nil {
		if err := exec(conn, `INSERT INTO files VALUES (?, ?)`, targetPath, next.version); err != nil {
			return err
		}
		for _, name := range next.symbols {
			if err := exec(conn, `INSERT INTO symbols VALUES (?, ?)`, targetPath, name); err != nil {
				return fmt.Errorf("insert symbol %q: %w", name, err)
			}
		}
	}
	if beforeCommit != nil {
		beforeCommit()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return exec(conn, `COMMIT`)
}

func fixture(t *testing.T) *sqlite.Conn {
	t.Helper()
	conn, err := sqlite.OpenConn(":memory:", sqlite.OpenReadWrite|sqlite.OpenCreate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, query := range []string{
		`PRAGMA foreign_keys = ON`,
		`CREATE TABLE meta (id INTEGER PRIMARY KEY CHECK (id = 1), generation INTEGER NOT NULL)`,
		`CREATE TABLE files (path TEXT PRIMARY KEY NOT NULL, version TEXT NOT NULL)`,
		`CREATE TABLE symbols (path TEXT REFERENCES files(path) ON DELETE CASCADE, name TEXT NOT NULL, PRIMARY KEY(path, name))`,
		`INSERT INTO meta VALUES (1, 1)`,
		`INSERT INTO files VALUES ('target.go', 'v1'), ('control.go', 'v1')`,
		`INSERT INTO symbols VALUES ('target.go', 'OldA'), ('target.go', 'OldB'), ('control.go', 'Keep')`,
	} {
		if err := exec(conn, query); err != nil {
			t.Fatalf("fixture %q: %v", query, err)
		}
	}
	return conn
}

func assertState(t *testing.T, conn *sqlite.Conn, generation string, files, symbols []string) {
	t.Helper()
	for _, check := range []struct {
		query string
		want  []string
	}{
		{`SELECT generation FROM meta`, []string{generation}},
		{`SELECT path || ':' || version FROM files ORDER BY path`, files},
		{`SELECT path || ':' || name FROM symbols ORDER BY path, name`, symbols},
	} {
		var got []string
		if err := sqlitex.ExecuteTransient(conn, check.query, &sqlitex.ExecOptions{
			ResultFunc: func(stmt *sqlite.Stmt) error {
				got = append(got, stmt.ColumnText(0))
				return nil
			},
		}); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, check.want) {
			t.Errorf("%s: got %q, want %q", check.query, got, check.want)
		}
	}
}

func TestTransactionalCore(t *testing.T) {
	conn := fixture(t)
	ctx := context.Background()
	oldFiles := []string{"control.go:v1", "target.go:v1"}
	oldSymbols := []string{"control.go:Keep", "target.go:OldA", "target.go:OldB"}
	newFiles := []string{"control.go:v1", "target.go:v2"}
	newSymbols := []string{"control.go:Keep", "target.go:New"}
	newFile := &replacement{version: "v2", symbols: []string{"New"}}

	t.Run("constraint failure rolls back replacement and CAS", func(t *testing.T) {
		duplicate := &replacement{version: "v2", symbols: []string{"New", "New"}}
		if err := publish(ctx, conn, 1, duplicate, nil); sqlite.ErrCode(err) != sqlite.ResultConstraintPrimaryKey {
			t.Fatalf("publish: got %v, want PRIMARY KEY constraint error", err)
		}
		assertState(t, conn, "1", oldFiles, oldSymbols)
	})
	t.Run("replacement commits", func(t *testing.T) {
		if err := publish(ctx, conn, 1, newFile, nil); err != nil {
			t.Fatal(err)
		}
		assertState(t, conn, "2", newFiles, newSymbols)
	})
	t.Run("stale deletion is refused", func(t *testing.T) {
		if err := publish(ctx, conn, 1, nil, nil); !errors.Is(err, errStaleGeneration) {
			t.Fatalf("publish: got %v, want stale generation", err)
		}
		assertState(t, conn, "2", newFiles, newSymbols)
	})
	t.Run("cancellation rolls back staged deletion and CAS", func(t *testing.T) {
		cancelCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		err := publish(cancelCtx, conn, 2, nil, func() {
			cancel()
			assertState(t, conn, "3", []string{"control.go:v1"}, []string{"control.go:Keep"})
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("publish: got %v, want context cancellation", err)
		}
		assertState(t, conn, "2", newFiles, newSymbols)
	})
	t.Run("deletion commits after rollback", func(t *testing.T) {
		if err := publish(ctx, conn, 2, nil, nil); err != nil {
			t.Fatal(err)
		}
		assertState(t, conn, "3", []string{"control.go:v1"}, []string{"control.go:Keep"})
	})
}

// EOF: "core_test.go"
