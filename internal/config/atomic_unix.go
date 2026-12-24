// File: "atomic_unix.go"

//go:build !windows

package config

import (
	"os"
	"syscall"
)

// preserveConfigOwner copies the owner and group of an existing file to the
// temporary file before rename (best-effort; requires appropriate privileges).
func preserveConfigOwner(f *os.File, path string) {
	fi, err := os.Stat(path)
	if err != nil {
		return
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	_ = f.Chown(int(st.Uid), int(st.Gid))
}

// syncConfigDir flushes directory metadata after rename (best-effort).
func syncConfigDir(dir string) {
	// #nosec G304 -- opens the fixed parent directory for an atomic rename
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

// EOF: "atomic_unix.go"
