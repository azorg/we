// File: "store_other.go"

//go:build !linux

package idx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

// portableStore implements storeHandle for non-Linux platforms. Native
// Windows ACL/reparse-point acceptance remains a separate plan (D-283); the
// Wine-tested profile still rejects final symlinks and non-regular files and
// enforces the same size and journal-mode limits.
type portableStore struct {
	dirPath string
	dbName  string
	dbPath  string
	conn    *sqlite.Conn
	mode    storeMode
	created bool
	info    os.FileInfo
	closed  bool
}

// openStoreHandle opens the SQLite store with portable path checks.
func openStoreHandle(root string, mode storeMode) (storeHandle, error) {
	dbPath, err := CachePath(root)
	if err != nil {
		return nil, err
	}
	dirPath := filepath.Dir(dbPath)
	dbName := filepath.Base(dbPath)
	if dbName == "" || strings.ContainsAny(dbName, `/\`) {
		return nil, fmt.Errorf("%w: invalid store database name", errStoreBoundary)
	}
	if err := openStoreDirPortable(dirPath, mode == storeWrite); err != nil {
		return nil, err
	}
	h := &portableStore{dirPath: dirPath, dbName: dbName, dbPath: dbPath, mode: mode}
	ok := false
	defer func() {
		if !ok {
			_ = h.Close()
		}
	}()
	if err := h.prepareDatabase(); err != nil {
		return nil, err
	}
	ok = true
	return h, nil
}

// openStoreDirPortable validates or creates the private store directory
// without following final symlinks in its component chain.
func openStoreDirPortable(path string, create bool) error {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return fmt.Errorf("%w: cache directory path is not absolute", errStoreBoundary)
	}
	vol := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, vol)
	rest = strings.TrimPrefix(rest, string(filepath.Separator))
	if rest == "" || rest == "." {
		return fmt.Errorf("%w: refusing filesystem root as store directory", errStoreBoundary)
	}
	cur := vol
	if cur == "" {
		cur = string(filepath.Separator)
	}
	for _, part := range strings.Split(rest, string(filepath.Separator)) {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("%w: invalid store directory component", errStoreBoundary)
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			if !create {
				return fmt.Errorf("%w: %s", errStoreMissing, path)
			}
			if err := os.Mkdir(cur, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
				return &os.PathError{Op: "mkdir", Path: cur, Err: err}
			}
			info, err = os.Lstat(cur)
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink in store directory chain: %s", errStoreBoundary, cur)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: store path is not a directory: %s", errStoreBoundary, cur)
		}
	}
	return nil
}

// storeFileState validates one database or sidecar file path.
func storeFileState(path string, allowMissing bool) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if allowMissing {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: %s", errStoreMissing, path)
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: store file is not a regular file: %s", errStoreBoundary, filepath.Base(path))
	}
	if info.Size() < 0 || info.Size() > storeMaxBytes {
		return nil, fmt.Errorf("%w: store file size %d exceeds limit %d: %s",
			errStoreBoundary, info.Size(), storeMaxBytes, filepath.Base(path))
	}
	return info, nil
}

// createExclusivePortable creates the database file without replacing an existing object.
func (h *portableStore) createExclusivePortable() error {
	// #nosec G304 -- store path is validated by storeFileState and opening it with O_NOFOLLOW
	f, err := os.OpenFile(h.dbPath, os.O_RDWR|os.O_CREATE|os.O_EXCL|O_NOFOLLOW, 0o600)
	if err != nil {
		return fmt.Errorf("%w: create %s: %v", errStoreBoundary, h.dbPath, err)
	}
	if err := f.Close(); err != nil {
		return &os.PathError{Op: "close", Path: h.dbPath, Err: err}
	}
	return nil
}

// prepareDatabase validates the database and sidecars, creates or opens it.
func (h *portableStore) prepareDatabase() error {
	info, err := storeFileState(h.dbPath, true)
	if err != nil {
		return err
	}
	if info == nil {
		if h.mode == storeRead {
			return fmt.Errorf("%w: %s", errStoreMissing, h.dbPath)
		}
		if err := h.createExclusivePortable(); err != nil {
			return err
		}
		info, err = storeFileState(h.dbPath, false)
		if err != nil {
			return err
		}
		h.created = true
	} else if link, lerr := os.Lstat(h.dbPath); lerr == nil && link.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", errStoreDatabaseLink, h.dbPath)
	}
	journalPath := h.dbPath + "-journal"
	journalInfo, err := storeFileState(journalPath, true)
	if err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		si, serr := storeFileState(h.dbPath+suffix, true)
		if serr != nil {
			return serr
		}
		if si != nil {
			return fmt.Errorf("%w: WAL mode sidecar is not allowed: %s", errStoreBoundary, h.dbName+suffix)
		}
	}
	total := info.Size()
	if journalInfo != nil {
		total += journalInfo.Size()
	}
	if total > storeMaxBytes {
		return fmt.Errorf("%w: store exceeds size limit %d", errStoreBoundary, storeMaxBytes)
	}
	flags := sqlite.OpenReadOnly
	if h.mode == storeWrite {
		flags = sqlite.OpenReadWrite
	}
	conn, err := sqlite.OpenConn(h.dbPath, flags)
	if err != nil {
		return normalizeStoreErr(err)
	}
	h.conn = conn
	conn.SetBusyTimeout(storeBusyTimeout)
	if err := snapshotExec(conn, `PRAGMA foreign_keys = ON`); err != nil {
		return normalizeStoreErr(err)
	}
	_ = snapshotExec(conn, `PRAGMA temp_store = MEMORY`)
	_ = snapshotExec(conn, `PRAGMA trusted_schema = OFF`)
	mode, err := storeJournalModeOther(conn)
	if err != nil {
		if h.mode == storeRead && storePrimaryCode(err) == sqlite.ResultReadOnly {
			return fmt.Errorf("%w: dirty snapshot journal present: %s", errStoreNeedsRecovery, filepath.Base(journalPath))
		}
		return normalizeStoreErr(err)
	}
	if mode != "delete" {
		return fmt.Errorf("%w: unsupported SQLite journal mode %q", errStoreBoundary, mode)
	}
	if h.mode == storeWrite {
		pages := storeMaxBytes / 4096
		if pages < 1 {
			pages = 1
		}
		if err := snapshotExec(conn, fmt.Sprintf(`PRAGMA max_page_count = %d`, pages)); err != nil {
			return normalizeStoreErr(err)
		}
		if err := snapshotExec(conn, fmt.Sprintf(`PRAGMA journal_size_limit = %d`, storeMaxBytes)); err != nil {
			return normalizeStoreErr(err)
		}
	}
	if journalInfo != nil {
		if err := sqlitex.Execute(conn, `SELECT count(*) FROM sqlite_master`, nil); err != nil {
			if h.mode == storeRead && storePrimaryCode(err) == sqlite.ResultReadOnly {
				return fmt.Errorf("%w: dirty snapshot journal present: %s", errStoreNeedsRecovery, filepath.Base(journalPath))
			}
			return normalizeStoreErr(err)
		}
	}
	after, err := storeFileState(h.dbPath, false)
	if err != nil {
		return err
	}
	if !os.SameFile(info, after) {
		return fmt.Errorf("%w: store database changed during open", errStoreBoundary)
	}
	h.info = after
	return nil
}

// storeJournalModeOther queries the current SQLite journal mode.
func storeJournalModeOther(conn *sqlite.Conn) (string, error) {
	mode := ""
	err := sqlitex.Execute(conn, `PRAGMA journal_mode`, &sqlitex.ExecOptions{
		ResultFunc: func(stmt *sqlite.Stmt) error {
			mode = strings.ToLower(stmt.ColumnText(0))
			return nil
		},
	})
	return mode, err
}

// Conn implements storeHandle.
func (h *portableStore) Conn() *sqlite.Conn { return h.conn }

// Path implements storeHandle.
func (h *portableStore) Path() string { return h.dbPath }

// CheckLimits revalidates file types, identity, sidecars and total size.
func (h *portableStore) CheckLimits() error {
	if h.closed {
		return fmt.Errorf("%w: store handle closed", errStoreBoundary)
	}
	info, err := storeFileState(h.dbPath, false)
	if err != nil {
		return err
	}
	if !os.SameFile(h.info, info) {
		return fmt.Errorf("%w: store database identity changed", errStoreBoundary)
	}
	total := info.Size()
	journal, err := storeFileState(h.dbPath+"-journal", true)
	if err != nil {
		return err
	}
	if journal != nil {
		total += journal.Size()
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		si, serr := storeFileState(h.dbPath+suffix, true)
		if serr != nil {
			return serr
		}
		if si != nil {
			return fmt.Errorf("%w: unsupported sidecar present: %s", errStoreBoundary, h.dbName+suffix)
		}
	}
	if total > storeMaxBytes {
		return fmt.Errorf("%w: store size %d exceeds limit %d", errStoreBoundary, total, storeMaxBytes)
	}
	return nil
}

// CleanupFailed removes a newly created empty database after a failed publish.
func (h *portableStore) CleanupFailed() error {
	if !h.created {
		return nil
	}
	if h.conn != nil {
		_ = h.conn.Close()
		h.conn = nil
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if info, err := os.Lstat(h.dbPath + suffix); err == nil && info != nil {
			return nil
		}
	}
	info, err := os.Lstat(h.dbPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		return err
	}
	return os.Remove(h.dbPath)
}

// Close closes the SQLite connection.
func (h *portableStore) Close() error {
	if h.closed {
		return nil
	}
	h.closed = true
	var errs []error
	if h.conn != nil {
		if err := h.conn.Close(); err != nil {
			errs = append(errs, err)
		}
		h.conn = nil
	}
	return errors.Join(errs...)
}

// EOF: "store_other.go"
