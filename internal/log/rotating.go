// File: "rotating.go"

package log

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// RotatingWriter appends bytes to dir/base with size/age/count rotation.
// Every write reopens the file under an inter-process lock, so concurrent
// `we` processes do not write to a renamed file after rotation.
type RotatingWriter struct {
	mu            sync.Mutex
	dir           string
	base          string
	rot           RotationConfig
	maxBytes      int64
	maxTotalBytes int64
	budgetRoot    string
	now           func() time.Time
}

// NewRotatingWriter creates a lazy rotating writer (no file before first write).
func NewRotatingWriter(dir, base string, rot RotationConfig) (*RotatingWriter, error) {
	return NewRotatingWriterBudget(dir, base, rot, dir)
}

// NewRotatingWriterBudget creates a writer whose files share a total disk
// budget rooted at budgetRoot (for example ~/.we/logs for all log files).
func NewRotatingWriterBudget(dir, base string, rot RotationConfig, budgetRoot string) (*RotatingWriter, error) {
	if strings.TrimSpace(dir) == "" || base == "" || filepath.Base(base) != base || base == "." || base == ".." {
		return nil, errors.New("log writer: invalid path")
	}
	if rot.MaxSizeMB < 0 || rot.MaxAgeDays < 0 || rot.MaxBackups < 0 || rot.MaxTotalMB < 0 {
		return nil, errors.New("log writer: negative rotation value")
	}
	if rot.MaxSizeMB == 0 {
		rot.MaxSizeMB = DefaultRotateMaxSize
	}
	if rot.MaxAgeDays == 0 {
		rot.MaxAgeDays = DefaultRotateMaxAge
	}
	if rot.MaxBackups == 0 {
		rot.MaxBackups = DefaultRotateMaxBackups
	}
	if rot.MaxTotalMB == 0 {
		rot.MaxTotalMB = DefaultRotateMaxTotalMB
	}
	return &RotatingWriter{dir: dir, base: base, rot: rot, maxBytes: int64(rot.MaxSizeMB) << 20, maxTotalBytes: int64(rot.MaxTotalMB) << 20, budgetRoot: budgetRoot, now: time.Now}, nil
}

// Write appends p as one record under the writer and inter-process locks.
func (w *RotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ensurePrivateDir(w.dir); err != nil {
		return 0, err
	}
	lockPath := filepath.Join(w.dir, w.base+".lock")
	if fi, err := os.Lstat(lockPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return 0, errors.New("log writer: unsafe lock file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	// #nosec G304 -- log file/lock path under the configured agent log directory
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|O_NOFOLLOW, 0o600)
	if err != nil {
		return 0, err
	}
	if err := lock.Chmod(0o600); err != nil {
		_ = lock.Close()
		return 0, err
	}
	defer func() { _ = lock.Close() }()
	if err := lockFile(lock); err != nil {
		return 0, err
	}
	defer func() { _ = unlockFile(lock) }()
	if w.budgetRoot != "" && w.maxTotalBytes > 0 {
		releaseBudget, err := w.lockBudget()
		if err != nil {
			return 0, err
		}
		defer releaseBudget()
		if err := w.enforceBudget(int64(len(p))); err != nil {
			return 0, err
		}
	}

	path := filepath.Join(w.dir, w.base)
	f, err := openLogFile(path)
	if err != nil {
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return 0, err
	}
	if w.maxBytes > 0 && info.Size() >= w.maxBytes && info.Size() > 0 {
		if err := f.Close(); err != nil {
			return 0, err
		}
		if err := w.rotate(path); err != nil {
			return 0, err
		}
		if f, err = openLogFile(path); err != nil {
			return 0, err
		}
	}
	n, err := f.Write(p)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return n, err
}

func openLogFile(path string) (*os.File, error) {
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return nil, errors.New("log writer: unsafe log file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// #nosec G304 -- log file/lock path under the configured agent log directory
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY|O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func (w *RotatingWriter) rotate(path string) error {
	backup := filepath.Join(w.dir, w.base+"."+w.now().UTC().Format("20060102-150405.000000000"))
	if _, err := os.Lstat(backup); err == nil {
		return errors.New("log writer: backup name collision")
	}
	if err := os.Rename(path, backup); err != nil {
		return err
	}
	return w.pruneBackups()
}

func (w *RotatingWriter) pruneBackups() error {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return err
	}
	type backup struct {
		name  string
		mtime time.Time
	}
	lockName := w.base + ".lock"
	prefix := w.base + "."
	var backups []backup
	for _, e := range entries {
		name := e.Name()
		if name == lockName || !strings.HasPrefix(name, prefix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		backups = append(backups, backup{name: name, mtime: info.ModTime()})
	}
	sort.Slice(backups, func(i, j int) bool {
		if backups[i].mtime.Equal(backups[j].mtime) {
			return backups[i].name > backups[j].name
		}
		return backups[i].mtime.After(backups[j].mtime)
	})
	now := w.now()
	for i, b := range backups {
		remove := false
		if w.rot.MaxBackups > 0 && i >= w.rot.MaxBackups {
			remove = true
		}
		if w.rot.MaxAgeDays > 0 && now.Sub(b.mtime) > time.Duration(w.rot.MaxAgeDays)*24*time.Hour {
			remove = true
		}
		if remove {
			_ = os.Remove(filepath.Join(w.dir, b.name))
		}
	}
	return nil
}

func ensurePrivateDir(dir string) error {
	clean := filepath.Clean(dir)
	volume := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, volume)
	cur := volume
	if strings.HasPrefix(rest, string(os.PathSeparator)) {
		cur += string(os.PathSeparator)
		rest = strings.TrimPrefix(rest, string(os.PathSeparator))
	}
	for _, part := range strings.Split(rest, string(os.PathSeparator)) {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(cur, 0o700); err != nil {
				if !errors.Is(err, os.ErrExist) {
					return err
				}
				cfi, lerr := os.Lstat(cur)
				if lerr != nil || cfi.Mode()&os.ModeSymlink != 0 || !cfi.IsDir() {
					return errors.New("log writer: unsafe log directory")
				}
			}
			continue
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			return fmt.Errorf("log dir %s: unsafe directory", cur)
		}
	}
	return nil
}

// EOF: "rotating.go"

func (w *RotatingWriter) lockBudget() (func(), error) {
	if err := ensurePrivateDir(w.budgetRoot); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(w.budgetRoot, ".budget.lock")
	if fi, err := os.Lstat(lockPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return nil, errors.New("log writer: unsafe budget lock file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// #nosec G304 -- log file/lock path under the configured agent log directory
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = unlockFile(f)
		_ = f.Close()
	}, nil
}

func (w *RotatingWriter) enforceBudget(extra int64) error {
	type candidate struct {
		path  string
		size  int64
		mtime time.Time
	}
	var total int64
	var backups []candidate
	err := filepath.WalkDir(w.budgetRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".lock") || !d.Type().IsRegular() {
			return nil
		}
		managed := name == "we.log" || strings.HasSuffix(name, ".log") || strings.Contains(name, ".log.")
		if !managed {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		if strings.Contains(name, ".log.") {
			backups = append(backups, candidate{path: path, size: info.Size(), mtime: info.ModTime()})
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(backups, func(i, j int) bool {
		if backups[i].mtime.Equal(backups[j].mtime) {
			return backups[i].path < backups[j].path
		}
		return backups[i].mtime.Before(backups[j].mtime)
	})
	for _, b := range backups {
		if total+extra <= w.maxTotalBytes {
			break
		}
		if err := os.Remove(b.path); err == nil || errors.Is(err, os.ErrNotExist) {
			total -= b.size
		}
	}
	if total+extra > w.maxTotalBytes {
		return errors.New("log writer: total log disk budget exceeded")
	}
	return nil
}
