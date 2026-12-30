package idx // import "github.com/azorg/we/internal/idx"

Package idx implements the built-in workspace index of We Extend.

The package parses Go declarations through go/parser and go/ast, analyzes
other supported source languages through a host-provided analyzer (built-in and
optional user language analyzers), collects document headings and sections for
Markdown/text/man files, and stores snapshots in a local SQLite store outside
the repository (mode 0600, directory 0700). Cache freshness is verified from
valid file content or size/mtime, the git HEAD commit and handler versions
before queries; stale stores are refreshed incrementally without a manual
build step. The previous JSON v2 cache is not updated; ExportJSON provides the
v2-compatible snapshot projection for direct readers.

Queries (search, sym, refs, file, map, docs, stats) answer navigation questions
with compact path:range output. Symlinks, binaries and secret-like files are
not indexed; secret-like values are redacted from query output. The same package
backs the CLI `we idx`, the built-in agent tool `idx` and the stdio MCP bridge
`we idx mcp`.

CONSTANTS

const (
	// SchemaVersion is the cache JSON/export format version (v2).
	SchemaVersion = 2

	// StorageSchemaVersion is the SQLite store schema version (ADR-0087).
	StorageSchemaVersion = 1

	// MaxStoreBytes caps the SQLite database size. WAL and SHM sidecars are
	// not allowed; the rollback journal of an open transaction is bounded by
	// the database it restores and is removed before publication.
	MaxStoreBytes int64 = 2 * 1024 * 1024 * 1024

	// DefaultLimit is the default maximum number of result hits.
	DefaultLimit = 200

	// MaxLimit caps an explicit result limit.
	MaxLimit = 500

	// MaxSourceBytes caps one indexed source file.
	MaxSourceBytes = 32 << 20

	// MaxDocBytes caps one indexed document file.
	MaxDocBytes = 32 << 20

	// MaxCacheBytes caps the serialized index cache/export size.
	MaxCacheBytes = 64 << 20

	// MaxOutputBytes caps formatted query output.
	MaxOutputBytes = 64 << 10
)
    Workspace index limits, versions and defaults.

const O_NOFOLLOW = syscall.O_NOFOLLOW
    O_NOFOLLOW is the open(2) flag that rejects a final symlink component when a
    file is created or opened for writing (SPEC-F C-01, D-001).


VARIABLES

var ErrPartial = errors.New("idx: partial analysis results in index; structural query refused")
    ErrPartial reports a structural query that depends on partial analysis.


FUNCTIONS

func CachePath(root string) (string, error)
    CachePath returns the active SQLite index cache path for root. The store
    lives outside the repository in a dedicated private directory (see
    storeDirName). LegacyCachePath returns the previous JSON v2 cache path.

func Check(root string) (bool, string, error)
    Check reports whether the store exists and is fresh without rebuilding.

func CheckMaps(root string, idx *Index) ([]string, error)
    CheckMaps compares the static maps rendered from idx with the map files on
    disk and returns one "<map path>: <reason>" line per drifted or missing map
    file. The volatile commit/build header line is ignored; nothing is written.

func ExportJSON(root string) ([]byte, error)
    ExportJSON marshals the v2-compatible snapshot projection as compact JSON.

func ExportJSONContext(ctx context.Context, root string) ([]byte, error)
    ExportJSONContext marshals the projection using a cancellable context.

func FindRoot(start string) (string, error)
    FindRoot returns the workspace root for start: the nearest directory
    containing go.mod or .git, or the absolute start directory itself.

func FormatHits(hits []Hit) string
    FormatHits renders hits as compact text lines.

func FormatMCPError(code int, message string) string
    FormatMCPError is a small helper for protocol error messages.

func LegacyCachePath(root string) (string, error)
    LegacyCachePath returns the JSON v2 cache path for root used by the previous
    index client. The SQLite store never writes this file.

func NormalizeAction(action string) (string, error)
    NormalizeAction maps user/MCP action aliases to canonical actions.

func RedactLine(line string) string
    RedactLine hides secret-like values in one output line.

func ServeMCP(ctx context.Context, root, serverVersion string, in io.Reader, out io.Writer) error
    ServeMCP runs a stdio JSON-RPC 2.0 MCP server over in/out until EOF.

    Supported methods: initialize (echoes the client protocol version),
    notifications/initialized, ping, tools/list and tools/call. Tool errors are
    returned as tool results with isError=true; protocol errors use JSON-RPC
    error codes.

func SetSourceAnalyzer(analyzer SourceAnalyzer)
    SetSourceAnalyzer installs the host analyzer used during index builds.

func TruncateOutput(text string, max int) string
    TruncateOutput caps text at max bytes with an explicit marker.

func WriteMaps(root string, idx *Index) error
    WriteMaps regenerates the static package/document maps of the workspace.


TYPES

type Decl struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // func|method|type|const|var
	Recv string `json:"recv,omitempty"`
	File string `json:"file"`
	Line int    `json:"line"`
	End  int    `json:"end,omitempty"`
	Doc  string `json:"doc,omitempty"`
}
    Decl is one Go declaration.

type Doc struct {
	Path  string `json:"path"`
	Lines int    `json:"lines"`
	Title string `json:"title"`
}
    Doc is one indexed document with a title and line count.

type FileMeta struct {
	Path    string   `json:"path"`
	Size    int64    `json:"size"`
	ModTime int64    `json:"mtime-ns"`
	Kind    string   `json:"kind,omitempty"` // go|doc|<language>|binary|skipped
	Partial bool     `json:"partial,omitempty"`
	Lines   int      `json:"lines,omitempty"`
	Pkg     string   `json:"pkg,omitempty"`
	Imports []string `json:"imports,omitempty"`
}
    FileMeta is one indexed file snapshot used for freshness checks.

type Hit struct {
	Path    string `json:"path"`
	Start   int    `json:"start,omitempty"`
	End     int    `json:"end,omitempty"`
	Line    int    `json:"line,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Name    string `json:"name,omitempty"`
	Recv    string `json:"recv,omitempty"`
	Doc     string `json:"doc,omitempty"`
	Text    string `json:"text,omitempty"`
	Title   string `json:"title,omitempty"`
	Package string `json:"package,omitempty"`
	Files   int    `json:"files,omitempty"`
	Tests   int    `json:"tests,omitempty"`
	Lines   int    `json:"lines,omitempty"`
}
    Hit is one query result with compact range information.

func Docs(idx *Index, filter string, limit int) []Hit
    Docs returns the document list filtered by path or title substring.

func File(idx *Index, filter string, limit int) []Hit
    File returns declarations, sections and the document entry of matching
    files.

func Map(idx *Index, filter string, limit int) []Hit
    Map returns the package map, optionally filtered by a package substring.

func Refs(root string, idx *Index, name string, limit int) ([]Hit, error)
    Refs scans indexed files for lines mentioning name.

func Search(idx *Index, query string, limit int) []Hit
    Search matches declarations and documents by case-insensitive substring.

func Sym(idx *Index, name string, limit int) []Hit
    Sym returns declarations of a symbol (exact name, else substring).

type Index struct {
	SchemaVersion int        `json:"schema-version"`
	Module        string     `json:"module,omitempty"`
	Commit        string     `json:"commit"`
	Built         time.Time  `json:"built"`
	Root          string     `json:"root"`
	Decls         []Decl     `json:"decls"`
	Sections      []Section  `json:"sections,omitempty"`
	Docs          []Doc      `json:"docs"`
	Pkgs          []Package  `json:"pkgs"`
	Files         []FileMeta `json:"files,omitempty"`
}
    Index is the persisted workspace index.

func Build(root string) (*Index, error)
    Build performs a full index rebuild and publishes it to the SQLite store.

func Export(root string) (*Index, error)
    Export returns a fresh v2-compatible snapshot projection of the SQLite
    index. It reads one confirmed generation and refuses partial or inaccessible
    data.

func ExportContext(ctx context.Context, root string) (*Index, error)
    ExportContext returns a v2-compatible projection using a cancellable
    context.

func Load(root string) (*Index, error)
    Load reads the stored snapshot without refreshing it.

func LoadFresh(root string) (*Index, error)
    LoadFresh returns a fresh index, rebuilding and publishing it transparently
    when the store is missing, stale or has an incompatible schema.

type Maps struct {
	Packages string
	Docs     string
	Readme   string
}
    Maps holds the rendered static index maps of a workspace.

func RenderMaps(idx *Index) Maps
    RenderMaps renders the static package/document maps of the workspace from an
    index without writing files.

type Package struct {
	Path    string   `json:"path"`
	Dir     string   `json:"dir"`
	Files   int      `json:"files"`
	Lines   int      `json:"lines"`
	Tests   int      `json:"tests"`
	Imports []string `json:"imports,omitempty"`
}
    Package is one Go package summary.

type Response struct {
	Action string  `json:"action"`
	Query  string  `json:"query,omitempty"`
	Count  int     `json:"count"`
	Hits   []Hit   `json:"hits,omitempty"`
	Stats  *Status `json:"stats,omitempty"`
}
    Response is the structured result of one index query.

func Run(root, action, query string, limit int) (Response, error)
    Run executes one index query against a fresh index.

func RunContext(ctx context.Context, root, action, query string, limit int) (Response, error)
    RunContext executes a query with cancellable index refresh and reference
    scan.

func (r Response) Text() string
    Text formats a response for CLI/tool/MCP output.

type Section struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Level int    `json:"level,omitempty"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}
    Section is one document heading/section range.

type SourceAnalyzer interface {
	Analyze(ctx context.Context, language, source string) ([]byte, error)
}
    SourceAnalyzer is the host-provided analyzer for non-Go source formats.
    It receives only the classified language and the file text and returns the
    version 1 reply envelope validated by decodeAnalysis.

type Status struct {
	Root          string    `json:"root"`
	Module        string    `json:"module,omitempty"`
	Cache         string    `json:"cache"`
	State         string    `json:"state"` // fresh|stale|missing|error
	SchemaVersion int       `json:"schema-version,omitempty"`
	StorageSchema int       `json:"storage-schema,omitempty"`
	Commit        string    `json:"commit,omitempty"`
	Built         time.Time `json:"built,omitempty"`
	CacheBytes    int64     `json:"cache-bytes,omitempty"`
	Files         int       `json:"files"`
	Decls         int       `json:"decls"`
	Sections      int       `json:"sections"`
	Docs          int       `json:"docs"`
	Packages      int       `json:"packages"`
}
    Status describes the index cache state for stats and diagnostics.

func Inspect(root string) Status
    Inspect returns the store state without building the index.

func Stats(root string) Status
    Stats returns the cache status for root.

func (s Status) Text() string
    Text formats a status for CLI/tool/MCP output.

