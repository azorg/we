// File: "doc.go"

// Package idx implements the built-in workspace index of We Extend.
//
// The package parses Go declarations through go/parser and go/ast,
// analyzes other supported source languages through a host-provided
// analyzer (built-in and optional user language analyzers), collects
// document headings and sections for Markdown/text/man files, and stores
// snapshots in a local SQLite store outside the repository (mode 0600,
// directory 0700). Cache freshness is verified from valid file content or
// size/mtime, the git HEAD commit and handler versions before queries;
// stale stores are refreshed incrementally without a manual build step.
// The previous JSON v2 cache is not updated; ExportJSON provides the
// v2-compatible snapshot projection for direct readers.
//
// Queries (search, sym, refs, file, map, docs, stats) answer navigation
// questions with compact path:range output. Symlinks, binaries and
// secret-like files are not indexed; secret-like values are redacted from
// query output. The same package backs the CLI `we idx`, the built-in
// agent tool `idx` and the stdio MCP bridge `we idx mcp`.
package idx

// EOF: "doc.go"
