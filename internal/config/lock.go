// File: "lock.go"

package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/azorg/cterm/pkg/yconf"
)

// configLockDir returns the dedicated directory for configuration write locks.
// For path <dir>/<file> it is <dir>/lock.
func configLockDir(path string) string {
	return filepath.Join(filepath.Dir(path), "lock")
}

// withConfigLock runs fn while holding the exclusive configuration write lock
// located at <dir>/lock/<file>.lock, and cleans up legacy lock files left in
// the configuration directory by older versions.
func withConfigLock(path string, fn func() error) error {
	if path == "" {
		return yconf.ErrEmptyFileName
	}
	lockDir := configLockDir(path)
	if err := os.MkdirAll(lockDir, AgentDirPerm); err != nil {
		return fmt.Errorf("config lock: create dir: %w", err)
	}
	lockBase := filepath.Join(lockDir, filepath.Base(path))
	return yconf.WithLock(lockBase, func() error {
		removeLegacyConfigLocks(path)
		return fn()
	})
}

// removeLegacyConfigLocks removes best-effort lock markers left next to
// configuration files by older versions. It only removes regular files and
// symlinks, never directories or special files.
func removeLegacyConfigLocks(path string) {
	dir := filepath.Dir(path)
	names := []string{
		filepath.Base(path),
		ConfigFileName, ConfigAltYAMLName, ConfigJSONName,
		ModelsFileName, ModelsAltYAMLName, ModelsJSONName,
	}
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" || name == "." || name == string(filepath.Separator) || seen[name] {
			continue
		}
		seen[name] = true
		for _, suffix := range []string{".lock", ".lock.held"} {
			legacy := filepath.Join(dir, name+suffix)
			if legacy == path {
				continue
			}
			fi, err := os.Lstat(legacy)
			if err != nil {
				continue
			}
			if fi.IsDir() || (fi.Mode()&os.ModeType != 0 && fi.Mode()&os.ModeSymlink == 0) {
				continue
			}
			_ = os.Remove(legacy)
		}
	}
}

// resolveConfigWriteTarget validates the configuration file path and returns
// the actual file to replace, whether it exists, its permissions and current
// contents. Symlinks are followed for non-root users (preserving the link);
// directories and special files are rejected.
func resolveConfigWriteTarget(path string) (target string, exists bool, mode os.FileMode, data []byte, err error) {
	fi, lerr := os.Lstat(path)
	if errors.Is(lerr, os.ErrNotExist) {
		return path, false, yconf.FILE_MODE, nil, nil
	}
	if lerr != nil {
		return "", false, 0, nil, lerr
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		if os.Geteuid() == 0 {
			return "", false, 0, nil, fmt.Errorf("config %q: refusing to write through symlink as root", path)
		}
		resolved, rerr := filepath.EvalSymlinks(path)
		if rerr != nil {
			return "", false, 0, nil, fmt.Errorf("config %q: resolve symlink: %w", path, rerr)
		}
		fi, lerr = os.Stat(resolved)
		if lerr != nil {
			return "", false, 0, nil, lerr
		}
		if !fi.Mode().IsRegular() {
			return "", false, 0, nil, fmt.Errorf("config %q: target %q is not a regular file", path, resolved)
		}
		data, lerr = os.ReadFile(resolved)
		if lerr != nil {
			return "", false, 0, nil, lerr
		}
		return resolved, true, fi.Mode().Perm(), data, nil
	}
	if fi.IsDir() {
		return "", false, 0, nil, fmt.Errorf("config %q is a directory", path)
	}
	if !fi.Mode().IsRegular() {
		return "", false, 0, nil, fmt.Errorf("config %q is not a regular file", path)
	}
	// #nosec G304 -- config lock/working path under the fixed config directory
	data, lerr = os.ReadFile(path)
	if lerr != nil {
		return "", false, 0, nil, lerr
	}
	return path, true, fi.Mode().Perm(), data, nil
}

// updateConfigFileLocked rewrites or migrates a configuration file while the
// caller holds the lock in <dir>/lock/<file>.lock. yconf computes the result
// on a private work copy inside the lock directory so yconf's own lock marker
// stays in lock/ and is removed with the work directory.
func updateConfigFileLocked(cfg any, path string, backup bool, docs yconf.DocComments, migrate bool) error {
	target, exists, mode, original, err := resolveConfigWriteTarget(path)
	if err != nil {
		return err
	}
	lockDir := configLockDir(path)
	workDir, err := os.MkdirTemp(lockDir, ".work-*")
	if err != nil {
		return fmt.Errorf("config: prepare write %s: %w", path, err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	workPath := filepath.Join(workDir, filepath.Base(path))
	if exists {
		if err := os.WriteFile(workPath, original, 0o600); err != nil {
			return fmt.Errorf("config: prepare write %s: %w", path, err)
		}
	}
	if migrate {
		err = yconf.MigrateCommented(cfg, workPath, false, docs)
	} else {
		err = yconf.RewriteCommented(cfg, workPath, false, docs)
	}
	if err != nil {
		return err
	}
	// #nosec G304 -- config lock/working path under the fixed config directory
	out, err := os.ReadFile(workPath)
	if err != nil {
		return fmt.Errorf("config: read prepared %s: %w", path, err)
	}
	if exists && bytes.Equal(out, original) {
		return nil
	}
	if mode == 0 {
		mode = yconf.FILE_MODE
	}
	if backup && exists {
		if err := atomicWriteConfig(path+".bak", original, mode, target); err != nil {
			return fmt.Errorf("config: backup %s: %w", path, err)
		}
	}
	if err := atomicWriteConfig(target, out, mode, target); err != nil {
		return fmt.Errorf("config: write %s: %w", target, err)
	}
	return nil
}

// atomicWriteConfig writes data to filename atomically via a private temp file
// in the same directory, preserving owner (best-effort from ownerSource) and
// permissions and fsyncing the directory after rename.
func atomicWriteConfig(filename string, data []byte, mode os.FileMode, ownerSource string) error {
	if mode == 0 {
		mode = ConfigFilePerm
	}
	dir := filepath.Dir(filename)
	base := filepath.Base(filename)
	f, err := os.CreateTemp(dir, "."+base+"-*.tmp")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if ownerSource == "" {
		ownerSource = filename
	}
	preserveConfigOwner(f, ownerSource)
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, filename); err != nil {
		return err
	}
	cleanup = false
	syncConfigDir(dir)
	return nil
}

// EOF: "lock.go"
