// File: "lstat_linux.go"

//go:build linux

package idx

import "syscall"

// lstatEntry returns size, modification nanoseconds and regular-file flag
// for path without following a final symlink.
func lstatEntry(path string) (int64, int64, bool, bool) {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return 0, 0, false, false
	}
	regular := st.Mode&syscall.S_IFMT == syscall.S_IFREG
	return st.Size, st.Mtim.Nano(), regular, true
}

// EOF: "lstat_linux.go"
