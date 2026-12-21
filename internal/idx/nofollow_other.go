// File: "nofollow_other.go"

//go:build !unix

package idx

import "os"

// openNoFollow opens a path (platform has no O_NOFOLLOW; callers check
// the regular file mode after opening).
func openNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}

// EOF: "nofollow_other.go"
