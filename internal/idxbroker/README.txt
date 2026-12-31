package idxbroker // import "github.com/azorg/we/internal/idxbroker"

Package idxbroker is the restricted workspace file broker handed by the host to
external workspace index providers.

The broker enumerates, reads and fingerprints only allowed regular files under
one canonical workspace root. It never follows symlinks, never escapes the root,
excludes skipped directories, generated artifacts, secret-like file names and
binary content, enforces file-count and file-size limits and honours context
cancellation (SPEC REQ-IDX-016).

The file selection policy matches the workspace index policy: the same skipped
directories, generated file suffixes, secret-like names and extensionless
shebang scripts are included or excluded so measurements stay comparable.
All errors wrap one of the exported sentinel errors and never disclose absolute
paths or secret file names.

VARIABLES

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
    Sentinels classify broker failures; callers compare them with errors.Is.


TYPES

type Broker struct {
	// Has unexported fields.
}
    Broker is a restricted view of one canonical workspace root.

func New(root string, opts Options) (*Broker, error)
    New creates a broker rooted at an existing directory. The root is made
    absolute and symlink-resolved once; zero limits select defaults.

func (b *Broker) Fingerprint(ctx context.Context, rels []string) ([]Fingerprint, error)
    Fingerprint returns the SHA-256 digest, size and modification time of each
    path. Any invalid or disallowed path fails the whole call.

func (b *Broker) Read(ctx context.Context, rel string) ([]byte, error)
    Read returns the full content of an allowed regular file.

func (b *Broker) Root() string
    Root returns the canonical workspace root.

func (b *Broker) Scan(ctx context.Context, extensions []string, limit int) ([]File, bool, error)
    Scan lists allowed workspace files. The result is sorted by path;
    when more files exist than limit (default MaxFiles, capped by MaxFiles) the
    result is truncated and truncated reports it. Symlinks, skipped directories,
    generated artifacts, secret-like names and (unless the filter asks for shell
    scripts) extensionless files without a bash/sh shebang are excluded.

func (b *Broker) Stat(ctx context.Context, rel string) (File, error)
    Stat returns metadata of an allowed regular file.

type File struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}
    File is one allowed workspace file entry.

type Fingerprint struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}
    Fingerprint is the content digest and metadata of one allowed file.

type Options struct {
	MaxFiles     int
	MaxFileBytes int64
}
    Options configures broker limits; zero values select defaults.

