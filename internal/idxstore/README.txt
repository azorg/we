package idxstore // import "github.com/azorg/we/internal/idxstore"

Package idxstore is the private per-provider, per-root SQLite index store handed
by the host to external workspace index providers.

Each provider gets one private SQLite database per canonical workspace root
below a host-controlled base directory:

    <BaseDir>/<rootHash16>/<providerID>.sqlite

The base directory defaults to $WEIDX_STORE_DIR when set and to
${XDG_CACHE_HOME:-~/.cache}/we-idx otherwise. Directories are created with mode
0700 and database files with mode 0600. On Unix the directory chain is opened
descriptor-bound without following symlinks; symlinks, non-regular files and
files owned by another user are rejected.

The store enforces a configurable byte quota (SPEC REQ-IDX-010, REQ-IDX-018).
Accounting covers the main database and the SQLite sidecar files (-journal,
-wal, -shm). An explicit transaction checks the projected size before COMMIT and
rolls back with ErrQuota when the quota would be exceeded. Statements executed
outside an explicit transaction run inside an implicit transaction so the same
check happens before they are committed. A row-returning Query outside an
explicit transaction runs inside an implicit transaction that is always rolled
back, so it cannot publish writes.

DB implements pkg/ext.DBHandle and is the only handle a provider receives for
its own database; there is no shared database connection between providers and
roots.

CONSTANTS

const (
	// DefaultQuotaBytes is the default per-database quota for ordinary
	// projects; a full Linux tree may raise it to 2 GiB via configuration.
	DefaultQuotaBytes int64 = 64 << 20
)

VARIABLES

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
    Sentinels classify store failures; callers compare them with errors.Is.


FUNCTIONS

func WithStatusProbe(ctx context.Context) context.Context
    WithStatusProbe prevents an index status call from creating an absent store.


TYPES

type DB struct {
	// Has unexported fields.
}
    DB is one opened private SQLite database implementing pkg/ext.DBHandle.

func (d *DB) Begin(ctx context.Context) error
    Begin starts an immediate explicit transaction.

func (d *DB) Close() error
    Close rolls back an active transaction and closes the connection; further
    calls return an error.

func (d *DB) Commit(ctx context.Context) error
    Commit validates the quota and commits the active transaction. A quota or
    context failure rolls the transaction back so the previous committed state
    stays readable.

func (d *DB) Exec(ctx context.Context, query string, args []any) (int64, int64, error)
    Exec runs one non-row statement with positional parameters. Outside an
    explicit transaction the statement runs in an implicit transaction so the
    quota check happens before COMMIT.

func (d *DB) Query(ctx context.Context, query string, args []any, maxRows int) ([]map[string]any, error)
    Query runs one row-returning statement and returns up to maxRows rows as
    column-name/value maps. Outside an explicit transaction the statement runs
    in an implicit transaction that is rolled back afterwards.

func (d *DB) Rollback(ctx context.Context) error
    Rollback rolls back the active transaction regardless of context
    cancellation so a failed publication can always release its locks.

func (d *DB) SetUserVersion(ctx context.Context, version int64) error
    SetUserVersion sets PRAGMA user_version to a non-negative 31-bit value.

func (d *DB) UserVersion(ctx context.Context) (int64, error)
    UserVersion returns PRAGMA user_version for migrations.

type Options struct {
	// BaseDir is the absolute directory holding per-root store directories;
	// empty selects $WEIDX_STORE_DIR or the user cache directory.
	BaseDir string

	// QuotaBytes selects the per-database quota in bytes; values <= 0 select
	// DefaultQuotaBytes and values above 8 GiB are capped. A valid
	// WEIDX_QUOTA_MB environment value overrides this field.
	QuotaBytes int64
}
    Options configures a Store; zero values select defaults.

type Store struct {
	// Has unexported fields.
}
    Store owns the private SQLite index databases below one base directory.

func New(opts Options) (*Store, error)
    New creates a Store for the given options. The base directory must be
    absolute; its full chain is validated and created on Open.

func (s *Store) Open(ctx context.Context, providerID, root string) (*DB, error)
    Open opens or creates the private SQLite database of providerID for root.
    A status probe binds the handle without creating a missing store.

func (s *Store) Path(providerID, root string) (string, error)
    Path returns the database path for providerID and workspace root. The root
    is canonicalized through filepath.Abs and filepath.EvalSymlinks when it
    exists, and falls back to the absolute cleaned path otherwise.

func (s *Store) Providers(root string) ([]string, error)
    Providers returns the sorted provider identifiers that have a database for
    root.

func (s *Store) Remove(providerID, root string) error
    Remove deletes the database and its sidecar files for providerID and root
    when present. Symlinks and non-regular entries are reported, never followed.

func (s *Store) TotalBytes(providerID, root string) (int64, error)
    TotalBytes returns the combined size of the database and its sidecar files
    (-journal, -wal, -shm) for providerID and root; missing files count as 0.

