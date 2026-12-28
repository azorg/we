// File: "readfile_linux.go"

//go:build linux

package idx

import (
	"errors"
	"os"
	"syscall"
)

// readRegularFile reads a regular file without following a symlink. It uses
// raw file-descriptor syscalls and a stat-sized buffer to keep per-file scan
// overhead low.
func readRegularFile(path string, maxBytes int64) ([]byte, error) {
	fd, err := openNoFollowFD(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer func() { _ = syscall.Close(fd) }()
	var st syscall.Stat_t
	for {
		err = syscall.Fstat(fd, &st)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		return nil, &os.PathError{Op: "stat", Path: path, Err: err}
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return nil, errors.New("not a regular file")
	}
	if st.Size < 0 || st.Size > maxBytes {
		return nil, errors.New("file size limit")
	}
	capHint := st.Size + 1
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
				return nil, errors.New("file size limit")
			}
			next := cap(data) * 2
			if next <= cap(data) || int64(next) > maxBytes+1 {
				next = int(maxBytes + 1)
			}
			if next <= len(data) {
				return nil, errors.New("file size limit")
			}
			grown := make([]byte, len(data), next)
			copy(grown, data)
			data = grown
		}
		n, rerr := syscall.Read(fd, data[len(data):cap(data)])
		if rerr == syscall.EINTR {
			continue
		}
		if rerr != nil {
			return nil, &os.PathError{Op: "read", Path: path, Err: rerr}
		}
		if n == 0 {
			return data, nil
		}
		data = data[:len(data)+n]
		if int64(len(data)) > maxBytes {
			return nil, errors.New("file size limit")
		}
	}
}

// openNoFollowFD opens path read-only without following a final symlink.
func openNoFollowFD(path string) (int, error) {
	for {
		// #nosec G304 -- O_NOFOLLOW helper opens a validated workspace path
		fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err == syscall.EINTR {
			continue
		}
		return fd, err
	}
}

// EOF: "readfile_linux.go"
