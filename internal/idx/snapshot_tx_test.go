// File: "snapshot_tx_test.go"

package idx

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"testing"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

var (
	txInitial = snapshotStamp{0, "wide"}
	txBase    = snapshotStamp{1, "wide"}
	txNext    = snapshotStamp{2, "narrow"}
)

func txOK() error { return nil }

func txExec(t *testing.T, conn *sqlite.Conn, sql string) {
	t.Helper()
	if err := sqlitex.Execute(conn, sql, nil); err != nil {
		t.Fatal(err)
	}
}

func txOpen(t *testing.T, path string) *sqlite.Conn {
	t.Helper()
	conn, err := sqlite.OpenConn(path, sqlite.OpenReadWrite|sqlite.OpenCreate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	conn.SetBusyTimeout(0)
	txExec(t, conn, "PRAGMA foreign_keys = ON")
	return conn
}

func txFixture(t *testing.T, wal bool) (string, *sqlite.Conn) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "snapshot.db")
	conn := txOpen(t, path)
	if wal {
		txExec(t, conn, "PRAGMA journal_mode = WAL")
	}
	if err := initSnapshot(conn, txInitial.policy); err != nil {
		t.Fatal(err)
	}
	files := []snapshotFile{
		{path: "edit.go", revision: "r1", format: "go", lines: 3, symbols: []snapshotSymbol{{name: "Old", kind: "func", start: 1, end: 1}, {name: "Obsolete", kind: "func", start: 2, end: 2}}, imports: []string{"old"}},
		{path: "keep.md", revision: "r1", format: "markdown", lines: 2, sections: []snapshotSection{{"Keep", 1, 1, 2}}},
		{path: "revoked.md", revision: "r1", format: "markdown", lines: 1, sections: []snapshotSection{{"Private", 1, 1, 1}}},
	}
	if err := replaceSnapshot(t.Context(), conn, txInitial, txBase, nil, files, txOK); err != nil {
		t.Fatal(err)
	}
	return path, conn
}

func txReplace(ctx context.Context, conn *sqlite.Conn, verify func() error) error {
	return replaceSnapshot(ctx, conn, txBase, txNext, []string{"revoked.md"}, []snapshotFile{
		{path: "edit.go", revision: "r2", format: "go", lines: 3, partial: true,
			symbols: []snapshotSymbol{{name: "New", kind: "func", start: 1, end: 1}, {name: "New", kind: "func", start: 2, end: 3}}, imports: []string{"new"}},
	}, verify)
}

func txAssert(t *testing.T, conn *sqlite.Conn, want snapshotStamp) {
	t.Helper()
	if err := matchSnapshot(conn, want); err != nil {
		t.Fatal(err)
	}
	// Inspect the relation contents directly, not through the writer's helpers.
	for _, check := range []struct{ sql, old, new string }{
		{`SELECT group_concat(path || ':' || revision || ':' || partial) FROM (SELECT * FROM files ORDER BY path)`, "edit.go:r1:0,keep.md:r1:0,revoked.md:r1:0", "edit.go:r2:1,keep.md:r1:0"},
		{`SELECT group_concat(name || ':' || start_line || '-' || end_line) FROM (SELECT * FROM symbols ORDER BY path, ordinal)`, "Old:1-1,Obsolete:2-2", "New:1-1,New:2-3"},
		{`SELECT group_concat(title) FROM (SELECT * FROM sections ORDER BY path, ordinal)`, "Keep,Private", "Keep"},
		{`SELECT group_concat(name) FROM imports`, "old", "new"},
	} {
		expected := check.old
		if want == txNext {
			expected = check.new
		}
		got := ""
		if err := sqlitex.Execute(conn, check.sql, &sqlitex.ExecOptions{ResultFunc: func(s *sqlite.Stmt) error {
			got = s.ColumnText(0)
			return nil
		}}); err != nil {
			t.Fatal(err)
		}
		if got != expected {
			t.Fatalf("%s: got %q, want %q", check.sql, got, expected)
		}
	}
}

func TestSnapshotTxConcurrentConnections(t *testing.T) {
	path, writer := txFixture(t, true)
	reader, contender := txOpen(t, path), txOpen(t, path)
	staged, finish := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	go func(release <-chan struct{}) {
		result <- txReplace(t.Context(), writer, func() error {
			close(staged)
			<-release
			return nil
		})
	}(finish)
	defer func() {
		if finish != nil {
			close(finish)
			if err := <-result; err != nil {
				t.Errorf("staged writer cleanup: %v", err)
			}
		}
	}()
	select {
	case <-staged:
	case err := <-result:
		finish = nil
		t.Fatalf("writer did not stage: %v", err)
	}

	txExec(t, reader, "BEGIN")
	txAssert(t, reader, txBase)
	if err := txReplace(t.Context(), contender, txOK); sqlite.ErrCode(err) != sqlite.ResultBusy {
		t.Fatalf("competing writer while transaction is staged: got %v, want SQLITE_BUSY", err)
	}
	close(finish)
	finish = nil
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	txAssert(t, reader, txBase) // An already pinned reader must not mix generations.
	txExec(t, reader, "ROLLBACK")
	txAssert(t, reader, txNext)
	if err := txReplace(t.Context(), contender, txOK); !errors.Is(err, errSnapshotStale) {
		t.Fatalf("losing writer after commit: got %v, want stale generation", err)
	}
	for _, stamp := range []snapshotStamp{txBase, {txNext.generation, txBase.policy}, {txBase.generation, txNext.policy}} {
		if err := matchSnapshot(reader, stamp); !errors.Is(err, errSnapshotStale) {
			t.Fatalf("mismatched stamp: got %v, want stale", err)
		}
	}
	txAssert(t, contender, txNext)
}

func TestSnapshotTxRollback(t *testing.T) {
	for _, mode := range []string{"constraint", "rejected", "canceled", "commit_busy", "panic"} {
		t.Run(mode, func(t *testing.T) {
			path, writer := txFixture(t, false)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			rejected := errors.New("inputs changed")
			var err error
			switch mode {
			case "constraint":
				// Fail the second symbol INSERT, after a deletion and one successful INSERT.
				txExec(t, writer, `CREATE TRIGGER fail_symbol BEFORE INSERT ON symbols WHEN NEW.ordinal = 1 BEGIN SELECT RAISE(ABORT, 'test constraint'); END`)
				err = txReplace(ctx, writer, txOK)
				if sqlite.ErrCode(err) != sqlite.ResultConstraintTrigger {
					t.Fatalf("got %v, want trigger constraint", err)
				}
			case "commit_busy":
				reader := txOpen(t, path)
				txExec(t, reader, "BEGIN")
				txAssert(t, reader, txBase)
				err = txReplace(ctx, writer, txOK)
				if sqlite.ErrCode(err) != sqlite.ResultBusy {
					t.Fatalf("got %v, want COMMIT busy", err)
				}
				txExec(t, reader, "ROLLBACK")
			case "panic":
				func() {
					defer func() {
						if got := recover(); got != rejected {
							t.Errorf("got panic %v, want %v", got, rejected)
						}
					}()
					_ = txReplace(ctx, writer, func() error { panic(rejected) })
				}()
			default:
				if mode == "canceled" {
					writer.SetInterrupt(ctx.Done())
				}
				err = txReplace(ctx, writer, func() error {
					txAssert(t, writer, txNext) // Ensure the rollback includes the already-staged stamp.
					if mode == "canceled" {
						cancel()
						return nil
					}
					return rejected
				})
				want := rejected
				if mode == "canceled" {
					want = context.Canceled
				}
				if !errors.Is(err, want) {
					t.Fatalf("got %v, want %v", err, want)
				}
			}
			if !writer.AutocommitEnabled() {
				t.Fatal("rollback left a transaction open")
			}
			if mode == "canceled" {
				if err := sqlitex.Execute(writer, "SELECT 1", nil); sqlite.ErrCode(err) != sqlite.ResultInterrupt {
					t.Fatalf("caller interrupt was not restored: %v", err)
				}
				writer.SetInterrupt(nil)
			}
			fresh := txOpen(t, path)
			txAssert(t, fresh, txBase)
			if err := matchSnapshot(fresh, txNext); !errors.Is(err, errSnapshotStale) {
				t.Fatalf("after rollback: got %v, want stale candidate", err)
			}
		})
	}
}

func TestSnapshotTxValidation(t *testing.T) {
	for _, tc := range []struct {
		name, setup string
		want        error
	}{
		{"future_schema", "UPDATE meta SET schema_version = 2", errSnapshotSchema},
		{"missing_meta", "DELETE FROM meta", errSnapshotSchema},
		{"wrong_policy", "UPDATE meta SET policy = 'other'", errSnapshotStale},
		{"foreign_keys_off", "PRAGMA foreign_keys = OFF", errSnapshotConn},
		{"nested", "BEGIN", errSnapshotConn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, conn := txFixture(t, false)
			txExec(t, conn, tc.setup)
			err := txReplace(t.Context(), conn, func() error {
				t.Error("precommit verification must not run for rejected metadata or connection")
				return nil
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.name == "nested" {
				if conn.AutocommitEnabled() {
					t.Fatal("core rolled back the caller's transaction")
				}
				txExec(t, conn, "ROLLBACK")
			}
			clean := txOpen(t, path)
			txExec(t, clean, "DELETE FROM meta")
			txExec(t, clean, "INSERT INTO meta(id, schema_version, generation, policy) VALUES (1, 1, 1, 'wide')")
			txAssert(t, clean, txBase)
		})
	}
}

func TestSnapshotTxPreflight(t *testing.T) {
	_, conn := txFixture(t, false)
	// Keep a competing lock: preflight errors must take precedence over BEGIN IMMEDIATE.
	txExec(t, conn, "BEGIN IMMEDIATE")
	for _, tc := range []struct {
		name       string
		base, next snapshotStamp
		removed    []string
		changed    []snapshotFile
		verify     func() error
	}{
		{"skip_generation", txBase, snapshotStamp{3, "wide"}, nil, nil, txOK},
		{"generation_overflow", snapshotStamp{math.MaxInt64, "wide"}, snapshotStamp{math.MinInt64, "wide"}, nil, nil, txOK},
		{"empty_policy", txBase, snapshotStamp{2, ""}, nil, nil, txOK},
		{"missing_verify", txBase, txNext, nil, nil, nil},
		{"invalid_path", txBase, txNext, []string{"../outside"}, nil, txOK},
		{"duplicate_path", txBase, txNext, []string{"edit.go"}, []snapshotFile{{path: "edit.go"}}, txOK},
		{"range_outside_file", txBase, txNext, nil, []snapshotFile{{path: "edit.go", lines: 1, symbols: []snapshotSymbol{{end: 2}}}}, txOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := replaceSnapshot(t.Context(), conn, tc.base, tc.next, tc.removed, tc.changed, tc.verify)
			if !errors.Is(err, errSnapshotDelta) {
				t.Fatalf("got %v, want invalid delta", err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := txReplace(ctx, conn, txOK); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want preflight cancellation", err)
	}
	txExec(t, conn, "ROLLBACK")
	txAssert(t, conn, txBase)
}

// EOF: "snapshot_tx_test.go"
