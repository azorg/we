// File: "store.go"

package idxstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"zombiezen.com/go/sqlite"
)

// statusProbeKey marks a host index status call, not a Lua-supplied option.
type statusProbeKey struct{}

// errStoreMissing is returned only for absence during a validated no-create open.
var errStoreMissing = errors.New("index database is missing")

// WithStatusProbe prevents an index status call from creating an absent store.
func WithStatusProbe(ctx context.Context) context.Context {
	return context.WithValue(ctx, statusProbeKey{}, true)
}

// Open opens or creates the private SQLite database of providerID for root.
// A status probe binds the handle without creating a missing store.
func (s *Store) Open(ctx context.Context, providerID, root string) (*DB, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateProviderID(providerID); err != nil {
		return nil, err
	}
	hash, err := rootHash(root)
	if err != nil {
		return nil, err
	}
	db := &DB{
		baseDir:    s.baseDir,
		rootHash:   hash,
		providerID: providerID,
		path:       s.dbPath(hash, providerID),
		quotaBytes: s.quotaBytes,
	}
	create := ctx.Value(statusProbeKey{}) == nil
	if err := db.openConn(ctx, create); err != nil && (create || !errors.Is(err, errStoreMissing)) {
		return nil, err
	}
	return db, nil
}

// openConn opens and configures the database for an unpublished or locked handle.
func (d *DB) openConn(ctx context.Context, create bool) error {
	conn, err := openPlatformConn(d.baseDir, d.rootHash, d.providerID, create)
	if ctx.Err() != nil {
		if conn != nil {
			_ = conn.Close()
		}
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	if err := configureConn(conn, d.quotaBytes); err != nil {
		_ = conn.Close()
		return err
	}
	if err := ctx.Err(); err != nil {
		_ = conn.Close()
		return err
	}
	d.conn = conn
	return nil
}

// configureConn applies the host-owned connection settings and quota cap.
func configureConn(conn *sqlite.Conn, quotaBytes int64) error {
	conn.SetBusyTimeout(time.Second)
	for _, pragma := range []string{
		`PRAGMA busy_timeout = 1000`,
		`PRAGMA temp_store = MEMORY`,
		`PRAGMA trusted_schema = OFF`,
	} {
		if err := execInternal(conn, pragma); err != nil {
			return mapSQLError(err)
		}
	}
	pageSize, err := queryInternalInt(conn, `PRAGMA page_size`)
	if err != nil {
		return fmt.Errorf("%w: read page size: %v", ErrBoundary, mapSQLError(err))
	}
	if pageSize <= 0 {
		return fmt.Errorf("%w: invalid page size", ErrBoundary)
	}
	maxPages := (quotaBytes * 3 / 4) / pageSize
	if maxPages < 1 {
		maxPages = 1
	}
	if err := execInternal(conn, fmt.Sprintf(`PRAGMA max_page_count = %d`, maxPages)); err != nil {
		return mapSQLError(err)
	}
	conn.Limit(sqlite.LimitAttached, 0)
	return nil
}

// TotalBytes returns the combined size of the database and its sidecar files
// (-journal, -wal, -shm) for providerID and root; missing files count as 0.
func (s *Store) TotalBytes(providerID, root string) (int64, error) {
	dbPath, err := s.Path(providerID, root)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, path := range storeFiles(dbPath) {
		size, err := regularFileSize(path)
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

// Remove deletes the database and its sidecar files for providerID and root
// when present. Symlinks and non-regular entries are reported, never followed.
func (s *Store) Remove(providerID, root string) error {
	dbPath, err := s.Path(providerID, root)
	if err != nil {
		return err
	}
	var errs []error
	for _, path := range storeFiles(dbPath) {
		info, lerr := os.Lstat(path)
		if errors.Is(lerr, os.ErrNotExist) {
			continue
		}
		if lerr != nil {
			errs = append(errs, fmt.Errorf("%w: stat store file: %v", ErrBoundary, lerr))
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			errs = append(errs, fmt.Errorf("%w: store file is a symlink", ErrSymlink))
			continue
		}
		if !info.Mode().IsRegular() {
			errs = append(errs, fmt.Errorf("%w: store file is not a regular file", ErrBoundary))
			continue
		}
		if rerr := os.Remove(path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%w: remove store file: %v", ErrBoundary, rerr))
		}
	}
	return errors.Join(errs...)
}

// Providers returns the sorted provider identifiers that have a database for
// root.
func (s *Store) Providers(root string) ([]string, error) {
	hash, err := rootHash(root)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(s.baseDir, hash)
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: stat store directory: %v", ErrBoundary, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: store directory is a symlink", ErrSymlink)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: store directory is not a directory", ErrBoundary)
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: read store directory: %v", ErrBoundary, err)
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".sqlite") {
			continue
		}
		id := strings.TrimSuffix(name, ".sqlite")
		if !providerIDRe.MatchString(id) {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			continue
		}
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// storeFiles returns the database path and the three SQLite sidecar paths.
func storeFiles(dbPath string) []string {
	return []string{dbPath, dbPath + "-journal", dbPath + "-wal", dbPath + "-shm"}
}

// regularFileSize returns the size of one regular, non-symlink file or 0 when
// it is missing.
func regularFileSize(path string) (int64, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("%w: stat store file: %v", ErrBoundary, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("%w: store file is a symlink", ErrSymlink)
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%w: store file is not a regular file", ErrBoundary)
	}
	return info.Size(), nil
}

// EOF: "store.go"
