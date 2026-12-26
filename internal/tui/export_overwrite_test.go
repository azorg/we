// File: "export_overwrite_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	sessionpkg "github.com/azorg/we/internal/session"
)

// TestHandleExportRefusesExistingExplicitTarget is the BUG 0143 regression:
// a TUI export with an explicit path must not truncate an existing workspace
// file even when completion inserts it; the default target and a fresh
// explicit path remain writable.
func TestHandleExportRefusesExistingExplicitTarget(t *testing.T) {
	s := setupTestSession(t)
	s.store = sessionpkg.NewFileStore(t.TempDir())
	s.sess = &sessionpkg.Session{Header: sessionpkg.Header{ID: "export-guard"}}
	sentinel := filepath.Join(s.opts.WorkDir, "AGENT-LOG.md")
	if err := os.WriteFile(sentinel, []byte("# keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.handleExport([]string{"--html", "AGENT-LOG.md"}); !strings.HasPrefix(got, "error: ") {
		t.Fatalf("existing explicit export = %q, want error", got)
	}
	if raw, err := os.ReadFile(sentinel); err != nil || string(raw) != "# keep\n" {
		t.Fatalf("existing file modified: %q err=%v", raw, err)
	}
	if got := s.handleExport([]string{"--html"}); got != "session exported (html): "+filepath.Join(s.opts.WorkDir, "export-guard.html") {
		t.Fatalf("default HTML export = %q", got)
	}
	if got := s.handleExport([]string{"--html"}); got != "session exported (html): "+filepath.Join(s.opts.WorkDir, "export-guard.html") {
		t.Fatalf("repeated default HTML export = %q", got)
	}
	fresh := filepath.Join(s.opts.WorkDir, "fresh.data")
	if got := s.handleExport([]string{"--html", fresh}); got != "session exported (html): "+fresh {
		t.Fatalf("fresh explicit export = %q", got)
	}
}

// TestPathCompletionStillOffersWorkspaceFiles guards the path-completion
// contract for /export and /import (Tab acceptance stays explicit): the
// empty path prefix still lists files, and Tab still accepts a candidate.
func TestPathCompletionStillOffersWorkspaceFiles(t *testing.T) {
	s := setupTestSession(t)
	if err := os.WriteFile(filepath.Join(s.opts.WorkDir, "AGENT-LOG.md"), []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	complete := func(line string) []completionItem {
		s.editBuffer = []rune(line)
		s.cursor = len(s.editBuffer)
		s.completionKey = ""
		s.completionDismissed = false
		s.completionIdx = 0
		return s.computeCompletions()
	}
	for _, line := range []string{"/export ", "/export --html ", "/import ", "/import --html "} {
		items := complete(line)
		if len(items) == 0 || items[0].Value != "AGENT-LOG.md" {
			t.Errorf("%q completions = %+v, want AGENT-LOG.md first", line, items)
		}
	}
	complete("/export --html ")
	s.handleKeyName(t.Context(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "/export --html AGENT-LOG.md" {
		t.Fatalf("Tab completion = %q, want explicit path inserted", got)
	}
}

// EOF: "export_overwrite_test.go"
