// File: "log_test.go"

package log

import (
	"bytes"
	"io"
	"os"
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

// EOF: "log_test.go"
