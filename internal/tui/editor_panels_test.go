// File: "editor_panels_test.go"

package tui

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestFullscreenEditorPanelsAnchor(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "frame-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = out.Close() })
	s := &session{cfg: config.Default(), ui: NewUIHost()}
	render := func(input string, rows int) {
		s.editBuffer = []rune(input)
		s.cursor = len(s.editBuffer)
		s.renderRawAt(out, s.editBuffer, 80, rows)
	}
	checkAbove := func(text string) {
		t.Helper()
		row := slices.IndexFunc(s.lastFrame, func(line string) bool { return strings.Contains(line, text) })
		if row < 0 || row >= s.editorTop-1 {
			t.Errorf("%q at row %d, want above editor row %d", text, row+1, s.editorTop)
		}
	}
	render("draft", 24)
	anchor := s.editorRow
	s.ui.SetWidget("above", "Plan item")
	s.ui.SetWidget("below", "Todo item\nAnother todo")
	for _, tc := range []struct{ input, candidate string }{
		{"/", "(1/"}, {"/think", "thinking"}, {"/thinking ", "minimal"}, {"/no-such-command", ""},
	} {
		render(tc.input, 24)
		if s.editorRow != anchor || s.editorTop != anchor || strings.TrimSpace(s.lastFrame[anchor-1]) != strings.TrimSpace(tc.input) {
			t.Errorf("%q: cursor/top = %d/%d, want %d; anchor text %q", tc.input, s.editorRow, s.editorTop, anchor, s.lastFrame[anchor-1])
		}
		checkAbove("Plan item")
		checkAbove("Todo item")
		if tc.candidate != "" {
			checkAbove(tc.candidate)
		}
	}
	s.ui.SetWidget("below", strings.Repeat("Todo item\n", 20))
	render("first\n/think", 8)
	if got := strings.TrimSpace(s.lastFrame[s.editorRow-1]); got != "/think" || s.editorTop != s.editorRow-1 || s.editorCol != 7 {
		t.Fatalf("crowded frame lost editor or cursor: top=%d row=%d col=%d text=%q", s.editorTop, s.editorRow, s.editorCol, got)
	}
}

func TestFullscreenCompletionGap(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "frame-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = out.Close() })
	s := &session{cfg: config.Default(), scrollbarMode: "always"}
	for range 30 {
		s.say("Transcript output")
	}
	render := func(input string, rows int) {
		s.editBuffer = []rune(input)
		s.cursor = len(s.editBuffer)
		s.renderRawAt(out, s.editBuffer, 80, rows)
	}
	render("draft", 24)
	anchor, visible := s.editorRow, s.renderedVisible
	render("/thinking ", 24)
	row := slices.IndexFunc(s.lastFrame, func(line string) bool { return strings.Contains(line, "→ off") })
	if row != s.renderedVisible+1 || row < 2 || strings.TrimSpace(s.lastFrame[row-1]) != "" || !strings.Contains(s.lastFrame[row-2], "Transcript output") {
		t.Fatalf("want transcript and a blank row before options: %q", s.lastFrame)
	}
	if s.editorRow != anchor {
		t.Fatalf("editor row = %d, want %d", s.editorRow, anchor)
	}
	render("draft", 24)
	if s.renderedVisible != visible {
		t.Fatalf("closed menu did not restore transcript height: got %d, want %d", s.renderedVisible, visible)
	}
	render("/thinking ", 6)
	if !slices.ContainsFunc(s.lastFrame, func(line string) bool { return strings.Contains(line, "→ off") }) {
		t.Fatalf("separator displaced the only option row in a small terminal: %q", s.lastFrame)
	}
}

// TestWidgetNewlineSplitsRows checks extension widget newlines become rows.
func TestWidgetNewlineSplitsRows(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "frame-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = out.Close() })
	s := &session{cfg: config.Default(), ui: NewUIHost()}
	s.editBuffer = []rune("draft")
	s.cursor = len(s.editBuffer)
	s.renderRawAt(out, s.editBuffer, 80, 24)
	s.ui.SetWidget("below", "Todo 0/6 done\n[ ] Собрать метрики")
	s.renderRawAt(out, s.editBuffer, 80, 24)
	row := slices.IndexFunc(s.lastFrame, func(line string) bool {
		return strings.Contains(line, "Todo 0/6 done")
	})
	if row < 0 {
		t.Fatalf("widget header not rendered: %q", s.lastFrame)
	}
	if strings.Contains(s.lastFrame[row], "\n") {
		t.Fatalf("widget header row contains a raw newline: %q", s.lastFrame[row])
	}
	if row+1 >= len(s.lastFrame) {
		t.Fatalf("widget item row missing after %d: %q", row, s.lastFrame)
	}
	if strings.Contains(s.lastFrame[row+1], "\n") {
		t.Fatalf("widget item row contains a raw newline: %q", s.lastFrame[row+1])
	}
	if got := strings.TrimSpace(s.lastFrame[row+1]); got != "[ ] Собрать метрики" {
		t.Fatalf("widget item row = %q, want %q", got, "[ ] Собрать метрики")
	}
}

// EOF: "editor_panels_test.go"
