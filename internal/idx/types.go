// File: "types.go"

package idx

import "time"

// Workspace index limits, versions and defaults.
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

	// maxRefLineBytes caps one reference line in output.
	maxRefLineBytes = 240

	// cacheDirName is the cache subdirectory under XDG_CACHE_HOME.
	cacheDirName = "we-idx"

	// defaultMCPProtocol is the fallback MCP protocol version.
	defaultMCPProtocol = "2024-11-05"
)

// Decl is one Go declaration.
type Decl struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // func|method|type|const|var
	Recv string `json:"recv,omitempty"`
	File string `json:"file"`
	Line int    `json:"line"`
	End  int    `json:"end,omitempty"`
	Doc  string `json:"doc,omitempty"`
}

// Section is one document heading/section range.
type Section struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Level int    `json:"level,omitempty"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// Doc is one indexed document with a title and line count.
type Doc struct {
	Path  string `json:"path"`
	Lines int    `json:"lines"`
	Title string `json:"title"`
}

// Package is one Go package summary.
type Package struct {
	Path    string   `json:"path"`
	Dir     string   `json:"dir"`
	Files   int      `json:"files"`
	Lines   int      `json:"lines"`
	Tests   int      `json:"tests"`
	Imports []string `json:"imports,omitempty"`
}

// FileMeta is one indexed file snapshot used for freshness checks.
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

// Index is the persisted workspace index.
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

// Hit is one query result with compact range information.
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

// Status describes the index cache state for stats and diagnostics.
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

// Response is the structured result of one index query.
type Response struct {
	Action string  `json:"action"`
	Query  string  `json:"query,omitempty"`
	Count  int     `json:"count"`
	Hits   []Hit   `json:"hits,omitempty"`
	Stats  *Status `json:"stats,omitempty"`
}

// EOF: "types.go"
