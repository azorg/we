// File: "lock_unix.go"

//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package log

import (
	"os"
	"syscall"
)

func lockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}

func unlockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

// EOF: "lock_unix.go"
