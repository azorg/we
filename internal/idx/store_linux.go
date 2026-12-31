// File: "store_linux.go"

//go:build linux

package idx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

// Linux open flags used for descriptor-bound checks (syscall lacks O_PATH).
const (
	linuxOPath     = 0x200000
	linuxONoFollow = 0x20000
	linuxODir      = 0x10000
	linuxOCloexec  = 0x80000
	linuxSticky    = 0o1000
)

// storeFileInfo is one descriptor-bound lstat result.
type storeFileInfo struct {
	exists bool
	dev    uint64
	ino    uint64
	mode   uint32
	uid    uint32
	nlink  uint64
	size   int64
}

// infoIsType reports whether the recorded mode has the given file type.
func (i storeFileInfo) infoIsType(t uint32) bool {
	return i.mode&syscall.S_IFMT == t
}

// perm returns the permission bits of the recorded mode.
func (i storeFileInfo) perm() uint32 {
	return i.mode & 0o777
}

// inspectAt performs lstat-like inspection relative to a directory descriptor.
func inspectAt(dirfd int, name string) (storeFileInfo, error) {
	fd, err := syscall.Openat(dirfd, name, linuxOPath|linuxONoFollow|linuxOCloexec, 0)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) {
			return storeFileInfo{}, nil
		}
		return storeFileInfo{}, &os.PathError{Op: "lstat", Path: name, Err: err}
	}
	defer func() { _ = syscall.Close(fd) }()
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return storeFileInfo{}, &os.PathError{Op: "fstat", Path: name, Err: err}
	}
	return storeFileInfo{
		exists: true, dev: uint64(st.Dev), ino: st.Ino, mode: st.Mode,
		uid: st.Uid, nlink: uint64(st.Nlink), size: st.Size,
	}, nil
}

// openStoreDir validates the whole directory chain without following links
// and returns an open descriptor for the final private directory.
func openStoreDir(path string, create bool) (int, error) {
	if !filepath.IsAbs(path) {
		return -1, fmt.Errorf("%w: cache directory path is not absolute", errStoreBoundary)
	}
	clean := filepath.Clean(path)
	if clean == "/" {
		return -1, fmt.Errorf("%w: refusing filesystem root as store directory", errStoreBoundary)
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|linuxODir|linuxOCloexec, 0)
	if err != nil {
		return -1, &os.PathError{Op: "open", Path: "/", Err: err}
	}
	components := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	curPath := "/"
	// #nosec G115 -- EUID is a non-negative 32-bit Linux UID
	euid := uint32(os.Geteuid())
	for i, comp := range components {
		if comp == "" || comp == "." || comp == ".." {
			_ = syscall.Close(fd)
			return -1, fmt.Errorf("%w: invalid store directory component", errStoreBoundary)
		}
		isLast := i == len(components)-1
		curPath = filepath.Join(curPath, comp)
		flags := syscall.O_RDONLY | linuxODir | linuxONoFollow | linuxOCloexec
		nfd, oerr := syscall.Openat(fd, comp, flags, 0)
		if oerr != nil && errors.Is(oerr, syscall.ENOENT) && create {
			if merr := syscall.Mkdirat(fd, comp, 0o700); merr != nil && !errors.Is(merr, syscall.EEXIST) {
				_ = syscall.Close(fd)
				return -1, &os.PathError{Op: "mkdir", Path: curPath, Err: merr}
			}
			// Fix umask-restricted creation before opening.
			if cerr := syscall.Fchmodat(fd, comp, 0o700, 0); cerr != nil && !isLast {
				_ = syscall.Close(fd)
				return -1, &os.PathError{Op: "chmod", Path: curPath, Err: cerr}
			}
			nfd, oerr = syscall.Openat(fd, comp, flags, 0)
		}
		if oerr != nil {
			symlink := false
			if si, ierr := inspectAt(fd, comp); ierr == nil && si.exists && si.infoIsType(syscall.S_IFLNK) {
				symlink = true
			}
			_ = syscall.Close(fd)
			if symlink {
				return -1, fmt.Errorf("%w: symlink in store directory chain: %s", errStoreBoundary, curPath)
			}
			if errors.Is(oerr, syscall.ENOTDIR) || errors.Is(oerr, syscall.EEXIST) {
				return -1, &os.PathError{Op: "mkdir", Path: curPath, Err: syscall.ENOTDIR}
			}
			if errors.Is(oerr, syscall.ELOOP) {
				return -1, fmt.Errorf("%w: symlink in store directory chain: %s", errStoreBoundary, curPath)
			}
			return -1, &os.PathError{Op: "open", Path: curPath, Err: oerr}
		}
		var st syscall.Stat_t
		if ferr := syscall.Fstat(nfd, &st); ferr != nil {
			_ = syscall.Close(nfd)
			_ = syscall.Close(fd)
			return -1, &os.PathError{Op: "fstat", Path: curPath, Err: ferr}
		}
		if err := validateStoreDirStat(st, curPath, isLast, euid); err != nil {
			_ = syscall.Close(nfd)
			_ = syscall.Close(fd)
			return -1, err
		}
		_ = syscall.Close(fd)
		fd = nfd
	}
	return fd, nil
}

// validateStoreDirStat enforces ownership and mode policy for one directory.
func validateStoreDirStat(st syscall.Stat_t, path string, isLast bool, euid uint32) error {
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return fmt.Errorf("%w: store path is not a directory: %s", errStoreBoundary, path)
	}
	perm := st.Mode & 0o777
	if isLast {
		if st.Uid != euid {
			return fmt.Errorf("%w: store directory owner %d, want %d: %s", errStoreBoundary, st.Uid, euid, path)
		}
		if perm != 0o700 {
			return fmt.Errorf("%w: store directory mode %04o, want 0700: %s", errStoreBoundary, perm, path)
		}
		return nil
	}
	if st.Uid != euid && st.Uid != 0 {
		return fmt.Errorf("%w: store ancestor owner %d is untrusted: %s", errStoreBoundary, st.Uid, path)
	}
	if perm&0o022 != 0 {
		if st.Mode&linuxSticky != 0 {
			if st.Uid != 0 && st.Uid != euid {
				return fmt.Errorf("%w: shared sticky ancestor has untrusted owner: %s", errStoreBoundary, path)
			}
		} else {
			if perm&0o002 != 0 {
				return fmt.Errorf("%w: world-writable store ancestor without sticky bit: %s", errStoreBoundary, path)
			}
			if st.Uid != euid {
				return fmt.Errorf("%w: group-writable store ancestor owned by another user: %s", errStoreBoundary, path)
			}
		}
	}
	return nil
}

// linuxStore implements storeHandle with descriptor-bound Linux checks.
type linuxStore struct {
	dirfd   int
	dirPath string
	dbName  string
	dbPath  string
	conn    *sqlite.Conn
	mode    storeMode
	created bool
	info    storeFileInfo
	closed  bool
}

// openStoreHandle opens the SQLite store for root with Linux boundary checks.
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
	dirfd, err := openStoreDir(dirPath, mode == storeWrite)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", errStoreMissing, dirPath)
		}
		return nil, err
	}
	h := &linuxStore{
		dirfd: dirfd, dirPath: dirPath, dbName: dbName, dbPath: dbPath, mode: mode,
	}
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

// validateStoreFile enforces owner, type, mode, link and size policy.
func validateStoreFile(info storeFileInfo, name string, euid uint32) error {
	if !info.infoIsType(syscall.S_IFREG) {
		return fmt.Errorf("%w: store file is not a regular file: %s", errStoreBoundary, name)
	}
	if info.uid != euid {
		return fmt.Errorf("%w: store file owner %d, want %d: %s", errStoreBoundary, info.uid, euid, name)
	}
	if info.perm() != 0o600 {
		return fmt.Errorf("%w: store file mode %04o, want 0600: %s", errStoreBoundary, info.perm(), name)
	}
	if info.nlink != 1 {
		return fmt.Errorf("%w: store file link count %d, want 1: %s", errStoreBoundary, info.nlink, name)
	}
	if info.size < 0 || info.size > storeMaxBytes {
		return fmt.Errorf("%w: store file size %d exceeds limit %d: %s", errStoreBoundary, info.size, storeMaxBytes, name)
	}
	return nil
}

// prepareDatabase validates the database and sidecars, creates/opens it safely.
func (h *linuxStore) prepareDatabase() error {
	// #nosec G115 -- EUID is a non-negative 32-bit Linux UID
	euid := uint32(os.Geteuid())
	info, err := inspectAt(h.dirfd, h.dbName)
	if err != nil {
		return err
	}
	switch {
	case !info.exists:
		if h.mode == storeRead {
			return fmt.Errorf("%w: %s", errStoreMissing, h.dbPath)
		}
		if err := h.createExclusive(); err != nil {
			return err
		}
		info, err = inspectAt(h.dirfd, h.dbName)
		if err != nil {
			return err
		}
		h.created = true
	case info.infoIsType(syscall.S_IFLNK):
		if h.mode == storeRead {
			return fmt.Errorf("%w: %w at store database path: %s", errStoreBoundary, errStoreDatabaseLink, h.dbPath)
		}
		if uerr := syscall.Unlinkat(h.dirfd, h.dbName); uerr != nil {
			return fmt.Errorf("%w: remove symlink at store database path: %v", errStoreBoundary, uerr)
		}
		if err := h.createExclusive(); err != nil {
			return err
		}
		info, err = inspectAt(h.dirfd, h.dbName)
		if err != nil {
			return err
		}
		h.created = true
	default:
		if err := validateStoreFile(info, h.dbName, euid); err != nil {
			return err
		}
	}
	journalName := h.dbName + "-journal"
	journalInfo, err := inspectAt(h.dirfd, journalName)
	if err != nil {
		return err
	}
	journalExists := false
	if journalInfo.exists {
		if err := validateStoreFile(journalInfo, journalName, euid); err != nil {
			return err
		}
		journalExists = true
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		si, serr := inspectAt(h.dirfd, h.dbName+suffix)
		if serr != nil {
			return serr
		}
		if si.exists {
			return fmt.Errorf("%w: WAL mode sidecar is not allowed: %s", errStoreBoundary, h.dbName+suffix)
		}
	}
	journalBytes := int64(0)
	if journalExists {
		journalBytes = journalInfo.size
	}
	if err := storeSizeError(info.size, journalBytes); err != nil {
		return err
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
	mode, err := storeJournalMode(conn)
	if err != nil {
		if h.mode == storeRead && storePrimaryCode(err) == sqlite.ResultReadOnly {
			return fmt.Errorf("%w: dirty snapshot journal present: %s", errStoreNeedsRecovery, journalName)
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
	if journalExists {
		// A journal may belong to an active writer (readers see the old
		// committed generation) or to a crashed writer. Force a read and let
		// SQLite report or recover according to the connection mode.
		if err := sqlitex.Execute(conn, `SELECT count(*) FROM sqlite_master`, nil); err != nil {
			if h.mode == storeRead && storePrimaryCode(err) == sqlite.ResultReadOnly {
				return fmt.Errorf("%w: dirty snapshot journal present: %s", errStoreNeedsRecovery, journalName)
			}
			return normalizeStoreErr(err)
		}
	}
	// Revalidate identity and policy after SQLite opened the file by name.
	after, err := inspectAt(h.dirfd, h.dbName)
	if err != nil {
		return err
	}
	if !after.exists || after.dev != info.dev || after.ino != info.ino {
		return fmt.Errorf("%w: store database changed during open", errStoreBoundary)
	}
	if err := validateStoreFile(after, h.dbName, euid); err != nil {
		return err
	}
	if err := verifyPathIdentity(h.dbPath, after); err != nil {
		return err
	}
	h.info = after
	return nil
}

// verifyPathIdentity confirms the path SQLite opened is the validated object.
func verifyPathIdentity(path string, want storeFileInfo) error {
	st, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("%w: stat database path: %v", errStoreBoundary, err)
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: database path is not a regular object", errStoreBoundary)
	}
	if uint64(sys.Dev) != want.dev || sys.Ino != want.ino {
		return fmt.Errorf("%w: database path identity mismatch", errStoreBoundary)
	}
	return nil
}

// createExclusive creates the database file with mode 0600 without following links.
func (h *linuxStore) createExclusive() error {
	fd, err := syscall.Openat(h.dirfd, h.dbName,
		syscall.O_RDWR|syscall.O_CREAT|syscall.O_EXCL|linuxONoFollow|linuxOCloexec, 0o600)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) {
			return fmt.Errorf("%w: %s", errStoreMissing, h.dbPath)
		}
		return fmt.Errorf("%w: create %s: %v", errStoreBoundary, h.dbPath, err)
	}
	if cerr := syscall.Fchmod(fd, 0o600); cerr != nil {
		_ = syscall.Close(fd)
		_ = syscall.Unlinkat(h.dirfd, h.dbName)
		return fmt.Errorf("%w: chmod %s: %v", errStoreBoundary, h.dbPath, cerr)
	}
	if cerr := syscall.Close(fd); cerr != nil {
		return &os.PathError{Op: "close", Path: h.dbPath, Err: cerr}
	}
	return nil
}

// storeJournalMode queries the current SQLite journal mode.
func storeJournalMode(conn *sqlite.Conn) (string, error) {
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
func (h *linuxStore) Conn() *sqlite.Conn { return h.conn }

// Path implements storeHandle.
func (h *linuxStore) Path() string { return h.dbPath }

// CheckLimits revalidates file modes, links, sidecars and combined size.
func (h *linuxStore) CheckLimits() error {
	if h.closed || h.dirfd < 0 {
		return fmt.Errorf("%w: store handle closed", errStoreBoundary)
	}
	// #nosec G115 -- EUID is a non-negative 32-bit Linux UID
	euid := uint32(os.Geteuid())
	info, err := inspectAt(h.dirfd, h.dbName)
	if err != nil {
		return err
	}
	if !info.exists {
		return fmt.Errorf("%w: store database disappeared", errStoreBoundary)
	}
	if err := validateStoreFile(info, h.dbName, euid); err != nil {
		return err
	}
	if info.dev != h.info.dev || info.ino != h.info.ino {
		return fmt.Errorf("%w: store database identity changed", errStoreBoundary)
	}
	journalBytes := int64(0)
	journal, err := inspectAt(h.dirfd, h.dbName+"-journal")
	if err != nil {
		return err
	}
	if journal.exists {
		if err := validateStoreFile(journal, h.dbName+"-journal", euid); err != nil {
			return err
		}
		journalBytes = journal.size
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		si, serr := inspectAt(h.dirfd, h.dbName+suffix)
		if serr != nil {
			return serr
		}
		if si.exists {
			return fmt.Errorf("%w: unsupported sidecar present: %s", errStoreBoundary, h.dbName+suffix)
		}
	}
	return storeSizeError(info.size, journalBytes)
}

// CleanupFailed removes a newly created empty database after a failed publish.
func (h *linuxStore) CleanupFailed() error {
	if !h.created {
		return nil
	}
	if h.conn != nil {
		_ = h.conn.Close()
		h.conn = nil
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if si, err := inspectAt(h.dirfd, h.dbName+suffix); err == nil && si.exists {
			return nil
		}
	}
	info, err := inspectAt(h.dirfd, h.dbName)
	if err != nil || !info.exists || info.size != 0 {
		return err
	}
	return syscall.Unlinkat(h.dirfd, h.dbName)
}

// Close closes the SQLite connection and the directory descriptor.
func (h *linuxStore) Close() error {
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
	if h.dirfd >= 0 {
		if err := syscall.Close(h.dirfd); err != nil {
			errs = append(errs, err)
		}
		h.dirfd = -1
	}
	return errors.Join(errs...)
}

// EOF: "store_linux.go"
