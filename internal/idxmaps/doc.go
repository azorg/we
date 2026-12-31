// File: "doc.go"

// Package idxmaps renders the static workspace index maps (PACKAGES.txt,
// DOCS.txt and README.txt) from a repository tree without depending on the
// SQLite workspace index.
//
// The generation policy matches the workspace index: the same skipped
// directories, generated artifacts, secret-like file names and symlinks
// are excluded. Rendering is deterministic except for the volatile
// commit/build header line, which Check ignores so only real drift fails
// (SPEC REQ-IDX-007).
package idxmaps

// EOF: "doc.go"
