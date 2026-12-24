// File: "ext_db.go"

package cmd

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/azorg/we/pkg/ext"
	"zombiezen.com/go/sqlite"
)

const (
	extDBMaxOpen         = 4
	extDBDefaultMaxRows  = 500
	extDBMaxRows         = 5000
	extDBMaxResultBytes  = 4 << 20
	extDBMaxSQLLength    = 1 << 20
	extDBMaxLength       = 16 << 20
	extDBBusyTimeout     = 1000 // milliseconds
	extDBUserVersionMax  = math.MaxInt32
	extDBTimeoutFallback = 2 // seconds, matches DefaultLuaTimeout in pkg/ext
)

var extDBNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// extDBManager owns the isolated SQLite databases of one extension.
type extDBManager struct {
	mu         sync.Mutex
	agentDir   string
	extName    string
	quotaBytes int64
	handles    map[string]*extDBHandle
}

// newExtDBManager creates a manager for one extension directory and quota.
func newExtDBManager(agentDir, extName string, quotaMB int) *extDBManager {
	if quotaMB <= 0 {
		quotaMB = ext.ManifestDBMaxMBDefault
	}
	return &extDBManager{
		agentDir:   agentDir,
		extName:    extName,
		quotaBytes: int64(quotaMB) << 20,
		handles:    map[string]*extDBHandle{},
	}
}

// extDir returns the extension database directory under the agent dir.
func (m *extDBManager) extDir() string {
	return filepath.Join(m.agentDir, "ext-db", m.extName)
}

// ensureDir creates one directory with mode 0700 and rejects symlinks or
// non-directory entries on the path component.
func ensureExtDBDir(path string) error {
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			return fmt.Errorf("path is not a regular directory")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	// #nosec G302 -- extension DB directory is private 0700; Chmod enforces the directory mode
	return os.Chmod(path, 0o700)
}

// dirSize returns the total size of regular files directly in dir.
func extDBDirSize(dir string) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}

// Open opens (or returns the cached handle of) one isolated database.
func (m *extDBManager) Open(ctx context.Context, name string) (ext.DBHandle, error) {
	if !extDBNameRe.MatchString(name) {
		return nil, fmt.Errorf("invalid database name %q (want [a-z0-9][a-z0-9_-]{0,31})", name)
	}
	if err := ext.ValidateName(m.extName); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.handles[name]; ok {
		if !existing.isClosed() {
			return existing, nil
		}
		delete(m.handles, name)
	}
	if len(m.handles) >= extDBMaxOpen {
		return nil, fmt.Errorf("too many open databases (max %d)", extDBMaxOpen)
	}
	baseDir := filepath.Join(m.agentDir, "ext-db")
	if err := ensureExtDBDir(baseDir); err != nil {
		return nil, fmt.Errorf("database directory: %w", err)
	}
	dir := m.extDir()
	if err := ensureExtDBDir(dir); err != nil {
		return nil, fmt.Errorf("extension database directory: %w", err)
	}
	target := filepath.Join(dir, name+".sqlite")
	for _, path := range []string{target, target + "-wal", target + "-shm"} {
		if fi, err := os.Lstat(path); err == nil {
			if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
				return nil, fmt.Errorf("database path is not a regular file")
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if int64(extDBDirSize(dir)) > m.quotaBytes {
		return nil, fmt.Errorf("database quota exceeded")
	}
	h, err := openExtDBHandle(ctx, target, dir, name, m.quotaBytes)
	if err != nil {
		return nil, err
	}
	m.handles[name] = h
	return h, nil
}

// List returns sorted names of existing regular database files.
func (m *extDBManager) List() ([]string, error) {
	dir := m.extDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sqlite") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || !extDBNameRe.MatchString(strings.TrimSuffix(entry.Name(), ".sqlite")) {
			continue
		}
		if fi, err := os.Lstat(filepath.Join(dir, entry.Name())); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		out = append(out, strings.TrimSuffix(entry.Name(), ".sqlite"))
	}
	sort.Strings(out)
	return out, nil
}

// Close closes every open database of the extension.
func (m *extDBManager) Close() {
	m.mu.Lock()
	handles := make([]*extDBHandle, 0, len(m.handles))
	for _, h := range m.handles {
		handles = append(handles, h)
	}
	m.handles = map[string]*extDBHandle{}
	m.mu.Unlock()
	for _, h := range handles {
		_ = h.Close()
	}
}

// extDBAuthorizer restricts SQLite actions to the extension database.
type extDBAuthorizer struct{}

// Authorize allows ordinary table access and FTS5 virtual tables, denies
// ATTACH/DETACH and all PRAGMA commands except the host helpers.
func (extDBAuthorizer) Authorize(action sqlite.Action) sqlite.AuthResult {
	switch action.Type() {
	case sqlite.OpAttach, sqlite.OpDetach:
		return sqlite.AuthResultDeny
	case sqlite.OpPragma:
		name := strings.ToLower(strings.TrimSpace(action.Pragma()))
		if name == "user_version" || name == "wal_checkpoint" || name == "data_version" {
			return sqlite.AuthResultOK
		}
		return sqlite.AuthResultDeny
	case sqlite.OpCreateVTable:
		if strings.EqualFold(strings.TrimSpace(action.Module()), "fts5") {
			return sqlite.AuthResultOK
		}
		return sqlite.AuthResultDeny
	case sqlite.OpRead, sqlite.OpInsert, sqlite.OpUpdate, sqlite.OpDelete,
		sqlite.OpCreateTable, sqlite.OpCreateTempTable, sqlite.OpDropTable,
		sqlite.OpCreateIndex, sqlite.OpCreateTempIndex, sqlite.OpDropIndex,
		sqlite.OpAlterTable, sqlite.OpCreateView, sqlite.OpCreateTempView,
		sqlite.OpDropView, sqlite.OpCreateTrigger, sqlite.OpCreateTempTrigger,
		sqlite.OpDropTrigger:
		db := strings.ToLower(strings.TrimSpace(action.Database()))
		if db != "" && db != "main" && db != "temp" {
			return sqlite.AuthResultDeny
		}
		return sqlite.AuthResultOK
	default:
		return sqlite.AuthResultOK
	}
}

// extDBHandle is one open SQLite connection implementing ext.DBHandle.
type extDBHandle struct {
	mu     sync.Mutex
	name   string
	dir    string
	path   string
	quota  int64
	conn   *sqlite.Conn
	closed bool
	inTx   bool
}

// isClosed reports whether the handle was closed.
func (h *extDBHandle) isClosed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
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

// setPragmaInt executes a host-owned integer pragma before the authorizer is
// installed.
func setPragmaInt(conn *sqlite.Conn, name string, value int64) error {
	return execInternal(conn, fmt.Sprintf("PRAGMA %s=%d", name, value))
}

// openExtDBHandle opens one SQLite file, configures limits and authorizer.
func openExtDBHandle(ctx context.Context, path, dir, name string, quotaBytes int64) (*extDBHandle, error) {
	conn, err := sqlite.OpenConn(path, sqlite.OpenReadWrite, sqlite.OpenCreate, sqlite.OpenWAL)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	cleanup := func(err error) (*extDBHandle, error) {
		_ = conn.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return cleanup(fmt.Errorf("chmod: %w", err))
	}
	for _, sidecar := range []string{path + "-wal", path + "-shm"} {
		if _, statErr := os.Stat(sidecar); statErr == nil {
			if err := os.Chmod(sidecar, 0o600); err != nil {
				return cleanup(fmt.Errorf("chmod sidecar: %w", err))
			}
		}
	}
	// Host-owned setup runs before the authorizer is installed.
	if err := execInternal(conn, "PRAGMA foreign_keys=ON"); err != nil {
		return cleanup(fmt.Errorf("foreign_keys: %w", err))
	}
	if err := execInternal(conn, "PRAGMA temp_store=MEMORY"); err != nil {
		return cleanup(fmt.Errorf("temp_store: %w", err))
	}
	if err := execInternal(conn, "PRAGMA trusted_schema=OFF"); err != nil {
		return cleanup(fmt.Errorf("trusted_schema: %w", err))
	}
	if err := execInternal(conn, "PRAGMA journal_size_limit=1048576"); err != nil {
		return cleanup(fmt.Errorf("journal_size_limit: %w", err))
	}
	pageSize, err := queryInternalInt(conn, "PRAGMA page_size")
	if err != nil || pageSize <= 0 {
		return cleanup(fmt.Errorf("page_size: %v", err))
	}
	pages, err := queryInternalInt(conn, "PRAGMA page_count")
	if err != nil {
		return cleanup(fmt.Errorf("page_count: %w", err))
	}
	if pages*pageSize > quotaBytes {
		return cleanup(fmt.Errorf("database quota exceeded"))
	}
	maxPages := quotaBytes / pageSize
	if maxPages < pages {
		maxPages = pages
	}
	if maxPages < 1 {
		maxPages = 1
	}
	if err := setPragmaInt(conn, "max_page_count", maxPages); err != nil {
		return cleanup(fmt.Errorf("max_page_count: %w", err))
	}
	if err := setPragmaInt(conn, "busy_timeout", extDBBusyTimeout); err != nil {
		return cleanup(fmt.Errorf("busy_timeout: %w", err))
	}
	if err := conn.SetDefensive(true); err != nil {
		return cleanup(fmt.Errorf("defensive: %w", err))
	}
	conn.Limit(sqlite.LimitLength, extDBMaxLength)
	conn.Limit(sqlite.LimitSQLLength, extDBMaxSQLLength)
	conn.Limit(sqlite.LimitVariableNumber, 128)
	conn.Limit(sqlite.LimitAttached, 0)
	conn.Limit(sqlite.LimitColumn, 128)
	conn.Limit(sqlite.LimitExprDepth, 200)
	conn.Limit(sqlite.LimitCompoundSelect, 64)
	conn.Limit(sqlite.LimitLikePatternLength, 1024)
	conn.Limit(sqlite.LimitFunctionArg, 64)
	conn.Limit(sqlite.LimitTriggerDepth, 32)
	if err := conn.SetAuthorizer(extDBAuthorizer{}); err != nil {
		return cleanup(fmt.Errorf("authorizer: %w", err))
	}
	h := &extDBHandle{
		name: name, dir: dir, path: path, quota: quotaBytes, conn: conn,
	}
	// Check one context-aware statement so a caller-cancelled open fails early.
	if err := ctx.Err(); err != nil {
		_ = h.Close()
		return nil, err
	}
	return h, nil
}

// extDBSQLTokens validates one user SQL statement and rejects forbidden
// keywords outside strings, comments and quoted identifiers.
func validateExtDBSQL(query string) error {
	if strings.TrimSpace(query) == "" {
		return errors.New("SQL is required")
	}
	if len(query) > extDBMaxSQLLength {
		return errors.New("SQL statement is too long")
	}
	forbidden := map[string]bool{
		"attach": true, "detach": true, "vacuum": true,
		"pragma": true, "load_extension": true,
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
			hasToken = true
			token := strings.ToLower(query[start:i])
			if forbidden[token] {
				return fmt.Errorf("forbidden SQL keyword %q", token)
			}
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

// bindExtDBParam binds one Lua-scalar parameter to a statement.
func bindExtDBParam(stmt *sqlite.Stmt, index int, value any) error {
	switch v := value.(type) {
	case nil:
		stmt.BindNull(index)
	case bool:
		stmt.BindBool(index, v)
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
	default:
		return fmt.Errorf("unsupported parameter type %T", value)
	}
	return nil
}

// prepareUserStmt validates and prepares one user statement with parameters.
func (h *extDBHandle) prepareUserStmt(ctx context.Context, query string, args []any) (*sqlite.Stmt, error) {
	if err := validateExtDBSQL(query); err != nil {
		return nil, err
	}
	stmt, trailing, err := h.conn.PrepareTransient(query)
	if err != nil {
		return nil, err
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
		if err := bindExtDBParam(stmt, i+1, arg); err != nil {
			_ = stmt.Finalize()
			return nil, err
		}
	}
	return stmt, nil
}

// withConn serializes one context-aware SQLite operation on the handle.
func (h *extDBHandle) withConn(ctx context.Context, fn func() error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.conn == nil {
		return errors.New("database handle is closed")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if done := ctx.Done(); done != nil {
		_ = h.conn.SetInterrupt(done)
		defer h.conn.SetInterrupt(nil)
	}
	err := fn()
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// quotaCheckLocked verifies the directory size after a write.
func (h *extDBHandle) quotaCheckLocked() error {
	// Checkpoint the WAL before measuring so temporary WAL pages do not
	// accumulate and quota violations reflect persistent data.
	if !h.inTx {
		_ = execInternal(h.conn, "PRAGMA wal_checkpoint(TRUNCATE)")
	}
	if extDBDirSize(h.dir) > h.quota {
		return fmt.Errorf("database quota exceeded (max %d bytes)", h.quota)
	}
	return nil
}

// Exec runs one non-query statement with positional parameters.
func (h *extDBHandle) Exec(ctx context.Context, query string, args []any) (int64, int64, error) {
	var changes, lastID int64
	err := h.withConn(ctx, func() error {
		stmt, err := h.prepareUserStmt(ctx, query, args)
		if err != nil {
			return err
		}
		defer func() { _ = stmt.Finalize() }()
		hasRow, err := stmt.Step()
		if err != nil {
			return err
		}
		if hasRow {
			return errors.New("statement returned rows; use db.query")
		}
		changes = int64(h.conn.Changes())
		lastID = h.conn.LastInsertRowID()
		return h.quotaCheckLocked()
	})
	return changes, lastID, err
}

// estimateRowBytes approximates one row contribution to the result limit.
func estimateRowBytes(row map[string]any) int {
	total := len(row) * 16
	for key, value := range row {
		total += len(key)
		switch v := value.(type) {
		case string:
			total += len(v)
		case []byte:
			total += len(v)
		default:
			total += 8
		}
	}
	return total
}

// Query runs one row-returning statement, capped by maxRows and result size.
func (h *extDBHandle) Query(ctx context.Context, query string, args []any, maxRows int) ([]map[string]any, error) {
	if maxRows <= 0 {
		maxRows = extDBDefaultMaxRows
	}
	if maxRows > extDBMaxRows {
		maxRows = extDBMaxRows
	}
	var rows []map[string]any
	err := h.withConn(ctx, func() error {
		stmt, err := h.prepareUserStmt(ctx, query, args)
		if err != nil {
			return err
		}
		defer func() { _ = stmt.Finalize() }()
		count := stmt.ColumnCount()
		columns := make([]string, count)
		for i := 0; i < count; i++ {
			columns[i] = stmt.ColumnName(i)
		}
		totalBytes := 0
		for {
			hasRow, err := stmt.Step()
			if err != nil {
				return err
			}
			if !hasRow {
				break
			}
			if len(rows) >= maxRows {
				return fmt.Errorf("row limit %d exceeded; add LIMIT", maxRows)
			}
			row := make(map[string]any, count)
			for i := 0; i < count; i++ {
				if stmt.ColumnIsNull(i) {
					continue
				}
				var value any
				switch stmt.ColumnType(i) {
				case sqlite.TypeInteger:
					value = stmt.ColumnInt64(i)
				case sqlite.TypeFloat:
					value = stmt.ColumnFloat(i)
				case sqlite.TypeText:
					value = stmt.ColumnText(i)
				case sqlite.TypeBlob:
					n := stmt.ColumnLen(i)
					buf := make([]byte, n)
					if n > 0 {
						stmt.ColumnBytes(i, buf)
					}
					value = buf
				}
				if value != nil {
					row[columns[i]] = value
				}
			}
			totalBytes += estimateRowBytes(row)
			if totalBytes > extDBMaxResultBytes {
				return fmt.Errorf("result exceeds %d bytes; add LIMIT", extDBMaxResultBytes)
			}
			rows = append(rows, row)
		}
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

// Begin starts an immediate transaction.
func (h *extDBHandle) Begin(ctx context.Context) error {
	return h.withConn(ctx, func() error {
		if h.inTx || !h.conn.AutocommitEnabled() {
			return errors.New("transaction already active")
		}
		if err := execInternal(h.conn, "BEGIN IMMEDIATE"); err != nil {
			return err
		}
		h.inTx = true
		return nil
	})
}

// Commit commits the active transaction.
func (h *extDBHandle) Commit(ctx context.Context) error {
	return h.withConn(ctx, func() error {
		if !h.inTx {
			return errors.New("no active transaction")
		}
		err := execInternal(h.conn, "COMMIT")
		if err == nil {
			h.inTx = false
		}
		if err != nil {
			return err
		}
		return h.quotaCheckLocked()
	})
}

// Rollback rolls back the active transaction.
func (h *extDBHandle) Rollback(ctx context.Context) error {
	return h.withConn(ctx, func() error {
		if !h.inTx {
			return errors.New("no active transaction")
		}
		err := execInternal(h.conn, "ROLLBACK")
		h.inTx = false
		return err
	})
}

// UserVersion returns PRAGMA user_version.
func (h *extDBHandle) UserVersion(ctx context.Context) (int64, error) {
	var version int64
	err := h.withConn(ctx, func() error {
		value, err := queryInternalInt(h.conn, "PRAGMA user_version")
		if err != nil {
			return err
		}
		version = value
		return nil
	})
	return version, err
}

// SetUserVersion sets PRAGMA user_version (0..MaxInt32).
func (h *extDBHandle) SetUserVersion(ctx context.Context, version int64) error {
	if version < 0 || version > extDBUserVersionMax {
		return fmt.Errorf("user_version must be 0..%d", extDBUserVersionMax)
	}
	return h.withConn(ctx, func() error {
		return setPragmaInt(h.conn, "user_version", version)
	})
}

// Close closes the connection and marks the handle closed.
func (h *extDBHandle) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	if h.inTx && h.conn != nil {
		_ = execInternal(h.conn, "ROLLBACK")
		h.inTx = false
	}
	h.closed = true
	if h.conn == nil {
		return nil
	}
	err := h.conn.Close()
	h.conn = nil
	return err
}

// EOF: "ext_db.go"
