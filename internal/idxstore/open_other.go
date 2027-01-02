// File: "open_other.go"

//go:build !unix

package idxstore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"zombiezen.com/go/sqlite"
)

// openPlatformConn validates the private store directory chain
// and database file with Lstat-based checks and opens the SQLite connection.
// Missing components are created only when requested.
func openPlatformConn(baseDir, rootHash, providerID string, create bool) (*sqlite.Conn, error) {
	if err := ensureDirPortable(baseDir, create); err != nil {
		return nil, err
	}
	dir := filepath.Join(baseDir, rootHash)
	if err := ensureDirPortable(dir, create); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dir, providerID+".sqlite")
	if err := validateSidecarsPortable(dbPath); err != nil {
		return nil, err
	}
	if err := prepareFilePortable(dbPath, create); err != nil {
		return nil, err
	}
	before, err := os.Lstat(dbPath)
	if err != nil {
		return nil, fmt.Errorf("%w: stat store database: %v", ErrBoundary, err)
	}
	conn, err := sqlite.OpenConn(dbPath, sqlite.OpenReadWrite)
	if err != nil {
		return nil, mapSQLError(err)
	}
	after, err := os.Lstat(dbPath)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("%w: stat store database: %v", ErrBoundary, err)
	}
	if after.Mode()&os.ModeSymlink != 0 || !after.Mode().IsRegular() || !os.SameFile(before, after) {
		_ = conn.Close()
		return nil, fmt.Errorf("%w: store database changed during open", ErrBoundary)
	}
	return conn, nil
}

// ensureDirPortable validates or creates an absolute directory chain with
// Lstat checks and mode 0700 for directories it creates.
func ensureDirPortable(path string, create bool) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%w: base directory is not absolute", ErrInvalidPath)
	}
	clean := filepath.Clean(path)
	if filepath.Dir(clean) == clean {
		return fmt.Errorf("%w: refusing filesystem root as base directory", ErrBoundary)
	}
	vol := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, vol)
	rest = strings.TrimPrefix(rest, string(filepath.Separator))
	cur := vol
	if cur == "" {
		cur = string(filepath.Separator)
	}
	for _, part := range strings.Split(rest, string(filepath.Separator)) {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("%w: invalid store directory component", ErrBoundary)
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			if !create {
				return errStoreMissing
			}
			if merr := os.Mkdir(cur, 0o700); merr != nil && !errors.Is(merr, os.ErrExist) {
				return &os.PathError{Op: "mkdir", Path: cur, Err: merr}
			}
			_ = os.Chmod(cur, 0o700)
			info, err = os.Lstat(cur)
		}
		if err != nil {
			return fmt.Errorf("%w: stat store directory: %v", ErrBoundary, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink in store directory chain", ErrSymlink)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: store path is not a directory", ErrBoundary)
		}
	}
	return nil
}

// O_NOFOLLOW is not defined on non-Unix platforms; the portable path relies on
// an Lstat chain check and exclusive O_EXCL creation instead.
const O_NOFOLLOW = 0

// prepareFilePortable validates or creates the database file without
// following a final symlink.
func prepareFilePortable(path string, create bool) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return errStoreMissing
		}
		createFlags := os.O_RDWR | os.O_CREATE | os.O_EXCL | O_NOFOLLOW
		f, cerr := os.OpenFile(path, createFlags, 0o600)
		if cerr != nil {
			return fmt.Errorf("%w: create store database: %v", ErrBoundary, cerr)
		}
		if serr := f.Close(); serr != nil {
			return &os.PathError{Op: "close", Path: filepath.Base(path), Err: serr}
		}
		_ = os.Chmod(path, 0o600)
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: stat store database: %v", ErrBoundary, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: store database is a symlink", ErrSymlink)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: store database is not a regular file", ErrBoundary)
	}
	f, oerr := os.OpenFile(path, os.O_RDWR|O_NOFOLLOW, 0)
	if oerr != nil {
		return fmt.Errorf("%w: open store database: %v", ErrBoundary, oerr)
	}
	if cerr := f.Close(); cerr != nil {
		return &os.PathError{Op: "close", Path: filepath.Base(path), Err: cerr}
	}
	_ = os.Chmod(path, 0o600)
	return nil
}

// validateSidecarsPortable rejects symlinked or non-regular sidecar files.
func validateSidecarsPortable(dbPath string) error {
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
	}
	return nil
}

// EOF: "open_other.go"
