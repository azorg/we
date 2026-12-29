// File: "snapshot_tx.go"

package idx

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strings"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

const snapshotSchemaVersion = 1

var (
	errSnapshotSchema = errors.New("missing or incompatible index snapshot metadata")
	errSnapshotStale  = errors.New("index snapshot generation or policy mismatch")
	errSnapshotConn   = errors.New("index snapshot requires an idle connection with foreign keys enabled")
	errSnapshotDelta  = errors.New("invalid index snapshot publication")
)

type snapshotStamp struct {
	generation int64
	policy     string
}

type snapshotFile struct {
	path, revision, format, pkg string
	lines                       int
	partial                     bool
	symbols                     []snapshotSymbol
	sections                    []snapshotSection
	imports                     []string
}

type snapshotSymbol struct {
	name, kind, owner string
	start, end        int
}

type snapshotSection struct {
	title             string
	level, start, end int
}

var snapshotDDL = [...]string{
	`CREATE TABLE meta (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		schema_version INTEGER NOT NULL CHECK (schema_version > 0),
		generation INTEGER NOT NULL CHECK (generation >= 0),
		policy TEXT NOT NULL CHECK (policy <> ''),
		root TEXT NOT NULL DEFAULT '',
		head TEXT NOT NULL DEFAULT '',
		module TEXT NOT NULL DEFAULT '',
		built_ns INTEGER NOT NULL DEFAULT 0,
		analyzer_version TEXT NOT NULL DEFAULT '',
		formats TEXT NOT NULL DEFAULT ''
	) STRICT`,
	`CREATE TABLE files (
		path TEXT PRIMARY KEY CHECK (path <> ''),
		revision TEXT NOT NULL CHECK (revision <> ''),
		format TEXT NOT NULL CHECK (format <> ''),
		package TEXT NOT NULL,
		lines INTEGER NOT NULL CHECK (lines >= 0),
		partial INTEGER NOT NULL CHECK (partial IN (0, 1)),
		kind TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		size INTEGER NOT NULL DEFAULT 0,
		mtime_ns INTEGER NOT NULL DEFAULT 0
	) STRICT`,
	`CREATE TABLE symbols (
		path TEXT NOT NULL REFERENCES files(path) ON DELETE CASCADE,
		ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
		name TEXT NOT NULL CHECK (name <> ''),
		kind TEXT NOT NULL CHECK (kind <> ''),
		owner TEXT NOT NULL,
		start_line INTEGER NOT NULL CHECK (start_line >= 1),
		end_line INTEGER NOT NULL CHECK (end_line >= start_line),
		doc TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (path, ordinal)
	) STRICT`,
	`CREATE INDEX symbols_name ON symbols(name)`,
	`CREATE TABLE sections (
		path TEXT NOT NULL REFERENCES files(path) ON DELETE CASCADE,
		ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
		title TEXT NOT NULL CHECK (title <> ''),
		level INTEGER NOT NULL CHECK (level >= 0),
		start_line INTEGER NOT NULL CHECK (start_line >= 1),
		end_line INTEGER NOT NULL CHECK (end_line >= start_line),
		PRIMARY KEY (path, ordinal)
	) STRICT`,
	`CREATE TABLE imports (
		path TEXT NOT NULL REFERENCES files(path) ON DELETE CASCADE,
		ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
		name TEXT NOT NULL CHECK (name <> ''),
		PRIMARY KEY (path, ordinal)
	) STRICT`,
}

func snapshotExec(conn *sqlite.Conn, query string, args ...any) error {
	return sqlitex.Execute(conn, query, &sqlitex.ExecOptions{Args: args})
}

// initSnapshot creates the slice's relations at unpublished generation zero.
// It is for a new database only; it never repairs or overwrites existing tables.
func initSnapshot(conn *sqlite.Conn, policy string) error {
	if policy == "" {
		return errSnapshotDelta
	}
	return snapshotWrite(conn, func() error {
		for _, ddl := range snapshotDDL {
			if err := snapshotExec(conn, ddl); err != nil {
				return err
			}
		}
		return snapshotExec(conn, `INSERT INTO meta(id, schema_version, generation, policy) VALUES (1, ?, 0, ?)`,
			snapshotSchemaVersion, policy)
	})
}

// matchSnapshot checks only the stamp, not access rights or file freshness.
// Readers must pin the stamp and all dependent reads in one read transaction
// and reject generation zero (the bootstrap stamp is for writers only).
func matchSnapshot(conn *sqlite.Conn, want snapshotStamp) error {
	if conn == nil {
		return errSnapshotConn
	}
	var found bool
	err := sqlitex.Execute(conn, `SELECT schema_version, generation, policy FROM meta WHERE id = 1`,
		&sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
			if found || stmt.ColumnType(0) != sqlite.TypeInteger || stmt.ColumnInt64(0) != snapshotSchemaVersion ||
				stmt.ColumnType(1) != sqlite.TypeInteger || stmt.ColumnInt64(1) < 0 ||
				stmt.ColumnType(2) != sqlite.TypeText || stmt.ColumnText(2) == "" {
				return errSnapshotSchema
			}
			found = true
			if stmt.ColumnInt64(1) != want.generation || stmt.ColumnText(2) != want.policy {
				return errSnapshotStale
			}
			return nil
		}})
	if err == nil && !found {
		return errSnapshotSchema
	}
	return err
}

// replaceSnapshot publishes a validated, already-analyzed delta. The caller owns
// conn exclusively and is responsible for root isolation and delta completeness,
// including removing all newly forbidden files when policy changes. verify must
// independently recheck policy and input freshness without using conn. No retry
// or fallback is attempted. The caller owns the connection's busy and interrupt
// configuration; cancellation observed before COMMIT always prevents publication.
func replaceSnapshot(ctx context.Context, conn *sqlite.Conn, base, next snapshotStamp,
	removed []string, changed []snapshotFile, verify func() error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if base.generation < 0 || base.generation == math.MaxInt64 || next.generation != base.generation+1 ||
		base.policy == "" || next.policy == "" || verify == nil {
		return errSnapshotDelta
	}
	if err := validateSnapshotDelta(removed, changed); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return snapshotWrite(conn, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := matchSnapshot(conn, base); err != nil {
			return err
		}
		for _, path := range removed {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := snapshotExec(conn, `DELETE FROM files WHERE path = ?`, path); err != nil {
				return fmt.Errorf("delete snapshot file: %w", err)
			}
		}
		for _, file := range changed {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := writeSnapshotFile(conn, file); err != nil {
				return fmt.Errorf("replace snapshot file: %w", err)
			}
		}
		if err := snapshotExec(conn, `UPDATE meta SET generation = ?, policy = ? WHERE id = 1`, next.generation, next.policy); err != nil {
			return err
		}
		if conn.Changes() != 1 {
			return errSnapshotSchema
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := verify(); err != nil {
			return err
		}
		return ctx.Err()
	})
}

func validateSnapshotDelta(removed []string, changed []snapshotFile) error {
	seen := make(map[string]struct{})
	unique := func(path string) bool {
		if _, duplicate := seen[path]; duplicate || path == "." || !fs.ValidPath(path) || strings.ContainsRune(path, 0) {
			return false
		}
		seen[path] = struct{}{}
		return true
	}
	for _, path := range removed {
		if !unique(path) {
			return errSnapshotDelta
		}
	}
	for _, file := range changed {
		if !unique(file.path) {
			return errSnapshotDelta
		}
		for _, sym := range file.symbols {
			if sym.end > file.lines {
				return errSnapshotDelta
			}
		}
		for _, section := range file.sections {
			if section.end > file.lines {
				return errSnapshotDelta
			}
		}
	}
	return nil
}

func writeSnapshotFile(conn *sqlite.Conn, file snapshotFile) error {
	if err := snapshotExec(conn, `DELETE FROM files WHERE path = ?`, file.path); err != nil {
		return err
	}
	if err := snapshotExec(conn, `INSERT INTO files(path, revision, format, package, lines, partial) VALUES (?, ?, ?, ?, ?, ?)`,
		file.path, file.revision, file.format, file.pkg, file.lines, file.partial); err != nil {
		return err
	}
	for ordinal, sym := range file.symbols {
		if err := snapshotExec(conn, `INSERT INTO symbols(path, ordinal, name, kind, owner, start_line, end_line) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			file.path, ordinal, sym.name, sym.kind, sym.owner, sym.start, sym.end); err != nil {
			return err
		}
	}
	for ordinal, section := range file.sections {
		if err := snapshotExec(conn, `INSERT INTO sections(path, ordinal, title, level, start_line, end_line) VALUES (?, ?, ?, ?, ?, ?)`,
			file.path, ordinal, section.title, section.level, section.start, section.end); err != nil {
			return err
		}
	}
	for ordinal, name := range file.imports {
		if err := snapshotExec(conn, `INSERT INTO imports(path, ordinal, name) VALUES (?, ?, ?)`, file.path, ordinal, name); err != nil {
			return err
		}
	}
	return nil
}

// snapshotWrite owns the whole transaction. Unlike the sqlitex transaction
// helper it returns rollback errors instead of panicking on cleanup failure.
func snapshotWrite(conn *sqlite.Conn, stage func() error) (err error) {
	if conn == nil || !conn.AutocommitEnabled() {
		return errSnapshotConn
	}
	var foreignKeys bool
	if err := sqlitex.Execute(conn, `PRAGMA foreign_keys`, &sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
		foreignKeys = stmt.ColumnInt(0) == 1
		return nil
	}}); err != nil {
		return err
	}
	if !foreignKeys {
		return errSnapshotConn
	}
	if err := snapshotExec(conn, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	defer func() {
		if conn.AutocommitEnabled() {
			return
		}
		// Cleanup must still execute if the caller's interrupt channel closed.
		old := conn.SetInterrupt(nil)
		defer conn.SetInterrupt(old)
		if rollbackErr := snapshotExec(conn, `ROLLBACK`); rollbackErr != nil {
			err = errors.Join(err, fmt.Errorf("rollback snapshot: %w", rollbackErr))
		}
	}()
	if err := stage(); err != nil {
		return err
	}
	return snapshotExec(conn, `COMMIT`)
}

// EOF: "snapshot_tx.go"
