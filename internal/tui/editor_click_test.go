// File: "editor_click_test.go"

package tui

import (
	"os"
	"strings"
	"testing"
)

func TestEditorClickVisualRows(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "frame-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	long := strings.Repeat("x", 100)
	for _, tc := range []struct {
		name, input string
		fromBottom  int
		x, want     int
	}{
		{"other row", long, 1, 3, 2},
		{"reserved column", long, 1, 80, 78},
		{"repeated lines", "same\nsame", 0, 3, 7},
		{"wide cell after LF", "я\n界a", 0, 2, 2},
		{"after grapheme", "я\n界e\u0301a", 0, 4, 5},
		{"empty last line", "я\n", 0, 5, 2},
		{"scrolled window", strings.Repeat("a\n", 30) + long, 1, 3, 62},
		{"word wrap", strings.Repeat("word ", 16), 0, 3, 77},
		{"wrapped tail", long, 0, 3, 81},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := editorTestSession()
			s.cfg.FullscreenCopyOnSelect = false
			s.editBuffer = []rune(tc.input)
			s.cursor = len(s.editBuffer)
			s.renderRawAt(out, s.editBuffer, 80, 24)
			y := s.editorRow - tc.fromBottom
			s.handleMouse(0, tc.x, y, true, out)
			s.handleMouse(0, tc.x, y, false, out)
			if s.cursor != tc.want {
				t.Fatalf("cursor = %d, want rune %d", s.cursor, tc.want)
			}
		})
	}
}

func TestEditorClickWrappedSelection(t *testing.T) {
	s := editorTestSession()
	s.cfg.FullscreenCopyOnSelect = false
	s.lastFrameCols = 80
	s.editBuffer = []rune(strings.Repeat("word ", 16) + "tail")
	s.editorLinesRendered, _, _ = wrapEditorInput(s.editBuffer, 0, s.editorWrapWidth())
	s.editorTopRow, s.editorRowsRendered, s.editorRow = 19, 2, 19
	for i, want := range []string{"", "word", "word tail"} {
		s.handleMouse(0, 3, 20, true, nil)
		s.handleMouse(0, 3, 20, false, nil)
		if got := s.editorSelectedText(); s.cursor != 77 || got != want {
			t.Fatalf("click %d: cursor=%d selection=%q, want 77 and %q", i+1, s.cursor, got, want)
		}
	}
}

func TestEditorClickKeepsScrolledTarget(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "frame-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	s := editorTestSession()
	s.cfg.FullscreenCopyOnSelect = false
	s.editBuffer = []rune(strings.Repeat("first\n", 25) + "right\nwrong\nfinal")
	s.cursor = len(s.editBuffer)
	s.renderRawAt(out, s.editBuffer, 80, 24)
	y := s.editorRow - 2
	for i := 0; i < 2; i++ {
		s.handleMouse(0, 2, y, true, out)
		s.renderRawAt(out, s.editBuffer, 80, 24)
		s.handleMouse(0, 2, y, false, out)
		if s.editorRow != y {
			t.Fatalf("click moved the target from screen row %d to %d", y, s.editorRow)
		}
	}
	if got := s.editorSelectedText(); got != "right" {
		t.Fatalf("double click selected %q, want right", got)
	}
}

// EOF: "editor_click_test.go"
