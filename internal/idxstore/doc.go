// File: "doc.go"

// Package idxstore is the private per-provider, per-root SQLite index store
// handed by the host to external workspace index providers.
//
// Each provider gets one private SQLite database per canonical workspace
// root below a host-controlled base directory:
//
//	<BaseDir>/<rootHash16>/<providerID>.sqlite
//
// The base directory defaults to $WEIDX_STORE_DIR when set and to
// ${XDG_CACHE_HOME:-~/.cache}/we-idx otherwise. Directories are created
// with mode 0700 and database files with mode 0600. On Unix the directory
// chain is opened descriptor-bound without following symlinks; symlinks,
// non-regular files and files owned by another user are rejected.
//
// The store enforces a configurable byte quota (SPEC REQ-IDX-010,
// REQ-IDX-018). Accounting covers the main database and the SQLite sidecar
// files (-journal, -wal, -shm). An explicit transaction checks the projected
// size before COMMIT and rolls back with ErrQuota when the quota would be
// exceeded. Statements executed outside an explicit transaction run inside
// an implicit transaction so the same check happens before they are
// committed. A row-returning Query outside an explicit transaction runs inside
// an implicit transaction that is always rolled back, so it cannot publish
// writes.
//
// DB implements pkg/ext.DBHandle and is the only handle a provider receives
// for its own database; there is no shared database connection between
// providers and roots.
package idxstore

// EOF: "doc.go"
