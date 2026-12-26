// File: "fs_commands_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func lsTestSession(t *testing.T) (*session, string) {
	t.Helper()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "alpha.txt"), make([]byte, 10240), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "beta.md"), []byte("beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".hidden"), []byte("h\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "subdir", "file.txt"), []byte("nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{opts: Options{WorkDir: ws}, cfg: config.Default()}
	return s, ws
}

func TestPWDCommand(t *testing.T) {
	s, ws := lsTestSession(t)
	abs, err := filepath.Abs(ws)
	if err != nil {
		t.Fatal(err)
	}
	if out := s.handleCommand("/pwd"); out != abs {
		t.Fatalf("/pwd = %q, want %q", out, abs)
	}
	if out := s.handleCommand("/pwd extra"); !strings.HasPrefix(out, "error: pwd:") {
		t.Fatalf("/pwd extra = %q, want usage error", out)
	}
}

func TestLSCommandSystemOrFallback(t *testing.T) {
	s, _ := lsTestSession(t)
	out := s.handleCommand("/ls")
	if !strings.Contains(out, "alpha.txt") || !strings.Contains(out, "subdir") {
		t.Fatalf("/ls = %q", out)
	}
	if strings.Contains(out, ".hidden") {
		t.Fatalf("/ls should hide dotfiles by default: %q", out)
	}
	all := s.handleCommand("/ls -a")
	if !strings.Contains(all, ".hidden") {
		t.Fatalf("/ls -a missing hidden entry: %q", all)
	}
	long := s.handleCommand("/ls -l alpha.txt")
	line := strings.TrimSpace(long)
	if !strings.HasPrefix(line, "-") || !strings.Contains(line, "alpha.txt") || !strings.Contains(line, "10240") {
		t.Fatalf("/ls -l alpha.txt = %q", long)
	}
	human := s.handleCommand("/ls -lh alpha.txt")
	if !strings.Contains(human, "10K") || !strings.Contains(human, "alpha.txt") {
		t.Fatalf("/ls -lh alpha.txt = %q", human)
	}
	dirOnly := strings.TrimSpace(s.handleCommand("/ls -d subdir"))
	if dirOnly != "subdir" {
		t.Fatalf("/ls -d subdir = %q", dirOnly)
	}
	if missing := s.handleCommand("/ls missing-path"); !strings.HasPrefix(missing, "error: ls:") || !strings.Contains(missing, "missing-path") {
		t.Fatalf("/ls missing-path = %q", missing)
	}
	help := s.handleCommand("/help /ls")
	if !strings.Contains(help, "Usage: /ls [ls-arguments...]") {
		t.Fatalf("/help /ls = %q", help)
	}
}

func TestLSSubmitWithCursorInsideCommand(t *testing.T) {
	for _, tc := range []struct{ draft, prefix, want string }{
		{"ls", "/", "ls"},
		{"ls -a", "/", "ls -a"},
		{"ls", "/l", "lls"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			s, _ := lsTestSession(t)
			s.bindings = LoadKeybindings("")
			ctx := context.Background()
			s.insertText(tc.draft)
			s.handleKeyName(ctx, "home", 0, nil)
			s.insertText(tc.prefix)
			s.handleKeyName(ctx, "enter", 0, nil)
			out := transcriptText(s)
			if tc.want == "lls" {
				if !strings.Contains(out, `unknown command "/lls"`) {
					t.Fatalf("unknown slash command was not submitted as typed: %q", out)
				}
				return
			}
			if !strings.Contains(out, "alpha.txt") || strings.Contains(out, "error:") ||
				strings.Contains(out, ".hidden") != (tc.want == "ls -a") {
				t.Fatalf("/%s output = %q", tc.want, out)
			}
		})
	}
}

func TestLSCommandFallbackFlags(t *testing.T) {
	s, _ := lsTestSession(t)
	t.Setenv("PATH", t.TempDir())
	out := s.handleCommand("/ls")
	if !strings.Contains(out, "alpha.txt") || strings.Contains(out, ".hidden") {
		t.Fatalf("fallback /ls = %q", out)
	}
	if all := s.handleCommand("/ls -a"); !strings.Contains(all, ".hidden") || !strings.Contains(all, ".") {
		t.Fatalf("fallback /ls -a = %q", all)
	}
	if cls := s.handleCommand("/ls -F"); !strings.Contains(cls, "subdir/") {
		t.Fatalf("fallback /ls -F = %q", cls)
	}
	rec := s.handleCommand("/ls -R")
	if !strings.Contains(rec, "subdir:") || !strings.Contains(rec, "file.txt") {
		t.Fatalf("fallback /ls -R = %q", rec)
	}
	if first := strings.Split(s.handleCommand("/ls -S"), "\n")[0]; first != "alpha.txt" {
		t.Fatalf("fallback /ls -S first = %q", first)
	}
	if first := strings.Split(s.handleCommand("/ls -r"), "\n")[0]; first != "subdir" {
		t.Fatalf("fallback /ls -r first = %q", first)
	}
	if long := s.handleCommand("/ls -lh alpha.txt"); !strings.Contains(long, "10K") {
		t.Fatalf("fallback /ls -lh = %q", long)
	}
	if out := s.handleCommand("/ls -- alpha.txt"); !strings.Contains(out, "alpha.txt") {
		t.Fatalf("fallback /ls -- alpha.txt = %q", out)
	}
	// -h/--help go to ls, not to we command help: with ls unavailable the
	// fallback rejects the unsupported option instead of showing we help.
	if out := s.handleCommand("/ls --help"); !strings.HasPrefix(out, "error: ls:") || strings.Contains(out, "Usage: /ls") {
		t.Fatalf("/ls --help = %q, want ls argument handling", out)
	}
	if out := s.handleCommand("/ls --color=auto"); !strings.HasPrefix(out, "error: ls:") {
		t.Fatalf("fallback /ls --color=auto = %q", out)
	}
}

func TestLSAndPWDCompletion(t *testing.T) {
	s, _ := lsTestSession(t)
	set := func(text string) []completionItem {
		s.editBuffer = []rune(text)
		s.cursor = len(s.editBuffer)
		s.completionKey = ""
		s.completionDismissed = false
		s.completionIdx = 0
		return s.computeCompletions()
	}
	hasValue := func(items []completionItem, value string) bool {
		for _, it := range items {
			if it.Value == value {
				return true
			}
		}
		return false
	}
	if items := set("/ls -"); !hasValue(items, "-l") || !hasValue(items, "-h") {
		t.Fatalf("/ls - completions = %+v", items)
	}
	if items := set("/ls "); !hasValue(items, "subdir/") || !hasValue(items, "-l") {
		t.Fatalf("/ls completions = %+v", items)
	}
	if items := set("/ls su"); !hasValue(items, "subdir/") {
		t.Fatalf("/ls su completions = %+v", items)
	}
	if items := set("/pwd "); len(items) != 0 {
		t.Fatalf("/pwd completions = %+v", items)
	}
}

// EOF: "fs_commands_test.go"
