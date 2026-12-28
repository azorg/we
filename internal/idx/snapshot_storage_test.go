// File: "snapshot_storage_test.go"

package idx

import (
	"context"
	"errors"
	"slices"
	"testing"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

// This is an ADR-0087 transaction probe, not the production schema. It only
// uses an injected connection with foreign keys enabled and exclusive use for
// each operation. The tests open an in-memory fixture; there is no disk opener.
const snapshotProbeSchema = `
CREATE TABLE meta (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    generation INTEGER NOT NULL CHECK (generation >= 0),
    policy TEXT NOT NULL CHECK (policy <> '')
) STRICT;
INSERT INTO meta VALUES (1, 0, 'initial');
CREATE TABLE files (path TEXT PRIMARY KEY, revision TEXT NOT NULL) STRICT;
CREATE TABLE symbols (
    path TEXT NOT NULL REFERENCES files(path) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    name TEXT NOT NULL CHECK (name <> ''),
    PRIMARY KEY (path, ordinal)
) STRICT;
`

var errSnapshotProbeStale = errors.New("snapshot generation or policy mismatch")

type snapshotProbeStamp struct {
	generation int64
	policy     string
}

type snapshotProbeFile struct {
	path, revision string
	symbols        []string
}

type snapshotProbeRow struct{ path, revision, symbol string }

func snapshotProbeExec(conn *sqlite.Conn, query string, args ...any) error {
	return sqlitex.Execute(conn, query, &sqlitex.ExecOptions{Args: args})
}

func snapshotProbeMatch(conn *sqlite.Conn, want snapshotProbeStamp) error {
	matched := false
	err := sqlitex.Execute(conn, "SELECT 1 FROM meta WHERE id = 1 AND generation = ? AND policy = ?",
		&sqlitex.ExecOptions{Args: []any{want.generation, want.policy}, ResultFunc: func(*sqlite.Stmt) error {
			matched = true
			return nil
		}})
	if err == nil && !matched {
		return errSnapshotProbeStale
	}
	return err
}

// replaceSnapshotProbe stages rows under an immediate transaction and checks
// the base stamp before touching them. The caller supplies the independently
// validated candidate policy and rechecks policy and input freshness at the
// publication boundary via verify. Generation conflicts are returned to the
// caller, not retried here.
func replaceSnapshotProbe(ctx context.Context, conn *sqlite.Conn, base, next snapshotProbeStamp,
	removed []string, changed []snapshotProbeFile, verify func() error,
) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if next.generation <= 0 || next.generation-1 != base.generation || next.policy == "" || verify == nil {
		return errors.New("invalid snapshot publication")
	}
	end, err := sqlitex.ImmediateTransaction(conn)
	if err != nil {
		return err
	}
	defer end(&err)
	if err := snapshotProbeMatch(conn, base); err != nil {
		return err
	}
	for _, path := range removed {
		if err := snapshotProbeExec(conn, "DELETE FROM files WHERE path = ?", path); err != nil {
			return err
		}
	}
	for _, file := range changed {
		if err := snapshotProbeExec(conn, "DELETE FROM files WHERE path = ?", file.path); err != nil {
			return err
		}
		if err := snapshotProbeExec(conn, "INSERT INTO files VALUES (?, ?)", file.path, file.revision); err != nil {
			return err
		}
		for ordinal, name := range file.symbols {
			if err := snapshotProbeExec(conn, "INSERT INTO symbols VALUES (?, ?, ?)", file.path, ordinal, name); err != nil {
				return err
			}
		}
	}
	if err := snapshotProbeExec(conn, "UPDATE meta SET generation = ?, policy = ? WHERE id = 1", next.generation, next.policy); err != nil {
		return err
	}
	if err := verify(); err != nil {
		return err
	}
	return ctx.Err() // Evaluated immediately before the deferred COMMIT.
}

// readSnapshotProbe compares an independently supplied stamp and reads all
// results in the same transaction. There is no fallback to cached metadata or
// rows on failure, including failure to close the read transaction.
func readSnapshotProbe(conn *sqlite.Conn, want snapshotProbeStamp) (rows []snapshotProbeRow, err error) {
	if err := snapshotProbeExec(conn, "BEGIN"); err != nil {
		return nil, err
	}
	defer func() {
		if rollbackErr := snapshotProbeExec(conn, "ROLLBACK"); rollbackErr != nil {
			rows, err = nil, errors.Join(err, rollbackErr)
		}
	}()
	if want.generation <= 0 || want.policy == "" {
		return nil, errSnapshotProbeStale
	}
	if err := snapshotProbeMatch(conn, want); err != nil {
		return nil, err
	}
	if err := sqlitex.Execute(conn, `SELECT f.path, f.revision, coalesce(s.name, '')
FROM files AS f LEFT JOIN symbols AS s ON s.path = f.path ORDER BY f.path, s.ordinal`,
		&sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
			rows = append(rows, snapshotProbeRow{stmt.ColumnText(0), stmt.ColumnText(1), stmt.ColumnText(2)})
			return nil
		}}); err != nil {
		return nil, err
	}
	return rows, nil
}

func newSnapshotProbe(t *testing.T) *sqlite.Conn {
	t.Helper()
	conn, err := sqlite.OpenConn(":memory:", sqlite.OpenReadWrite|sqlite.OpenCreate|sqlite.OpenMemory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := snapshotProbeExec(conn, "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	if err := sqlitex.ExecuteScript(conn, snapshotProbeSchema, nil); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestSnapshotStorageProbe(t *testing.T) {
	initial := snapshotProbeStamp{0, "initial"}
	base := snapshotProbeStamp{1, "wide"}
	next := snapshotProbeStamp{2, "narrow"}
	verify := func() error { return nil }
	removed := []string{"revoked.go"}
	changed := []snapshotProbeFile{{"edit.go", "r2", []string{"New", "New"}}}
	original := []snapshotProbeRow{{"edit.go", "r1", "Old"}, {"edit.go", "r1", "Obsolete"},
		{"keep.go", "r1", "Keep"}, {"revoked.go", "r1", "Private"}}
	updated := []snapshotProbeRow{{"edit.go", "r2", "New"}, {"edit.go", "r2", "New"}, {"keep.go", "r1", "Keep"}}

	assertRows := func(t *testing.T, conn *sqlite.Conn, want snapshotProbeStamp, rows []snapshotProbeRow, wantErr error) {
		t.Helper()
		got, err := readSnapshotProbe(conn, want)
		if !errors.Is(err, wantErr) || !slices.Equal(got, rows) || (wantErr != nil && got != nil) {
			t.Fatalf("read generation %d policy %q: got %v, %v; want %v, %v", want.generation, want.policy, got, err, rows, wantErr)
		}
	}
	seed := func(t *testing.T) *sqlite.Conn {
		t.Helper()
		conn := newSnapshotProbe(t)
		assertRows(t, conn, initial, nil, errSnapshotProbeStale)
		files := []snapshotProbeFile{{"edit.go", "r1", []string{"Old", "Obsolete"}},
			{"keep.go", "r1", []string{"Keep"}}, {"revoked.go", "r1", []string{"Private"}}}
		if err := replaceSnapshotProbe(t.Context(), conn, initial, base, nil, files, verify); err != nil {
			t.Fatal(err)
		}
		assertRows(t, conn, base, original, nil)
		return conn
	}

	t.Run("replacement_and_lost_writer", func(t *testing.T) {
		conn := seed(t)
		if err := replaceSnapshotProbe(t.Context(), conn, base, next, removed, changed, verify); err != nil {
			t.Fatal(err)
		}
		assertRows(t, conn, next, updated, nil)
		assertRows(t, conn, base, nil, errSnapshotProbeStale)
		assertRows(t, conn, snapshotProbeStamp{base.generation, next.policy}, nil, errSnapshotProbeStale)
		assertRows(t, conn, snapshotProbeStamp{next.generation, base.policy}, nil, errSnapshotProbeStale)
		if err := replaceSnapshotProbe(t.Context(), conn, snapshotProbeStamp{next.generation, base.policy},
			snapshotProbeStamp{3, base.policy}, []string{"keep.go"}, nil, verify); !errors.Is(err, errSnapshotProbeStale) {
			t.Fatalf("writer with wrong base policy: got %v; want policy conflict", err)
		}
		if err := replaceSnapshotProbe(t.Context(), conn, snapshotProbeStamp{base.generation, next.policy}, next,
			[]string{"keep.go"}, nil, verify); !errors.Is(err, errSnapshotProbeStale) {
			t.Fatalf("stale writer: got %v; want generation conflict", err)
		}
		assertRows(t, conn, next, updated, nil)
	})

	t.Run("constraint_failure_rolls_back_rows", func(t *testing.T) {
		conn := seed(t)
		bad := []snapshotProbeFile{{"edit.go", "r2", []string{"InsertedBeforeFailure", ""}}}
		err := replaceSnapshotProbe(t.Context(), conn, base, next, removed, bad, verify)
		if sqlite.ErrCode(err) != sqlite.ResultConstraintCheck {
			t.Fatalf("got %v; want SQLite CHECK failure", err)
		}
		assertRows(t, conn, snapshotProbeStamp{base.generation, next.policy}, nil, errSnapshotProbeStale)
		assertRows(t, conn, next, nil, errSnapshotProbeStale)
		// Inspect the persisted old state only with an explicitly old stamp.
		assertRows(t, conn, base, original, nil)
	})

	t.Run("precommit_rejection_rolls_back_rows_and_stamp", func(t *testing.T) {
		for _, reason := range []string{"policy_changed", "canceled"} {
			t.Run(reason, func(t *testing.T) {
				conn := seed(t)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				wantErr := errSnapshotProbeStale
				if reason == "canceled" {
					wantErr = context.Canceled
				}
				err := replaceSnapshotProbe(ctx, conn, base, next, removed, changed, func() error {
					// The candidate stamp has already been staged, not committed.
					if err := snapshotProbeMatch(conn, next); err != nil {
						return err
					}
					if reason == "canceled" {
						cancel()
						return nil
					}
					return wantErr
				})
				if err != wantErr {
					t.Fatalf("got %v; want %v", err, wantErr)
				}
				assertRows(t, conn, next, nil, errSnapshotProbeStale)
				assertRows(t, conn, snapshotProbeStamp{base.generation, next.policy}, nil, errSnapshotProbeStale)
				assertRows(t, conn, base, original, nil)
			})
		}
	})
}

// EOF: "snapshot_storage_test.go"
