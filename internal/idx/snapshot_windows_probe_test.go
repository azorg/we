// File: "snapshot_windows_probe_test.go"

package idx

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

// TestSnapshotDiskProbe exercises a disposable SQLite fixture, not the index cache.
func TestSnapshotDiskProbe(t *testing.T) {
	if path := os.Getenv("WE_IDX_PROBE_CHILD_DB"); path != "" {
		stageSnapshotProbeCrash(t, path)
		return
	}
	t.Run("reopen", func(t *testing.T) {
		path := seedDiskSnapshotProbe(t)
		conn, _ := openDiskSnapshotProbe(t, path, sqlite.OpenReadOnly)
		checkDiskSnapshotProbe(t, conn, 1, "wide", []string{"Old", "Revoked"})
		checkDiskSnapshotProbe(t, conn, 1, "narrow", nil)
	})
	t.Run("cross_process_recovery", func(t *testing.T) {
		path := seedDiskSnapshotProbe(t)
		stop := startDiskSnapshotWriter(t, path)
		// Use independent connections; the child still owns the write lock.
		reader, closeReader := openDiskSnapshotProbe(t, path, sqlite.OpenReadOnly)
		checkDiskSnapshotProbe(t, reader, 1, "wide", []string{"Old", "Revoked"})
		checkDiskSnapshotProbe(t, reader, 2, "narrow", nil)
		writer, closeWriter := openDiskSnapshotProbe(t, path, sqlite.OpenReadWrite)
		err := sqlitex.ExecuteTransient(writer, "BEGIN IMMEDIATE", nil)
		if sqlite.ErrCode(err) != sqlite.ResultBusy {
			t.Fatalf("second writer: got %v; want SQLITE_BUSY", err)
		}
		// Leave only the child connected so no orderly final close can checkpoint.
		closeReader()
		closeWriter()
		stop()
		if wal, err := os.Stat(path + "-wal"); err != nil || wal.Size() <= 32 {
			t.Fatalf("expected WAL frames left by terminated writer: %v, %v", wal, err)
		}
		conn, closeConn := openDiskSnapshotProbe(t, path, sqlite.OpenReadWrite)
		var integrity []string
		err = sqlitex.ExecuteTransient(conn, "PRAGMA integrity_check", &sqlitex.ExecOptions{
			ResultFunc: func(stmt *sqlite.Stmt) error {
				integrity = append(integrity, stmt.ColumnText(0))
				return nil
			},
		})
		if err != nil || !slices.Equal(integrity, []string{"ok"}) {
			t.Fatalf("integrity_check: got %v, %v; want ok", integrity, err)
		}
		checkDiskSnapshotProbe(t, conn, 1, "wide", []string{"Old", "Revoked"})
		checkDiskSnapshotProbe(t, conn, 2, "narrow", nil)
		stepDiskSnapshotProbe(t, conn, "BEGIN IMMEDIATE",
			"DELETE FROM probe", "INSERT INTO probe VALUES (2, 'narrow', 'New')", "COMMIT")
		closeConn()
		conn, _ = openDiskSnapshotProbe(t, path, sqlite.OpenReadOnly)
		checkDiskSnapshotProbe(t, conn, 2, "narrow", []string{"New"})
		checkDiskSnapshotProbe(t, conn, 1, "wide", nil)
	})
}

func openDiskSnapshotProbe(t *testing.T, path string, flags sqlite.OpenFlags) (*sqlite.Conn, func()) {
	t.Helper()
	conn, err := sqlite.OpenConn(path, flags)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	closeConn := func() {
		t.Helper()
		if closed {
			return
		}
		closed = true
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(closeConn)
	conn.SetBusyTimeout(500 * time.Millisecond)
	return conn, closeConn
}

func seedDiskSnapshotProbe(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "snapshot.db")
	conn, closeConn := openDiskSnapshotProbe(t, path, sqlite.OpenReadWrite|sqlite.OpenCreate)
	var mode string
	err := sqlitex.ExecuteTransient(conn, "PRAGMA journal_mode=WAL", &sqlitex.ExecOptions{
		ResultFunc: func(stmt *sqlite.Stmt) error { mode = stmt.ColumnText(0); return nil },
	})
	if err != nil || mode != "wal" {
		t.Fatalf("journal_mode: got %q, %v; want wal", mode, err)
	}
	stepDiskSnapshotProbe(t, conn, "BEGIN IMMEDIATE",
		"CREATE TABLE probe (generation INTEGER, policy TEXT, name TEXT)",
		"INSERT INTO probe VALUES (1, 'wide', 'Old'), (1, 'wide', 'Revoked')", "COMMIT")
	closeConn()
	return path
}

func stepDiskSnapshotProbe(t *testing.T, conn *sqlite.Conn, statements ...string) {
	t.Helper()
	for _, stmt := range statements {
		if err := sqlitex.ExecuteTransient(conn, stmt, nil); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

func checkDiskSnapshotProbe(t *testing.T, conn *sqlite.Conn, generation int, policy string, want []string) {
	t.Helper()
	var got []string
	err := sqlitex.ExecuteTransient(conn, "SELECT name FROM probe WHERE generation = ? AND policy = ? ORDER BY name",
		&sqlitex.ExecOptions{Args: []any{generation, policy}, ResultFunc: func(stmt *sqlite.Stmt) error {
			got = append(got, stmt.ColumnText(0))
			return nil
		}})
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("generation %d policy %q: got %q, %v; want %q", generation, policy, got, err, want)
	}
}

func stageSnapshotProbeCrash(t *testing.T, path string) {
	t.Helper()
	conn, _ := openDiskSnapshotProbe(t, path, sqlite.OpenReadWrite)
	stepDiskSnapshotProbe(t, conn, "PRAGMA cache_size=8", "BEGIN IMMEDIATE", "DELETE FROM probe",
		"INSERT INTO probe VALUES (2, 'narrow', 'New')", `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<128)
INSERT INTO probe SELECT 2, 'narrow', hex(zeroblob(2048)) FROM n`)
	wal, err := os.Stat(path + "-wal")
	if err != nil || wal.Size() <= 32 {
		t.Fatalf("expected spilled WAL frames before crash: %v, %v", wal, err)
	}
	if err := os.WriteFile(path+".ready", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// The parent keeps stdin open until it terminates this process without COMMIT.
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
	t.Fatal("writer exited without forced termination")
}

func startDiskSnapshotWriter(t *testing.T, path string) func() {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G204 -- Run only this test binary with fixed arguments and a synthetic fixture.
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestSnapshotDiskProbe$", "-test.timeout=30s")
	const childEnv = "WE_IDX_PROBE_CHILD_DB="
	cmd.Env = append(os.Environ(), childEnv+path)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waited := false
	stop := func() {
		if waited {
			return
		}
		waited = true
		killErr := cmd.Process.Kill()
		_ = stdin.Close()
		waitErr := <-done
		if killErr != nil || waitErr == nil {
			t.Errorf("writer termination: kill=%v wait=%v\n%s", killErr, waitErr, &output)
		}
	}
	t.Cleanup(stop)
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(25 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case err := <-done:
			waited = true
			t.Fatalf("writer exited before termination: %v\n%s", err, &output)
		case <-deadline.C:
			stop()
			t.Fatalf("writer did not stage WAL frames\n%s", &output)
		case <-poll.C:
			if _, err := os.Stat(path + ".ready"); err == nil {
				t.Logf("writer staged WAL frames (PID %d)", cmd.Process.Pid)
				return stop
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
}

// EOF: "snapshot_windows_probe_test.go"
