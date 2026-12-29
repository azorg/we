// File: "readfile_other.go"

//go:build !linux

package idx

import (
	"io"
)

// readRegularFile reads a regular file without following a symlink.
func readRegularFile(path string, maxBytes int64) ([]byte, error) {
	f, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errReadNotRegular
	}
	size := st.Size()
	if size < 0 || size > maxBytes {
		return nil, errReadSizeLimit
	}
	capHint := size + 1
	if capHint < 512 {
		capHint = 512
	}
	if capHint > maxBytes+1 {
		capHint = maxBytes + 1
	}
	if capHint < 1 {
		capHint = 1
	}
	data := make([]byte, 0, capHint)
	for {
		if len(data) == cap(data) {
			if int64(len(data)) > maxBytes {
				return nil, errReadSizeLimit
			}
			next := cap(data) * 2
			if next <= cap(data) || int64(next) > maxBytes+1 {
				next = int(maxBytes + 1)
			}
			if next <= len(data) {
				return nil, errReadSizeLimit
			}
			grown := make([]byte, len(data), next)
			copy(grown, data)
			data = grown
		}
		n, rerr := f.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]
		if int64(len(data)) > maxBytes {
			return nil, errReadSizeLimit
		}
		if rerr == io.EOF {
			return data, nil
		}
		if rerr != nil {
			return nil, rerr
		}
	}
}

// EOF: "readfile_other.go"
