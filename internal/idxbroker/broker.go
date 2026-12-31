// File: "broker.go"

package idxbroker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Default limits applied when Options leave a limit unset.
const (
	defaultMaxFiles     = 1_000_000
	defaultMaxFileBytes = 32 << 20
	readChunkBytes      = 32 << 10
)

// Sentinels classify broker failures; callers compare them with errors.Is.
var (
	// ErrInvalidPath reports a malformed, absolute or unclean path or an
	// invalid extension filter entry.
	ErrInvalidPath = errors.New("invalid path")

	// ErrOutsideRoot reports a path that would escape the workspace root.
	ErrOutsideRoot = errors.New("path outside workspace root")

	// ErrSymlink reports a symlink on the path or at the final entry.
	ErrSymlink = errors.New("symlink not allowed")

	// ErrDenied reports a skipped directory, generated file or inaccessible
	// path.
	ErrDenied = errors.New("path denied")

	// ErrSecret reports a secret-like file name; the name is never echoed.
	ErrSecret = errors.New("secret file denied")

	// ErrBinary reports file content containing a NUL byte.
	ErrBinary = errors.New("binary file denied")

	// ErrTooLarge reports a file above the configured size limit.
	ErrTooLarge = errors.New("file too large")

	// ErrNotRegular reports a path that is not a regular file.
	ErrNotRegular = errors.New("not a regular file")

	// ErrNotExist reports a missing path below the workspace root.
	ErrNotExist = errors.New("file not found")

	// ErrLimit reports a workspace with more allowed files than the limit.
	ErrLimit = errors.New("file limit exceeded")
)

// Options configures broker limits; zero values select defaults.
type Options struct {
	MaxFiles     int
	MaxFileBytes int64
}

// File is one allowed workspace file entry.
type File struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}

// Fingerprint is the content digest and metadata of one allowed file.
type Fingerprint struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}

// Broker is a restricted view of one canonical workspace root.
type Broker struct {
	root         string
	maxFiles     int
	maxFileBytes int64
}

// New creates a broker rooted at an existing directory. The root is made
// absolute and symlink-resolved once; zero limits select defaults.
func New(root string, opts Options) (*Broker, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("%w: workspace root is empty", ErrInvalidPath)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("%w: workspace root cannot be resolved", ErrInvalidPath)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("%w: workspace root is not accessible", ErrInvalidPath)
	}
	canonical := filepath.Clean(resolved)
	info, err := os.Stat(canonical)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%w: workspace root is not a directory", ErrInvalidPath)
	}
	maxFiles := opts.MaxFiles
	if maxFiles <= 0 {
		maxFiles = defaultMaxFiles
	}
	maxFileBytes := opts.MaxFileBytes
	if maxFileBytes <= 0 {
		maxFileBytes = defaultMaxFileBytes
	}
	return &Broker{root: canonical, maxFiles: maxFiles, maxFileBytes: maxFileBytes}, nil
}

// Root returns the canonical workspace root.
func (b *Broker) Root() string {
	return b.root
}

// Scan lists allowed workspace files. The result is sorted by path; when
// more files exist than limit (default MaxFiles, capped by MaxFiles) the
// result is truncated and truncated reports it. Symlinks, skipped
// directories, generated artifacts, secret-like names and (unless the filter
// asks for shell scripts) extensionless files without a bash/sh shebang are
// excluded.
func (b *Broker) Scan(ctx context.Context, extensions []string, limit int) ([]File, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if err := validateExtensions(extensions); err != nil {
		return nil, false, err
	}
	if limit <= 0 || limit > b.maxFiles {
		limit = b.maxFiles
	}
	matcher := newFilterMatcher(extensions)
	files := make([]File, 0, 256)
	err := filepath.WalkDir(b.root, func(p string, d os.DirEntry, werr error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if werr != nil {
			if p == b.root {
				return werr
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p == b.root {
				return nil
			}
			rel, rerr := b.relPath(p)
			if rerr != nil {
				return nil
			}
			if skipDir(name) || skipRelDir(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type() != 0 || skipFile(name) {
			return nil
		}
		ok, needShebang := matcher.matchesName(fileExt(name))
		if !ok && !needShebang {
			return nil
		}
		rel, rerr := b.relPath(p)
		if rerr != nil || skipRelDir(rel) {
			return nil
		}
		info, lerr := os.Lstat(p)
		if lerr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil
		}
		if needShebang {
			prefix, perr := readPrefixNoFollow(p, shebangProbeBytes)
			if perr != nil || !shebangScript(prefix) {
				return nil
			}
		}
		if len(files) >= b.maxFiles {
			return fmt.Errorf("%w: workspace exceeds %d files", ErrLimit, b.maxFiles)
		}
		files = append(files, File{Path: rel, Size: info.Size(), ModTime: info.ModTime().UnixNano()})
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	truncated := false
	if len(files) > limit {
		files = files[:limit]
		truncated = true
	}
	return files, truncated, nil
}

// Read returns the full content of an allowed regular file.
func (b *Broker) Read(ctx context.Context, rel string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	full, err := b.resolve(rel)
	if err != nil {
		return nil, err
	}
	data, _, err := b.readFile(ctx, full)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Fingerprint returns the SHA-256 digest, size and modification time of each
// path. Any invalid or disallowed path fails the whole call.
func (b *Broker) Fingerprint(ctx context.Context, rels []string) ([]Fingerprint, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	out := make([]Fingerprint, 0, len(rels))
	for _, rel := range rels {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		full, err := b.resolve(rel)
		if err != nil {
			return nil, err
		}
		data, info, err := b.readFile(ctx, full)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		out = append(out, Fingerprint{
			Path:    rel,
			SHA256:  hex.EncodeToString(sum[:]),
			Size:    info.Size(),
			ModTime: info.ModTime().UnixNano(),
		})
	}
	return out, nil
}

// Stat returns metadata of an allowed regular file.
func (b *Broker) Stat(ctx context.Context, rel string) (File, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return File{}, err
	}
	full, err := b.resolve(rel)
	if err != nil {
		return File{}, err
	}
	f, err := openNoFollow(full)
	if err != nil {
		return File{}, mapOpenError(err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return File{}, errors.New("file cannot be inspected")
	}
	if !info.Mode().IsRegular() {
		return File{}, fmt.Errorf("%w: not a regular file", ErrNotRegular)
	}
	if info.Size() > b.maxFileBytes {
		return File{}, fmt.Errorf("%w: file exceeds size limit", ErrTooLarge)
	}
	return File{Path: rel, Size: info.Size(), ModTime: info.ModTime().UnixNano()}, nil
}

// relPath returns the slash-separated path of p relative to the root.
func (b *Broker) relPath(p string) (string, error) {
	rel, err := filepath.Rel(b.root, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: path outside workspace root", ErrOutsideRoot)
	}
	return filepath.ToSlash(rel), nil
}

// contains reports whether full is strictly inside the canonical root.
func (b *Broker) contains(full string) bool {
	rel, err := filepath.Rel(b.root, full)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolve validates rel against the path policy and returns the absolute
// filesystem path after checking every component without following links.
func (b *Broker) resolve(rel string) (string, error) {
	if err := validateRel(rel); err != nil {
		return "", err
	}
	if err := policyError(rel); err != nil {
		return "", err
	}
	full := filepath.Join(b.root, filepath.FromSlash(rel))
	if !b.contains(full) {
		return "", fmt.Errorf("%w: path outside workspace root", ErrOutsideRoot)
	}
	parts := strings.Split(rel, "/")
	cur := b.root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return "", fmt.Errorf("%w: file not found", ErrNotExist)
			}
			return "", fmt.Errorf("%w: path cannot be inspected", ErrDenied)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: symlink not allowed", ErrSymlink)
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return "", fmt.Errorf("%w: file not found", ErrNotExist)
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("%w: not a regular file", ErrNotRegular)
		}
	}
	return full, nil
}

// mapOpenError converts open failures into sanitized sentinel errors.
func mapOpenError(err error) error {
	if errors.Is(err, ErrSymlink) || errors.Is(err, ErrNotRegular) {
		return err
	}
	if os.IsNotExist(err) {
		return fmt.Errorf("%w: file not found", ErrNotExist)
	}
	return fmt.Errorf("%w: file cannot be opened", ErrDenied)
}

// readFile reads one resolved regular file with size limit, binary check and
// cancellation, keeping the opened file metadata.
func (b *Broker) readFile(ctx context.Context, full string) ([]byte, os.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	f, err := openNoFollow(full)
	if err != nil {
		return nil, nil, mapOpenError(err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, errors.New("file cannot be inspected")
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%w: not a regular file", ErrNotRegular)
	}
	if info.Size() > b.maxFileBytes {
		return nil, nil, fmt.Errorf("%w: file exceeds size limit", ErrTooLarge)
	}
	var buf bytes.Buffer
	if size := info.Size(); size > 0 && size <= b.maxFileBytes {
		buf.Grow(int(size) + 1)
	}
	chunk := make([]byte, readChunkBytes)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		n, rerr := f.Read(chunk)
		if n > 0 {
			total += int64(n)
			if total > b.maxFileBytes {
				return nil, nil, fmt.Errorf("%w: file exceeds size limit", ErrTooLarge)
			}
			if bytes.IndexByte(chunk[:n], 0) >= 0 {
				return nil, nil, fmt.Errorf("%w: binary file denied", ErrBinary)
			}
			buf.Write(chunk[:n])
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if cerr := ctx.Err(); cerr != nil {
				return nil, nil, cerr
			}
			return nil, nil, errors.New("file cannot be read")
		}
	}
	return buf.Bytes(), info, nil
}

// readPrefixNoFollow reads up to max bytes from a regular file without
// following a symlink.
func readPrefixNoFollow(path string, max int) ([]byte, error) {
	f, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, errors.New("file cannot be inspected")
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", ErrNotRegular)
	}
	buf := make([]byte, max)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, errors.New("file cannot be read")
	}
	return buf[:n], nil
}

// EOF: "broker.go"
