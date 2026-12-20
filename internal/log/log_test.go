// File: "log_test.go"

package log

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewWritesOnlyToProvidedWriter(t *testing.T) {
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = oldStdout }()

	var buf bytes.Buffer
	logger := New("debug", &buf)
	logger.Debug("marker", "key", "value")
	_ = w.Close()
	os.Stdout = oldStdout
	captured, _ := io.ReadAll(r)
	_ = r.Close()

	if !strings.Contains(buf.String(), "marker") || !strings.Contains(buf.String(), "level=DEBUG") {
		t.Errorf("logger output missing record: %q", buf.String())
	}
	if strings.Contains(string(captured), "marker") {
		t.Errorf("logger leaked to stdout: %q", string(captured))
	}
}

func TestNewFileWrites0600File(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "we.log")
	logger := NewFile("debug", path, 1, 1, 1)
	logger.Debug("file-marker", "key", "value")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("log file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("log file mode = %o, want 600", info.Mode().Perm())
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "file-marker") || !strings.Contains(string(data), "level=DEBUG") {
		t.Errorf("log file content = %q", data)
	}
}

// EOF: "log_test.go"
