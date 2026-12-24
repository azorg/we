// File: "io.go"

package redactcli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MaxInputBytes bounds the total input read by one invocation.
const MaxInputBytes = 64 << 20

// readInputs reads file operands, or stdin when no files are given. A "-"
// operand reads stdin. The combined input is bounded by MaxInputBytes.
func readInputs(files []string, stdin io.Reader) ([]byte, error) {
	if len(files) == 0 {
		data, err := readLimit(stdin, MaxInputBytes)
		if err != nil {
			return nil, err
		}
		return data, nil
	}
	var out bytes.Buffer
	for _, path := range files {
		remaining := int64(MaxInputBytes - out.Len())
		if remaining < 0 {
			return nil, errors.New("input exceeds size limit")
		}
		var r io.Reader
		var closer io.Closer
		if path == "-" {
			r = stdin
		} else {
			info, err := os.Stat(path)
			if err != nil {
				return nil, fmt.Errorf("cannot open input %s", path)
			}
			if info.IsDir() {
				return nil, fmt.Errorf("input %s is a directory", path)
			}
			// #nosec G304 -- input file path from an explicit CLI argument
			f, err := os.Open(path)
			if err != nil {
				return nil, fmt.Errorf("cannot open input %s", path)
			}
			r = f
			closer = f
		}
		data, err := readLimit(r, remaining)
		if closer != nil {
			_ = closer.Close()
		}
		if err != nil {
			if errors.Is(err, errLimitExceeded) {
				return nil, errors.New("input exceeds size limit")
			}
			return nil, fmt.Errorf("cannot read input %s", path)
		}
		out.Write(data)
	}
	return out.Bytes(), nil
}

var errLimitExceeded = errors.New("limit exceeded")

func readLimit(r io.Reader, max int64) ([]byte, error) {
	if r == nil {
		return nil, errors.New("empty input stream")
	}
	if max < 0 {
		max = 0
	}
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, errLimitExceeded
	}
	return data, nil
}

// atomicWriteFile writes data to a temporary file in the target directory and
// renames it into place. It creates parent directories with mode 0700 and
// refuses symlink or non-regular targets.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	if path == "" {
		return errors.New("empty output path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("cannot create output directory")
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return errors.New("target must be a regular file (symlinks are refused)")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot inspect target file")
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return errors.New("cannot create temporary output file")
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return errors.New("cannot set output permissions")
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return errors.New("cannot write output file")
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("cannot close output file")
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("cannot replace output file")
	}
	return nil
}

// writeOutput writes data to stdout or an atomic 0600 file.
func writeOutput(path string, data []byte, stdout io.Writer) error {
	if path == "" || path == "-" {
		if stdout == nil {
			return errors.New("stdout is unavailable")
		}
		if _, err := stdout.Write(data); err != nil {
			return errors.New("cannot write output")
		}
		return nil
	}
	if err := atomicWriteFile(path, data, 0o600); err != nil {
		return err
	}
	return nil
}

// isTerminalWriter reports whether w is a character device terminal.
func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// expandUserPath expands a leading ~ or ~/ to the current user's home
// directory. Other paths are returned unchanged.
func expandUserPath(path string) string {
	if path == "" || path == "-" {
		return path
	}
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// terminalWidth returns COLUMNS when valid, otherwise 80.
func terminalWidth() int {
	if raw := strings.TrimSpace(os.Getenv("COLUMNS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return 80
}

// EOF: "io.go"
