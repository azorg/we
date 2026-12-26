// File: "openflag_unix.go"

//go:build unix

package core

import "syscall"

// O_NOFOLLOW is the open(2) flag that rejects a final symlink component when a
// file is created or opened for writing (SPEC-F C-01, D-001).
const O_NOFOLLOW = syscall.O_NOFOLLOW

// EOF: "openflag_unix.go"
