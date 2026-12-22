// File: "export_symlink_test.go"

package tui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// failingTerminalWriter returns an error from every write.
type failingTerminalWriter struct{}

// Write implements io.Writer and always fails.
func (failingTerminalWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// TestHandleExportRejectsSymlinkTarget is the TD-023 regression for D-001: the
// session export file is opened with O_NOFOLLOW, so a symlinked target is
// refused and the symlink target stays untouched.
func TestHandleExportRejectsSymlinkTarget(t *testing.T) {
	switch runtime.GOOS {
	case "windows", "plan9", "js", "wasip1":
		t.Skip("platform has no O_NOFOLLOW")
	}
	s := newSessionPickerTest(t)
	victim := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "out.jsonl")
	if err := os.Symlink(victim, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if got := s.handleExport([]string{link}); !strings.HasPrefix(got, "error: ") {
		t.Fatalf("handleExport = %q, want error", got)
	}
	if raw, err := os.ReadFile(victim); err != nil || string(raw) != "keep" {
		t.Fatalf("symlink target modified: %q err=%v", raw, err)
	}
}

// TestWriteTerminalQuietIgnoresWriteError is the TD-023 regression for D-022:
// terminal escape output is best-effort, so a failing writer must neither
// panic nor abort the render path.
func TestWriteTerminalQuietIgnoresWriteError(t *testing.T) {
	writeTerminalQuiet(failingTerminalWriter{}, "\x1b[?25h")
}

// EOF: "export_symlink_test.go"
