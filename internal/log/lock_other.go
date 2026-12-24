// File: "lock_other.go"

//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package log

import "os"

// lockFile is a process-local no-op on platforms without syscall.Flock.
func lockFile(*os.File) error { return nil }

func unlockFile(*os.File) error { return nil }

// EOF: "lock_other.go"
