// File: "nofollow_other.go"

//go:build !unix

package main

import "os"

// openNoFollow opens a path (platform has no O_NOFOLLOW; callers check
// the regular file mode after opening).
func openNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}
