// File: "read_open_unix.go"

//go:build unix

package tools

import "syscall"

// readOpenFlags refuse final symlink replacement and prevent blocking if a
// regular file is replaced with a FIFO before open.
const readOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// EOF: "read_open_unix.go"
