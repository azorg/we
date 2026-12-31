// File: "path.go"

package idxstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	// DefaultQuotaBytes is the default per-database quota for ordinary
	// projects; a full Linux tree may raise it to 2 GiB via configuration.
	DefaultQuotaBytes int64 = 64 << 20

	// maxQuotaBytes caps a configured quota at 8 GiB.
	maxQuotaBytes int64 = 8 << 30

	// rootHashHexLen is the number of hexadecimal hash characters used in a
	// per-root directory name.
	rootHashHexLen = 16

	// envStoreDir overrides the store base directory when set.
	envStoreDir = "WEIDX_STORE_DIR"

	// envQuotaMB overrides the per-database quota in MiB (1..8192) and takes
	// precedence over Options.QuotaBytes and the default.
	envQuotaMB = "WEIDX_QUOTA_MB"
)

// Sentinels classify store failures; callers compare them with errors.Is.
var (
	// ErrInvalidPath reports a malformed base directory, workspace root or
	// provider identifier.
	ErrInvalidPath = errors.New("invalid store path")

	// ErrSymlink reports a symlink on the store path or at a store file.
	ErrSymlink = errors.New("symlink not allowed")

	// ErrBoundary reports a store path that is not a private regular
	// directory or file, or that is owned by another user.
	ErrBoundary = errors.New("store boundary violation")

	// ErrQuota reports a store write that would exceed the configured quota.
	ErrQuota = errors.New("store quota exceeded")
)

// providerIDRe matches a provider identifier.
var providerIDRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// Options configures a Store; zero values select defaults.
type Options struct {
	// BaseDir is the absolute directory holding per-root store directories;
	// empty selects $WEIDX_STORE_DIR or the user cache directory.
	BaseDir string

	// QuotaBytes selects the per-database quota in bytes; values <= 0 select
	// DefaultQuotaBytes and values above 8 GiB are capped. A valid
	// WEIDX_QUOTA_MB environment value overrides this field.
	QuotaBytes int64
}

// Store owns the private SQLite index databases below one base directory.
type Store struct {
	// baseDir is the validated absolute base directory.
	baseDir string

	// quotaBytes is the effective per-database quota in bytes.
	quotaBytes int64
}

// New creates a Store for the given options. The base directory must be
// absolute; its full chain is validated and created on Open.
func New(opts Options) (*Store, error) {
	base := opts.BaseDir
	if base == "" {
		resolved, err := defaultBaseDir()
		if err != nil {
			return nil, err
		}
		base = resolved
	}
	if !filepath.IsAbs(base) {
		return nil, fmt.Errorf("%w: base directory is not absolute", ErrInvalidPath)
	}
	clean := filepath.Clean(base)
	if filepath.Dir(clean) == clean {
		return nil, fmt.Errorf("%w: refusing filesystem root as base directory", ErrBoundary)
	}
	if info, err := os.Lstat(clean); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: base directory is a symlink", ErrSymlink)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%w: base directory is not a directory", ErrBoundary)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: stat base directory: %v", ErrBoundary, err)
	}
	quota := opts.QuotaBytes
	if raw := strings.TrimSpace(os.Getenv(envQuotaMB)); raw != "" {
		if mb, convErr := strconv.ParseInt(raw, 10, 64); convErr == nil && mb >= 1 && mb <= 8192 {
			quota = mb << 20
		}
	}
	if quota <= 0 {
		quota = DefaultQuotaBytes
	}
	if quota > maxQuotaBytes {
		quota = maxQuotaBytes
	}
	return &Store{baseDir: clean, quotaBytes: quota}, nil
}

// defaultBaseDir resolves the default store base directory from the
// environment.
func defaultBaseDir() (string, error) {
	if dir := os.Getenv(envStoreDir); dir != "" {
		return dir, nil
	}
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" || !filepath.IsAbs(cache) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("%w: resolve home directory: %v", ErrInvalidPath, err)
		}
		cache = filepath.Join(home, ".cache")
	}
	return filepath.Join(cache, "we-idx"), nil
}

// Path returns the database path for providerID and workspace root. The root
// is canonicalized through filepath.Abs and filepath.EvalSymlinks when it
// exists, and falls back to the absolute cleaned path otherwise.
func (s *Store) Path(providerID, root string) (string, error) {
	if err := validateProviderID(providerID); err != nil {
		return "", err
	}
	hash, err := rootHash(root)
	if err != nil {
		return "", err
	}
	return s.dbPath(hash, providerID), nil
}

// dbPath joins the validated base directory, root hash and provider id.
func (s *Store) dbPath(hash, providerID string) string {
	return filepath.Join(s.baseDir, hash, providerID+".sqlite")
}

// validateProviderID enforces the provider identifier grammar.
func validateProviderID(id string) error {
	if !providerIDRe.MatchString(id) {
		return fmt.Errorf("%w: invalid provider identifier", ErrInvalidPath)
	}
	return nil
}

// rootHash returns the 16-character SHA-256 prefix of the canonical root.
func rootHash(root string) (string, error) {
	canonical, err := canonicalRoot(root)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])[:rootHashHexLen], nil
}

// canonicalRoot resolves a workspace root for stable hashing.
func canonicalRoot(root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("%w: empty workspace root", ErrInvalidPath)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("%w: workspace root: %v", ErrInvalidPath, err)
	}
	abs = filepath.Clean(abs)
	resolved, err := filepath.EvalSymlinks(abs)
	if err == nil {
		return filepath.Clean(resolved), nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return abs, nil
	}
	return "", fmt.Errorf("%w: resolve workspace root: %v", ErrInvalidPath, err)
}

// EOF: "path.go"
