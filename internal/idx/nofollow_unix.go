// File: "nofollow_unix.go"

//go:build unix

package idx

import (
	"os"
	"syscall"
)

// openNoFollow opens a path without following a final symlink.
func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
}

// EOF: "nofollow_unix.go"
