// File: "import_format.go"

package session

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// Session interchange format names accepted by FileStore.ImportFormat.
const (
	// ImportFormatAuto selects the format by extension and content sniffing.
	ImportFormatAuto = "auto"

	// ImportFormatJSONL selects the JSONL session file format.
	ImportFormatJSONL = "jsonl"

	// ImportFormatHTML selects the self-contained HTML session format.
	ImportFormatHTML = "html"
)

// sessionFileFormat resolves an import format name and auto-detects it from
// path when format is empty or "auto".
func sessionFileFormat(path, format string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(format))
	switch name {
	case "", ImportFormatAuto:
		return detectSessionFileFormat(path), nil
	case ImportFormatJSONL, ImportFormatHTML:
		return name, nil
	default:
		return "", fmt.Errorf("session: unknown import format %q (auto|jsonl|html)", format)
	}
}

// detectSessionFileFormat inspects the path extension, then the leading bytes
// of the file: HTML documents start with a markup tag, everything else is
// treated as JSONL.
func detectSessionFileFormat(path string) string {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") {
		return ImportFormatHTML
	}
	if strings.HasSuffix(lower, ".jsonl") {
		return ImportFormatJSONL
	}
	// #nosec G304 -- path is an explicit session import file
	f, err := os.Open(path)
	if err != nil {
		return ImportFormatJSONL
	}
	defer func() { _ = f.Close() }()
	var buf [512]byte
	n, _ := f.Read(buf[:])
	head := strings.TrimSpace(strings.TrimPrefix(string(buf[:n]), "\ufeff"))
	if strings.HasPrefix(head, "<") {
		return ImportFormatHTML
	}
	return ImportFormatJSONL
}

// readSessionFileLimited reads a regular session file up to limit bytes and
// rejects symlinks and non-regular files before reading.
func readSessionFileLimited(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("session: symlink import is not allowed: %s", path)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("session: import path is not a regular file: %s", path)
	}
	// #nosec G304 -- path is an explicit session import file
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("session: import file exceeds %d bytes", limit)
	}
	return data, nil
}

// LoadFile loads a session from a JSONL or HTML session file path. Stored
// session IDs are loaded through Load instead.
func (s *FileStore) LoadFile(ctx context.Context, path string) (*Session, error) {
	format, err := sessionFileFormat(path, "")
	if err != nil {
		return nil, err
	}
	if format == ImportFormatHTML {
		data, err := readSessionFileLimited(path, htmlImportMaxBytes)
		if err != nil {
			return nil, err
		}
		return ParseHTML(data)
	}
	return s.Load(ctx, path)
}

// ImportFormat reads a JSONL or HTML session from path and stores it,
// preserving its ID/cwd. When the ID already exists, a new ID is assigned
// unless overwrite is true. format is "auto" (default), "jsonl" or "html".
func (s *FileStore) ImportFormat(ctx context.Context, path, format string, overwrite bool) (*Session, error) {
	resolved, err := sessionFileFormat(path, format)
	if err != nil {
		return nil, err
	}
	var sess *Session
	if resolved == ImportFormatHTML {
		data, readErr := readSessionFileLimited(path, htmlImportMaxBytes)
		if readErr != nil {
			return nil, fmt.Errorf("session: import HTML: %w", readErr)
		}
		sess, err = ParseHTML(data)
	} else {
		sess, err = s.Load(ctx, path)
	}
	if err != nil {
		return nil, err
	}
	if sess.Header.ID == "" {
		sess.Header.ID = NewID()
	}
	if _, statErr := os.Stat(s.path(sess.Header.ID)); statErr == nil && !overwrite {
		sess.Header.ID = NewID()
	}
	if err := s.Save(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// EOF: "import_format.go"
