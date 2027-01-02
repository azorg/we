// File: "open_unix.go"

//go:build unix

package idxstore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"zombiezen.com/go/sqlite"
)

// modeSticky is the sticky bit of a directory mode.
const modeSticky = 0o1000

// fileID identifies a validated database file by device and inode.
type fileID struct {
	dev uint64
	ino uint64
}

// openPlatformConn validates the private store directory chain
// descriptor-bound, prepares the database file with O_NOFOLLOW and opens the
// SQLite connection. Missing components are created only when requested.
func openPlatformConn(baseDir, rootHash, providerID string, create bool) (*sqlite.Conn, error) {
	basefd, err := openBaseDir(baseDir, create)
	if err != nil {
		return nil, err
	}
	rootfd, err := ensureRootDir(basefd, baseDir, rootHash, create)
	_ = syscall.Close(basefd)
	if err != nil {
		return nil, err
	}
	defer func() { _ = syscall.Close(rootfd) }()
	dbName := providerID + ".sqlite"
	dbPath := filepath.Join(baseDir, rootHash, dbName)
	if err := validateSidecars(dbPath); err != nil {
		return nil, err
	}
	want, err := prepareDBFile(rootfd, baseDir, rootHash, dbName, create)
	if err != nil {
		return nil, err
	}
	conn, err := sqlite.OpenConn(dbPath, sqlite.OpenReadWrite)
	if err != nil {
		return nil, mapSQLError(err)
	}
	if err := verifyDBFile(rootfd, baseDir, rootHash, dbName, want); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// openBaseDir validates or creates the absolute base directory chain without
// following symlinks and returns a descriptor for the final directory.
func openBaseDir(baseDir string, create bool) (int, error) {
	if !filepath.IsAbs(baseDir) {
		return -1, fmt.Errorf("%w: base directory is not absolute", ErrInvalidPath)
	}
	clean := filepath.Clean(baseDir)
	if filepath.Dir(clean) == clean {
		return -1, fmt.Errorf("%w: refusing filesystem root as base directory", ErrBoundary)
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, &os.PathError{Op: "open", Path: "/", Err: err}
	}
	components := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	cur := "/"
	// #nosec G115 -- EUID is a non-negative 32-bit Linux UID
	euid := uint32(os.Geteuid())
	for i, comp := range components {
		if comp == "" || comp == "." || comp == ".." {
			_ = syscall.Close(fd)
			return -1, fmt.Errorf("%w: invalid store directory component", ErrBoundary)
		}
		isLast := i == len(components)-1
		cur = filepath.Join(cur, comp)
		flags := syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
		nfd, oerr := syscall.Openat(fd, comp, flags, 0)
		if errors.Is(oerr, syscall.ENOENT) {
			if !create {
				_ = syscall.Close(fd)
				return -1, errStoreMissing
			}
			if merr := syscall.Mkdirat(fd, comp, 0o700); merr != nil && !errors.Is(merr, syscall.EEXIST) {
				_ = syscall.Close(fd)
				return -1, &os.PathError{Op: "mkdir", Path: cur, Err: merr}
			}
			if cerr := syscall.Fchmodat(fd, comp, 0o700, 0); cerr != nil {
				_ = syscall.Close(fd)
				return -1, &os.PathError{Op: "chmod", Path: cur, Err: cerr}
			}
			nfd, oerr = syscall.Openat(fd, comp, flags, 0)
		}
		if oerr != nil {
			symlink := false
			if li, lerr := os.Lstat(cur); lerr == nil && li.Mode()&os.ModeSymlink != 0 {
				symlink = true
			}
			_ = syscall.Close(fd)
			if symlink || errors.Is(oerr, syscall.ELOOP) {
				return -1, fmt.Errorf("%w: symlink in store directory chain", ErrSymlink)
			}
			if errors.Is(oerr, syscall.ENOTDIR) {
				return -1, fmt.Errorf("%w: store path is not a directory", ErrBoundary)
			}
			return -1, &os.PathError{Op: "open", Path: cur, Err: oerr}
		}
		var st syscall.Stat_t
		if ferr := syscall.Fstat(nfd, &st); ferr != nil {
			_ = syscall.Close(nfd)
			_ = syscall.Close(fd)
			return -1, &os.PathError{Op: "fstat", Path: cur, Err: ferr}
		}
		if err := validateDirStat(st, isLast, euid); err != nil {
			_ = syscall.Close(nfd)
			_ = syscall.Close(fd)
			return -1, err
		}
		_ = syscall.Close(fd)
		fd = nfd
	}
	return fd, nil
}

// validateDirStat enforces type, ownership and mode policy for one directory
// component. Ancestors may be root- or user-owned and must not be writable by
// other users without a sticky bit; the final private directory must be owned
// by the current user with mode 0700.
func validateDirStat(st syscall.Stat_t, isLast bool, euid uint32) error {
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return fmt.Errorf("%w: store path is not a directory", ErrBoundary)
	}
	uid := uint32(st.Uid)
	perm := uint32(st.Mode) & 0o777
	if isLast {
		if uid != euid {
			return fmt.Errorf("%w: store directory owner %d, want %d", ErrBoundary, uid, euid)
		}
		if perm != 0o700 {
			return fmt.Errorf("%w: store directory mode %04o, want 0700", ErrBoundary, perm)
		}
		return nil
	}
	if uid != euid && uid != 0 {
		return fmt.Errorf("%w: store ancestor owner %d is untrusted", ErrBoundary, uid)
	}
	if perm&0o022 != 0 {
		if uint32(st.Mode)&modeSticky != 0 {
			if uid != 0 && uid != euid {
				return fmt.Errorf("%w: shared sticky ancestor has untrusted owner", ErrBoundary)
			}
			return nil
		}
		if perm&0o002 != 0 {
			return fmt.Errorf("%w: world-writable store ancestor without sticky bit", ErrBoundary)
		}
		if uid != euid {
			return fmt.Errorf("%w: group-writable store ancestor owned by another user", ErrBoundary)
		}
	}
	return nil
}

// ensureRootDir validates or creates the per-root directory below basefd and
// returns its descriptor.
func ensureRootDir(basefd int, baseDir, rootHash string, create bool) (int, error) {
	flags := syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
	nfd, err := syscall.Openat(basefd, rootHash, flags, 0)
	if errors.Is(err, syscall.ENOENT) {
		if !create {
			return -1, errStoreMissing
		}
		if merr := syscall.Mkdirat(basefd, rootHash, 0o700); merr != nil && !errors.Is(merr, syscall.EEXIST) {
			return -1, &os.PathError{Op: "mkdir", Path: rootHash, Err: merr}
		}
		if cerr := syscall.Fchmodat(basefd, rootHash, 0o700, 0); cerr != nil {
			return -1, &os.PathError{Op: "chmod", Path: rootHash, Err: cerr}
		}
		nfd, err = syscall.Openat(basefd, rootHash, flags, 0)
	}
	if err != nil {
		symlink := false
		if li, lerr := os.Lstat(filepath.Join(baseDir, rootHash)); lerr == nil && li.Mode()&os.ModeSymlink != 0 {
			symlink = true
		}
		if symlink || errors.Is(err, syscall.ELOOP) {
			return -1, fmt.Errorf("%w: symlink at store root directory", ErrSymlink)
		}
		if errors.Is(err, syscall.ENOTDIR) {
			return -1, fmt.Errorf("%w: store root path is not a directory", ErrBoundary)
		}
		return -1, &os.PathError{Op: "open", Path: rootHash, Err: err}
	}
	var st syscall.Stat_t
	if ferr := syscall.Fstat(nfd, &st); ferr != nil {
		_ = syscall.Close(nfd)
		return -1, &os.PathError{Op: "fstat", Path: rootHash, Err: ferr}
	}
	// #nosec G115 -- EUID is a non-negative 32-bit Linux UID
	if err := validateDirStat(st, true, uint32(os.Geteuid())); err != nil {
		_ = syscall.Close(nfd)
		return -1, err
	}
	return nfd, nil
}

// prepareDBFile validates or creates the database file inside dirfd with
// O_NOFOLLOW, enforces ownership and mode 0600, and returns its identity.
func prepareDBFile(dirfd int, baseDir, rootHash, dbName string, create bool) (fileID, error) {
	full := filepath.Join(baseDir, rootHash, dbName)
	if li, lerr := os.Lstat(full); lerr == nil {
		if li.Mode()&os.ModeSymlink != 0 {
			return fileID{}, fmt.Errorf("%w: store database is a symlink", ErrSymlink)
		}
		if !li.Mode().IsRegular() {
			return fileID{}, fmt.Errorf("%w: store database is not a regular file", ErrBoundary)
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return fileID{}, fmt.Errorf("%w: stat store database: %v", ErrBoundary, lerr)
	}
	flags := syscall.O_RDWR | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
	if create {
		flags |= syscall.O_CREAT
	}
	fd, err := syscall.Openat(dirfd, dbName, flags, 0o600)
	if err != nil {
		if !create && errors.Is(err, syscall.ENOENT) {
			return fileID{}, errStoreMissing
		}
		symlink := false
		if li, lerr := os.Lstat(full); lerr == nil && li.Mode()&os.ModeSymlink != 0 {
			symlink = true
		}
		if symlink || errors.Is(err, syscall.ELOOP) {
			return fileID{}, fmt.Errorf("%w: store database is a symlink", ErrSymlink)
		}
		return fileID{}, &os.PathError{Op: "open", Path: dbName, Err: err}
	}
	defer func() { _ = syscall.Close(fd) }()
	var st syscall.Stat_t
	if ferr := syscall.Fstat(fd, &st); ferr != nil {
		return fileID{}, &os.PathError{Op: "fstat", Path: dbName, Err: ferr}
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return fileID{}, fmt.Errorf("%w: store database is not a regular file", ErrBoundary)
	}
	// #nosec G115 -- Linux UID is a 32-bit unsigned value
	if uint32(st.Uid) != uint32(os.Geteuid()) {
		return fileID{}, fmt.Errorf("%w: store database is owned by another user", ErrBoundary)
	}
	if st.Nlink != 1 {
		return fileID{}, fmt.Errorf("%w: store database has extra hard links", ErrBoundary)
	}
	if cerr := syscall.Fchmod(fd, 0o600); cerr != nil {
		return fileID{}, &os.PathError{Op: "chmod", Path: dbName, Err: cerr}
	}
	return fileID{dev: uint64(st.Dev), ino: uint64(st.Ino)}, nil
}

// verifyDBFile revalidates the root directory and database file identities
// after SQLite opened the file by path.
func verifyDBFile(dirfd int, baseDir, rootHash, dbName string, want fileID) error {
	var dst syscall.Stat_t
	if err := syscall.Fstat(dirfd, &dst); err != nil {
		return fmt.Errorf("%w: stat store directory: %v", ErrBoundary, err)
	}
	dirPath := filepath.Join(baseDir, rootHash)
	dinfo, err := os.Lstat(dirPath)
	if err != nil {
		return fmt.Errorf("%w: stat store directory: %v", ErrBoundary, err)
	}
	dsys, ok := dinfo.Sys().(*syscall.Stat_t)
	if !ok || dinfo.Mode()&os.ModeSymlink != 0 || !dinfo.IsDir() {
		return fmt.Errorf("%w: store directory changed during open", ErrBoundary)
	}
	if uint64(dsys.Dev) != uint64(dst.Dev) || uint64(dsys.Ino) != uint64(dst.Ino) {
		return fmt.Errorf("%w: store directory identity changed", ErrBoundary)
	}
	full := filepath.Join(dirPath, dbName)
	li, err := os.Lstat(full)
	if err != nil {
		return fmt.Errorf("%w: stat store database: %v", ErrBoundary, err)
	}
	if li.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: store database is a symlink", ErrSymlink)
	}
	if !li.Mode().IsRegular() {
		return fmt.Errorf("%w: store database is not a regular file", ErrBoundary)
	}
	sys, ok := li.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("%w: stat store database", ErrBoundary)
	}
	if uint64(sys.Dev) != want.dev || uint64(sys.Ino) != want.ino {
		return fmt.Errorf("%w: store database identity changed during open", ErrBoundary)
	}
	// #nosec G115 -- Linux UID is a 32-bit unsigned value
	if uint32(sys.Uid) != uint32(os.Geteuid()) {
		return fmt.Errorf("%w: store database is owned by another user", ErrBoundary)
	}
	return nil
}

// validateSidecars rejects symlinked, non-regular or foreign-owned SQLite
// sidecar files before SQLite can open them.
func validateSidecars(dbPath string) error {
	// #nosec G115 -- EUID is a non-negative 32-bit Linux UID
	// #nosec G115 -- EUID is a non-negative 32-bit Linux UID
	euid := uint32(os.Geteuid())
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		info, err := os.Lstat(dbPath + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: stat store sidecar: %v", ErrBoundary, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: store sidecar is a symlink", ErrSymlink)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: store sidecar is not a regular file", ErrBoundary)
		}
		sys, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("%w: stat store sidecar", ErrBoundary)
		}
		if uint32(sys.Uid) != euid {
			return fmt.Errorf("%w: store sidecar is owned by another user", ErrBoundary)
		}
	}
	return nil
}

// EOF: "open_unix.go"
