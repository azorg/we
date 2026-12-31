// File: "doc.go"

// Package idxbroker is the restricted workspace file broker handed by the
// host to external workspace index providers.
//
// The broker enumerates, reads and fingerprints only allowed regular files
// under one canonical workspace root. It never follows symlinks, never
// escapes the root, excludes skipped directories, generated artifacts,
// secret-like file names and binary content, enforces file-count and
// file-size limits and honours context cancellation (SPEC REQ-IDX-016).
//
// The file selection policy matches the workspace index policy: the same
// skipped directories, generated file suffixes, secret-like names and
// extensionless shebang scripts are included or excluded so measurements
// stay comparable. All errors wrap one of the exported sentinel errors and
// never disclose absolute paths or secret file names.
package idxbroker

// EOF: "doc.go"
