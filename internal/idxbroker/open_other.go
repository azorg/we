// File: "open_other.go"

//go:build !unix

package idxbroker

import (
	"fmt"
	"os"
)

// openNoFollow opens path read-only after checking with Lstat that the final
// entry is a regular file and not a symlink.
func openNoFollow(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: symlink not allowed", ErrSymlink)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", ErrNotRegular)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: not a regular file", ErrNotRegular)
	}
	return f, nil
}

// EOF: "open_other.go"
