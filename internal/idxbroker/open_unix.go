// File: "open_unix.go"

//go:build unix

package idxbroker

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// openNoFollow opens path read-only without following a final symlink.
func openNoFollow(path string) (*os.File, error) {
	// #nosec G304 -- O_NOFOLLOW helper opens a validated workspace path
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, fmt.Errorf("%w: symlink not allowed", ErrSymlink)
		}
		return nil, err
	}
	return f, nil
}

// EOF: "open_unix.go"
