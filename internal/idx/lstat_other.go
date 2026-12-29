// File: "lstat_other.go"

//go:build !linux

package idx

import "os"

// lstatEntry returns size, modification nanoseconds and regular-file flag
// for path without following a final symlink.
func lstatEntry(path string) (int64, int64, bool, bool) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, 0, false, false
	}
	return info.Size(), info.ModTime().UnixNano(), info.Mode().IsRegular(), true
}

// EOF: "lstat_other.go"
