// File: "db.go"

package idxstore

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/azorg/we/pkg/ext"
	"zombiezen.com/go/sqlite"
)

const (
	// dbDefaultMaxRows is the default and hard cap of rows returned by Query.
	dbDefaultMaxRows = 10_000

	// dbMaxSQLLength bounds one user SQL statement.
	dbMaxSQLLength = 1 << 20

	// dbUserVersionMax is the largest supported PRAGMA user_version value.
	dbUserVersionMax = math.MaxInt32
)

// errDBClosed reports a call on a closed database handle.
var errDBClosed = errors.New("database handle is closed")

// forbidAnywhere lists SQL keywords rejected in any position of user SQL.
var forbidAnywhere = map[string]bool{
	"attach": true, "detach": true, "vacuum": true,
	"pragma": true, "load_extension": true,
}

// forbidFirst lists SQL keywords rejected as the first statement token so
// callers cannot bypass the host transaction and quota state machine.
var forbidFirst = map[string]bool{
	"begin": true, "commit": true, "rollback": true, "end": true,
	"savepoint": true, "release": true,
}

// DB is one opened private SQLite database implementing pkg/ext.DBHandle.
type DB struct {
	// mu serializes all operations on the connection.
	mu sync.Mutex

	// conn is the underlying SQLite connection.
	conn *sqlite.Conn

	// baseDir is the store base directory.
	baseDir string

	// rootHash is the per-root directory name.
	rootHash string

	// providerID is the provider that owns this database.
	providerID string

	// path is the absolute database path.
	path string

	// quotaBytes is the effective per-database quota in bytes.
	quotaBytes int64

	// inTx reports an explicit host transaction started by Begin.
	inTx bool

	// closed reports whether Close already ran.
	closed bool
}

// DB implements ext.DBHandle.
var _ ext.DBHandle = (*DB)(nil)

// withConn serializes one context-aware SQLite operation on the handle.
// A read of an absent store during status uses an empty SQLite database for
// normal SQL semantics, but never caches that connection across calls.
func (d *DB) withConn(ctx context.Context, write bool, fn func() error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errDBClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.conn == nil {
		create := write || ctx.Value(statusProbeKey{}) == nil
		if err := d.openConn(ctx, create); err != nil {
			if create || !errors.Is(err, errStoreMissing) {
				return err
			}
			conn, err := sqlite.OpenConn(":memory:", sqlite.OpenReadWrite|sqlite.OpenCreate|sqlite.OpenMemory|sqlite.OpenPrivateCache)
			if err != nil {
				return err
			}
			d.conn = conn
			defer func() {
				_ = conn.Close()
				d.conn = nil
			}()
			if err := configureConn(conn, d.quotaBytes); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}
	if done := ctx.Done(); done != nil {
		_ = d.conn.SetInterrupt(done)
		defer d.conn.SetInterrupt(nil)
	}
	err := fn()
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// checkCtx returns the context cancellation error when ctx is done.
func checkCtx(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

// Exec runs one non-row statement with positional parameters. Outside an
// explicit transaction the statement runs in an implicit transaction so the
// quota check happens before COMMIT.
func (d *DB) Exec(ctx context.Context, query string, args []any) (int64, int64, error) {
	var changes, lastID int64
	err := d.withConn(ctx, true, func() error {
		implicit := false
		if !d.inTx {
			if err := execInternal(d.conn, "BEGIN IMMEDIATE"); err != nil {
				return mapSQLError(err)
			}
			implicit = true
		}
		committed := false
		defer func() {
			if implicit && !committed {
				rollbackLocked(d.conn)
			}
		}()
		stmt, err := d.prepareUserStmt(query, args)
		if err != nil {
			return err
		}
		hasRow, err := stmt.Step()
		_ = stmt.Finalize()
		if err != nil {
			return mapSQLError(err)
		}
		if hasRow {
			return errors.New("statement returned rows; use Query")
		}
		changes = int64(d.conn.Changes())
		lastID = d.conn.LastInsertRowID()
		if err := checkCtx(ctx); err != nil {
			return err
		}
		if implicit {
			if err := d.commitLocked(ctx); err != nil {
				return err
			}
			committed = true
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return changes, lastID, nil
}

// Query runs one row-returning statement and returns up to maxRows rows as
// column-name/value maps. Outside an explicit transaction the statement runs
// in an implicit transaction that is rolled back afterwards.
func (d *DB) Query(ctx context.Context, query string, args []any, maxRows int) ([]map[string]any, error) {
	if maxRows <= 0 {
		maxRows = dbDefaultMaxRows
	}
	if maxRows > dbDefaultMaxRows {
		maxRows = dbDefaultMaxRows
	}
	var rows []map[string]any
	err := d.withConn(ctx, false, func() error {
		if !d.inTx {
			if err := execInternal(d.conn, "BEGIN"); err != nil {
				return mapSQLError(err)
			}
			defer rollbackLocked(d.conn)
		}
		stmt, err := d.prepareUserStmt(query, args)
		if err != nil {
			return err
		}
		defer func() { _ = stmt.Finalize() }()
		count := stmt.ColumnCount()
		columns := make([]string, count)
		for i := 0; i < count; i++ {
			columns[i] = stmt.ColumnName(i)
		}
		out := make([]map[string]any, 0)
		for {
			if err := checkCtx(ctx); err != nil {
				return err
			}
			hasRow, err := stmt.Step()
			if err != nil {
				return mapSQLError(err)
			}
			if !hasRow {
				break
			}
			if len(out) >= maxRows {
				return fmt.Errorf("row limit %d exceeded; add LIMIT", maxRows)
			}
			row := make(map[string]any, count)
			for i := 0; i < count; i++ {
				row[columns[i]] = columnValue(stmt, i)
			}
			out = append(out, row)
		}
		rows = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return rows, nil
}

// columnValue converts one SQLite column to a Go value: int64, float64,
// string, []byte or nil.
func columnValue(stmt *sqlite.Stmt, i int) any {
	switch stmt.ColumnType(i) {
	case sqlite.TypeInteger:
		return stmt.ColumnInt64(i)
	case sqlite.TypeFloat:
		return stmt.ColumnFloat(i)
	case sqlite.TypeText:
		return stmt.ColumnText(i)
	case sqlite.TypeBlob:
		n := stmt.ColumnLen(i)
		buf := make([]byte, n)
		if n > 0 {
			stmt.ColumnBytes(i, buf)
		}
		return buf
	default:
		return nil
	}
}

// Begin starts an immediate explicit transaction.
func (d *DB) Begin(ctx context.Context) error {
	return d.withConn(ctx, true, func() error {
		if d.inTx {
			return errors.New("transaction already active")
		}
		if err := checkCtx(ctx); err != nil {
			return err
		}
		if err := execInternal(d.conn, "BEGIN IMMEDIATE"); err != nil {
			return mapSQLError(err)
		}
		d.inTx = true
		if err := checkCtx(ctx); err != nil {
			rollbackLocked(d.conn)
			d.inTx = false
			return err
		}
		return nil
	})
}

// Commit validates the quota and commits the active transaction. A quota or
// context failure rolls the transaction back so the previous committed state
// stays readable.
func (d *DB) Commit(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errDBClosed
	}
	if !d.inTx {
		return errors.New("no active transaction")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if d.conn.AutocommitEnabled() {
		// SQLite already rolled back the explicit transaction.
		d.inTx = false
		if err := ctx.Err(); err != nil {
			return err
		}
		return errors.New("no active transaction")
	}
	if err := ctx.Err(); err != nil {
		rollbackLocked(d.conn)
		d.inTx = false
		return err
	}
	if done := ctx.Done(); done != nil {
		_ = d.conn.SetInterrupt(done)
		defer d.conn.SetInterrupt(nil)
	}
	err := d.commitLocked(ctx)
	if err != nil {
		rollbackLocked(d.conn)
	}
	d.inTx = false
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// commitLocked checks the projected size and commits the active transaction.
func (d *DB) commitLocked(ctx context.Context) error {
	if err := d.checkQuotaLocked(); err != nil {
		return err
	}
	if err := checkCtx(ctx); err != nil {
		return err
	}
	if err := execInternal(d.conn, "COMMIT"); err != nil {
		return mapSQLError(err)
	}
	return nil
}

// Rollback rolls back the active transaction regardless of context
// cancellation so a failed publication can always release its locks.
func (d *DB) Rollback(ctx context.Context) error {
	_ = ctx
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errDBClosed
	}
	if !d.inTx {
		return errors.New("no active transaction")
	}
	// SQLITE_FULL and other errors can roll back the transaction in SQLite.
	if !d.conn.AutocommitEnabled() {
		if err := execInternal(d.conn, "ROLLBACK"); err != nil {
			return mapSQLError(err)
		}
	}
	d.inTx = false
	return nil
}

// rollbackLocked issues a best-effort ROLLBACK on conn.
func rollbackLocked(conn *sqlite.Conn) {
	if conn == nil {
		return
	}
	// A cancelled context leaves the interrupt channel closed; clear it before
	// rolling back so the transaction actually ends and the next call can start.
	_ = conn.SetInterrupt(nil)
	_ = execInternal(conn, "ROLLBACK")
}

// checkQuotaLocked verifies that the projected store size fits the configured
// quota. The quota covers the sum over all providers of one workspace root,
// including sidecar files (-journal, -wal, -shm); the projected main database
// size replaces the current on-disk size of this database.
func (d *DB) checkQuotaLocked() error {
	pages, err := queryInternalInt(d.conn, `PRAGMA page_count`)
	if err != nil {
		return mapSQLError(err)
	}
	pageSize, err := queryInternalInt(d.conn, `PRAGMA page_size`)
	if err != nil {
		return mapSQLError(err)
	}
	if pages < 0 || pageSize <= 0 || pages > math.MaxInt64/pageSize {
		return fmt.Errorf("%w: invalid database size", ErrBoundary)
	}
	mainBytes := pages * pageSize
	if _, err := d.sidecarBytesLocked(); err != nil {
		return err
	}
	dirBytes, err := providerDirBytes(filepath.Dir(d.path))
	if err != nil {
		return err
	}
	ownBytes, err := regularFileSize(d.path)
	if err != nil {
		return err
	}
	others := dirBytes - ownBytes
	if others < 0 {
		others = 0
	}
	if mainBytes > math.MaxInt64-others {
		return fmt.Errorf("%w: projected size overflows", ErrQuota)
	}
	projected := others + mainBytes
	if projected > d.quotaBytes {
		return fmt.Errorf("%w: projected size %d bytes exceeds quota %d bytes",
			ErrQuota, projected, d.quotaBytes)
	}
	return nil
}

// providerDirBytes returns the combined size of all provider database files
// and sidecars in one root directory.
func providerDirBytes(dir string) (int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("%w: read store directory: %v", ErrBoundary, err)
	}
	var total int64
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".sqlite") && !strings.HasSuffix(name, ".sqlite-journal") &&
			!strings.HasSuffix(name, ".sqlite-wal") && !strings.HasSuffix(name, ".sqlite-shm") {
			continue
		}
		size, sizeErr := regularFileSize(filepath.Join(dir, name))
		if sizeErr != nil {
			return 0, sizeErr
		}
		total += size
	}
	return total, nil
}

// sidecarBytesLocked returns the combined on-disk size of -journal, -wal and
// -shm beside the database file. Symlinks and non-regular entries are errors.
func (d *DB) sidecarBytesLocked() (int64, error) {
	var total int64
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		size, err := regularFileSize(d.path + suffix)
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

// UserVersion returns PRAGMA user_version for migrations.
func (d *DB) UserVersion(ctx context.Context) (int64, error) {
	var version int64
	err := d.withConn(ctx, false, func() error {
		value, err := queryInternalInt(d.conn, `PRAGMA user_version`)
		if err != nil {
			return mapSQLError(err)
		}
		version = value
		return nil
	})
	if err != nil {
		return 0, err
	}
	return version, nil
}

// SetUserVersion sets PRAGMA user_version to a non-negative 31-bit value.
func (d *DB) SetUserVersion(ctx context.Context, version int64) error {
	if version < 0 || version > dbUserVersionMax {
		return fmt.Errorf("user_version must be 0..%d", dbUserVersionMax)
	}
	return d.withConn(ctx, true, func() error {
		implicit := false
		if !d.inTx {
			if err := execInternal(d.conn, "BEGIN IMMEDIATE"); err != nil {
				return mapSQLError(err)
			}
			implicit = true
		}
		committed := false
		defer func() {
			if implicit && !committed {
				rollbackLocked(d.conn)
			}
		}()
		if err := execInternal(d.conn, fmt.Sprintf(`PRAGMA user_version = %d`, version)); err != nil {
			return mapSQLError(err)
		}
		if err := checkCtx(ctx); err != nil {
			return err
		}
		if implicit {
			if err := d.commitLocked(ctx); err != nil {
				return err
			}
			committed = true
		}
		return nil
	})
}

// Close rolls back an active transaction and closes the connection; further
// calls return an error.
func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	d.closed = true
	if d.inTx {
		rollbackLocked(d.conn)
		d.inTx = false
	}
	if d.conn == nil {
		return nil
	}
	err := d.conn.Close()
	d.conn = nil
	return err
}

// prepareUserStmt validates and prepares one user statement with parameters.
func (d *DB) prepareUserStmt(query string, args []any) (*sqlite.Stmt, error) {
	if err := validateUserSQL(query); err != nil {
		return nil, err
	}
	stmt, trailing, err := d.conn.PrepareTransient(query)
	if err != nil {
		return nil, mapSQLError(err)
	}
	if trailing != 0 {
		_ = stmt.Finalize()
		return nil, errors.New("multiple statements are not allowed")
	}
	if want := stmt.BindParamCount(); want != len(args) {
		_ = stmt.Finalize()
		return nil, fmt.Errorf("expected %d parameters, got %d", want, len(args))
	}
	for i, arg := range args {
		if err := bindParam(stmt, i+1, arg); err != nil {
			_ = stmt.Finalize()
			return nil, err
		}
	}
	return stmt, nil
}

// bindParam binds one positional parameter to a prepared statement.
func bindParam(stmt *sqlite.Stmt, index int, value any) error {
	switch v := value.(type) {
	case nil:
		stmt.BindNull(index)
	case bool:
		stmt.BindBool(index, v)
	case int:
		stmt.BindInt64(index, int64(v))
	case int64:
		stmt.BindInt64(index, v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("non-finite number parameter")
		}
		if v == math.Trunc(v) && v >= math.MinInt64 && v <= math.MaxInt64 {
			stmt.BindInt64(index, int64(v))
		} else {
			stmt.BindFloat(index, v)
		}
	case string:
		stmt.BindText(index, v)
	case []byte:
		stmt.BindBytes(index, v)
	default:
		return fmt.Errorf("unsupported parameter type %T", value)
	}
	return nil
}

// execInternal runs one host-owned statement without parameter binding.
func execInternal(conn *sqlite.Conn, query string) error {
	stmt, trailing, err := conn.PrepareTransient(query)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Finalize() }()
	if trailing != 0 {
		return errors.New("multiple statements are not allowed")
	}
	if _, err := stmt.Step(); err != nil {
		return err
	}
	return nil
}

// queryInternalInt reads a single integer from a host-owned pragma query.
func queryInternalInt(conn *sqlite.Conn, query string) (int64, error) {
	stmt, err := conn.Prepare(query)
	if err != nil {
		return 0, err
	}
	defer func() { _ = stmt.Finalize() }()
	hasRow, err := stmt.Step()
	if err != nil {
		return 0, err
	}
	if !hasRow {
		return 0, errors.New("query returned no rows")
	}
	return stmt.ColumnInt64(0), nil
}

// primaryCode returns the primary SQLite result code in an error chain.
func primaryCode(err error) sqlite.ResultCode {
	for err != nil {
		if code := sqlite.ErrCode(err); code != sqlite.ResultOK && code != sqlite.ResultError {
			return sqlite.ResultCode(int(code) & 0xff)
		}
		err = errors.Unwrap(err)
	}
	return sqlite.ResultOK
}

// mapSQLError classifies SQLITE_FULL as ErrQuota.
func mapSQLError(err error) error {
	if err == nil {
		return nil
	}
	if primaryCode(err) == sqlite.ResultFull {
		return fmt.Errorf("%w: %v", ErrQuota, err)
	}
	return err
}

// validateUserSQL validates one user SQL statement and rejects forbidden
// keywords outside strings, comments and quoted identifiers as well as
// transaction control statements.
func validateUserSQL(query string) error {
	if strings.TrimSpace(query) == "" {
		return errors.New("SQL is required")
	}
	if len(query) > dbMaxSQLLength {
		return errors.New("SQL statement is too long")
	}
	stmtEnded := false
	hasToken := false
	i := 0
	for i < len(query) {
		c := query[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			i++
		case c == '-' && i+1 < len(query) && query[i+1] == '-':
			i += 2
			for i < len(query) && query[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(query) && query[i+1] == '*':
			i += 2
			closed := false
			for i+1 < len(query) {
				if query[i] == '*' && query[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return errors.New("unterminated SQL comment")
			}
		case c == '\'' || c == '"' || c == '`':
			quote := c
			if stmtEnded {
				return errors.New("multiple statements are not allowed")
			}
			hasToken = true
			i++
			closed := false
			for i < len(query) {
				if query[i] == quote {
					if i+1 < len(query) && query[i+1] == quote {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return errors.New("unterminated SQL literal")
			}
		case c == '[':
			if stmtEnded {
				return errors.New("multiple statements are not allowed")
			}
			hasToken = true
			i++
			for i < len(query) && query[i] != ']' {
				i++
			}
			if i >= len(query) {
				return errors.New("unterminated SQL identifier")
			}
			i++
		case c == ';':
			if stmtEnded {
				return errors.New("multiple statements are not allowed")
			}
			if hasToken {
				stmtEnded = true
			}
			i++
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$':
			start := i
			for i < len(query) {
				ch := query[i]
				if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') &&
					(ch < '0' || ch > '9') && ch != '_' && ch != '$' {
					break
				}
				i++
			}
			if stmtEnded {
				return errors.New("multiple statements are not allowed")
			}
			token := strings.ToLower(query[start:i])
			if forbidAnywhere[token] {
				return fmt.Errorf("forbidden SQL keyword %q", token)
			}
			if !hasToken && forbidFirst[token] {
				return fmt.Errorf("forbidden SQL keyword %q", token)
			}
			hasToken = true
		default:
			if stmtEnded {
				return errors.New("multiple statements are not allowed")
			}
			hasToken = true
			i++
		}
	}
	if !hasToken {
		return errors.New("SQL is required")
	}
	return nil
}

// EOF: "db.go"
