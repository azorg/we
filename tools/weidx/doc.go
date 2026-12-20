// File: "doc.go"

// Command weidx builds and queries the code/documentation index of We Extend
// for AI agents (Go standard library only; cache outside git).
//
// Why: questions like "where is it declared / who uses it / what package"
// are answered by the index in milliseconds instead of scanning the tree.
// The agent reads the found file:line range, not the whole file.
//
// Usage:
//
//	weidx [index|reindex]   build the index and doc/ai/index/*.txt
//	weidx search <text>     search declarations and documents
//	weidx sym <name>        declarations of a symbol (func/type/const/var)
//	weidx refs <name>       all mentions in indexed sources and documents
//	weidx file <path>       declarations and document entry of a file
//	weidx map [package]     package map (files, lines, tests)
//	weidx docs [filter]     document index (doc/ai, man, md/txt)
//	weidx stats             index state
//	weidx check             exit 1 when the index is stale or missing
//
// The index is stored in ${XDG_CACHE_HOME:-~/.cache}/we-idx/index.json
// (mode 0600, outside git); doc/ai/index/{PACKAGES,DOCS,README}.txt are
// regenerated. Secret-like values are redacted in query output; symlinks,
// binaries and missing files are not indexed.
package main
