// File: "enter_completion_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/ext"
)

// TestEnterSubmitsTypedInputWithoutApplyingCompletion is the BUG 0144
// regression: Enter must submit the editor text exactly as typed even while a
// live autocomplete menu is open; only Tab/Shift+Tab may accept a completion.
func TestEnterSubmitsTypedInputWithoutApplyingCompletion(t *testing.T) {
	ctx := context.Background()

	t.Run("command name", func(t *testing.T) {
		s := setupTestSession(t)
		s.rawMode = true
		s.editBuffer = []rune("/he")
		s.cursor = len(s.editBuffer)
		if items := s.syncCompletions(); len(items) == 0 || items[0].Value != "/help" {
			t.Fatalf("/he completions = %+v, want /help", items)
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if len(s.cmdHist) == 0 || s.cmdHist[len(s.cmdHist)-1] != "/he" {
			t.Fatalf("submitted command history = %v, want /he", s.cmdHist)
		}
		if got := transcriptText(s); !strings.Contains(got, `unknown command "/he"`) {
			t.Fatalf("transcript = %q, want unknown /he error", got)
		}
	})

	t.Run("argument value", func(t *testing.T) {
		s := setupTestSession(t)
		s.rawMode = true
		before := s.thinking
		s.editBuffer = []rune("/thinking h")
		s.cursor = len(s.editBuffer)
		if items := s.syncCompletions(); len(items) == 0 || items[0].Value != "high" {
			t.Fatalf("/thinking h completions = %+v, want high", items)
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if len(s.cmdHist) == 0 || s.cmdHist[len(s.cmdHist)-1] != "/thinking h" {
			t.Fatalf("submitted command history = %v, want /thinking h", s.cmdHist)
		}
		if s.thinking != before {
			t.Fatalf("thinking changed from %q to %q after Enter", before, s.thinking)
		}
	})

	t.Run("extension subcommand", func(t *testing.T) {
		s := setupTestSession(t)
		s.rawMode = true
		var calls [][]string
		s.opts.ExtensionCommands = []ExtensionCommand{{
			Name: "probe", Description: "probe command",
			Subcommands: []ext.CommandSubcommand{{Name: "alpha"}, {Name: "beta"}},
			Run: func(args []string) (string, error) {
				calls = append(calls, slices.Clone(args))
				return "probe done", nil
			},
		}}
		s.editBuffer = []rune("/probe al")
		s.cursor = len(s.editBuffer)
		if items := s.syncCompletions(); len(items) == 0 || items[0].Value != "alpha" {
			t.Fatalf("/probe al completions = %+v, want alpha", items)
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if len(calls) != 1 || !slices.Equal(calls[0], []string{"al"}) {
			t.Fatalf("handler args = %v, want [al]", calls)
		}
	})

	t.Run("explicit subcommand selection is applied on Enter", func(t *testing.T) {
		s := setupTestSession(t)
		s.rawMode = true
		var calls [][]string
		s.opts.ExtensionCommands = []ExtensionCommand{{
			Name: "probe", Description: "probe command",
			Subcommands: []ext.CommandSubcommand{{Name: "alpha"}, {Name: "beta"}},
			Run: func(args []string) (string, error) {
				calls = append(calls, slices.Clone(args))
				return "probe done", nil
			},
		}}
		s.editBuffer = []rune("/probe ")
		s.cursor = len(s.editBuffer)
		if items := s.syncCompletions(); len(items) < 2 {
			t.Fatalf("/probe completions = %+v, want alpha and beta", items)
		}
		s.handleKeyName(ctx, "down", 0, nil)
		if s.completionIdx != 1 {
			t.Fatalf("Down selection = %d, want 1", s.completionIdx)
		}
		if got := string(s.editBuffer); got != "/probe " {
			t.Fatalf("Down changed editor before Enter: %q", got)
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if len(calls) != 1 || !slices.Equal(calls[0], []string{"beta"}) {
			t.Fatalf("handler args = %v, want [beta]", calls)
		}
	})

	t.Run("path export", func(t *testing.T) {
		s := setupTestSession(t)
		s.rawMode = true
		s.store = sessionpkg.NewFileStore(t.TempDir())
		s.sess = &sessionpkg.Session{Header: sessionpkg.Header{ID: "enter-export"}}
		sentinel := filepath.Join(s.opts.WorkDir, "AGENT-LOG.md")
		if err := os.WriteFile(sentinel, []byte("# keep\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.opts.WorkDir, "aaa.txt"), []byte("other\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s.editBuffer = []rune("/export --html ")
		s.cursor = len(s.editBuffer)
		items := s.syncCompletions()
		if len(items) == 0 || items[0].Value != "AGENT-LOG.md" {
			t.Fatalf("/export --html completions = %+v, want AGENT-LOG.md", items)
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if len(s.cmdHist) == 0 || s.cmdHist[len(s.cmdHist)-1] != "/export --html" {
			t.Fatalf("submitted command history = %v, want /export --html", s.cmdHist)
		}
		if raw, err := os.ReadFile(sentinel); err != nil || string(raw) != "# keep\n" {
			t.Fatalf("sentinel modified by Enter: %q err=%v", raw, err)
		}
		defaultHTML := filepath.Join(s.opts.WorkDir, "enter-export.html")
		if raw, err := os.ReadFile(defaultHTML); err != nil || !strings.Contains(string(raw), "<!DOCTYPE html>") {
			t.Fatalf("default HTML export missing: err=%v len=%d", err, len(raw))
		}
	})

	t.Run("at mention", func(t *testing.T) {
		s := setupTestSession(t)
		s.rawMode = true
		s.atForceSync = true
		sentinel := filepath.Join(s.opts.WorkDir, "AGENT-LOG.md")
		if err := os.WriteFile(sentinel, []byte("# keep\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s.editBuffer = []rune("@AGEN")
		s.cursor = len(s.editBuffer)
		items := s.syncCompletions()
		if len(items) == 0 || items[0].Value != "@AGENT-LOG.md" {
			t.Fatalf("@AGEN completions = %+v, want @AGENT-LOG.md", items)
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if len(s.hist) == 0 || s.hist[len(s.hist)-1] != "@AGEN" {
			t.Fatalf("submitted prompt history = %v, want @AGEN", s.hist)
		}
		if raw, err := os.ReadFile(sentinel); err != nil || string(raw) != "# keep\n" {
			t.Fatalf("sentinel modified by @ Enter: %q err=%v", raw, err)
		}
	})

	t.Run("tab still accepts", func(t *testing.T) {
		s := setupTestSession(t)
		s.rawMode = true
		var calls [][]string
		s.opts.ExtensionCommands = []ExtensionCommand{{
			Name: "probe", Description: "probe command",
			Subcommands: []ext.CommandSubcommand{{Name: "alpha"}},
			Run: func(args []string) (string, error) {
				calls = append(calls, slices.Clone(args))
				return "probe done", nil
			},
		}}
		s.editBuffer = []rune("/probe al")
		s.cursor = len(s.editBuffer)
		if items := s.syncCompletions(); len(items) == 0 {
			t.Fatal("/probe al produced no completions")
		}
		s.handleKeyName(ctx, "tab", 0, nil)
		if got := string(s.editBuffer); got != "/probe alpha" {
			t.Fatalf("Tab buffer = %q, want /probe alpha", got)
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if len(calls) != 1 || !slices.Equal(calls[0], []string{"alpha"}) {
			t.Fatalf("handler args after Tab+Enter = %v, want [alpha]", calls)
		}
	})
}

func TestEnterSubmitsThinkingWithoutSelection(t *testing.T) {
	ctx := context.Background()
	s := setupTestSession(t)
	s.rawMode = true
	s.editBuffer = []rune("/thinking ")
	s.cursor = len(s.editBuffer)
	before := s.thinking
	if items := s.syncCompletions(); len(items) == 0 {
		t.Fatal("/thinking produced no completions")
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.thinking != before {
		t.Fatalf("thinking changed from %q to %q after Enter without selection", before, s.thinking)
	}
	if len(s.cmdHist) == 0 || s.cmdHist[len(s.cmdHist)-1] != "/thinking" {
		t.Fatalf("submitted command history = %v, want /thinking", s.cmdHist)
	}
}

func TestEnterAppliesExplicitThinkingSelection(t *testing.T) {
	ctx := context.Background()
	s := setupTestSession(t)
	s.rawMode = true
	s.editBuffer = []rune("/thinking ")
	s.cursor = len(s.editBuffer)
	items := s.syncCompletions()
	target := -1
	for i, it := range items {
		if it.Value == "high" {
			target = i
			break
		}
	}
	if target < 0 {
		t.Fatalf("/thinking completions = %+v, want high", items)
	}
	for s.completionIdx < target {
		s.handleKeyName(ctx, "down", 0, nil)
	}
	if got := string(s.editBuffer); got != "/thinking " {
		t.Fatalf("arrow selection changed editor before Enter: %q", got)
	}
	if s.completionChoice != "high" {
		t.Fatalf("explicit selection = %q, want high", s.completionChoice)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.thinking != "high" {
		t.Fatalf("thinking after Enter = %q, want high", s.thinking)
	}
	if len(s.cmdHist) == 0 || s.cmdHist[len(s.cmdHist)-1] != "/thinking high" {
		t.Fatalf("submitted command history = %v, want /thinking high", s.cmdHist)
	}
}

// EOF: "enter_completion_test.go"
