// File: "doc.go"

// Package idx implements the built-in workspace index of We Extend.
//
// The package parses Go declarations through go/parser and go/ast,
// analyzes other supported source languages through a host-provided
// analyzer, collects document headings and sections for Markdown/text/man
// files, and stores a compact JSON cache outside the repository with mode
// 0600 and schema-version. Cache freshness is verified from file size, mtime
// and the git HEAD commit before queries; stale caches are refreshed
// incrementally without a manual build step.
//
// Queries (search, sym, refs, file, map, docs, stats) answer navigation
// questions with compact path:range output. Symlinks, binaries and
// secret-like files are not indexed; secret-like values are redacted from
// query output. The same package backs the CLI `we idx`, the built-in
// agent tool `idx` and the stdio MCP bridge `we idx mcp`.
package idx

// EOF: "doc.go"
