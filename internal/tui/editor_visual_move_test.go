// File: "editor_visual_move_test.go"

package tui

import (
	"context"
	"strings"
	"testing"
)

// TestSoftWrapUpDownMovesVisualRows reproduces BUG 0036: Up/Down must move the
// cursor across soft-wrapped visual rows of a single logical line, matching pi
// (Up from the first visual row jumps to the line start; Down from the last
// visual row jumps to the line end).
func TestSoftWrapUpDownMovesVisualRows(t *testing.T) {
	s := editorTestSession()
	s.lastFrameCols = 80
	long := strings.Repeat("x", 100)
	s.editBuffer = []rune(long)
	s.cursor = len(s.editBuffer)

	s.moveUp()
	if s.cursor != 21 {
		t.Fatalf("Up from wrapped tail: cursor = %d, want 21", s.cursor)
	}
	s.moveUp()
	if s.cursor != 0 {
		t.Fatalf("Up from first visual row: cursor = %d, want 0 (line start)", s.cursor)
	}
	s.moveUp()
	if s.cursor != 0 {
		t.Fatalf("Up at top without history: cursor = %d, want 0", s.cursor)
	}
	s.moveDown()
	if s.cursor != 79 {
		t.Fatalf("Down to second visual row: cursor = %d, want 79", s.cursor)
	}
	s.moveDown()
	if s.cursor != len(s.editBuffer) {
		t.Fatalf("Down at last visual row: cursor = %d, want %d (line end)", s.cursor, len(s.editBuffer))
	}
	s.moveDown()
	if s.cursor != len(s.editBuffer) {
		t.Fatalf("Down at line end: cursor = %d, want %d", s.cursor, len(s.editBuffer))
	}
}

// TestSoftWrapStickyVisualColumn checks the pi sticky-column rule across a
// short wrapped row: the preferred visual column is restored on a wider row.
func TestSoftWrapStickyVisualColumn(t *testing.T) {
	s := editorTestSession()
	s.lastFrameCols = 20
	s.editBuffer = []rune(strings.Repeat("a", 20) + "bb\nccccccccc")
	// Wrap width 19 (cols-1): row0 [0,19), row1 [19,22) "abb", row2 [23,32).
	s.cursor = 5
	s.moveDown()
	if s.cursor != 22 {
		t.Fatalf("Down onto short row: cursor = %d, want 22 (row end)", s.cursor)
	}
	if !s.preferredVisualSet || s.preferredVisualCol != 5 {
		t.Fatalf("preferred column = %d set=%v, want 5 true", s.preferredVisualCol, s.preferredVisualSet)
	}
	s.moveDown()
	if s.cursor != 28 {
		t.Fatalf("Down to wide row: cursor = %d, want 28 (col 5 restored)", s.cursor)
	}
	if s.preferredVisualSet {
		t.Fatalf("preferred column must be cleared after restore, got %d", s.preferredVisualCol)
	}
	// Typing resets the sticky column.
	s.cursor = 5
	s.moveDown()
	s.insertText("Z")
	if s.preferredVisualSet {
		t.Fatalf("typing must reset preferred column, got %d", s.preferredVisualCol)
	}
}

// TestSoftWrapUpDownHistory checks that history is only reached on the first
// or last visual line (pi parity), and that the cursor moves to the line
// start/end before leaving the buffer.
func TestSoftWrapUpDownHistory(t *testing.T) {
	s := editorTestSession()
	s.lastFrameCols = 20
	s.hist = []string{"first", "second"}
	s.histIdx = len(s.hist)
	wrapped := strings.Repeat("abcdefghij", 3) // 30 runes: rows [0,20) and [20,30)
	s.editBuffer = []rune(wrapped)
	s.cursor = len(s.editBuffer)

	s.moveUp()
	if s.cursor != 11 || string(s.editBuffer) != wrapped {
		t.Fatalf("Up inside wrapped line: cursor=%d buffer=%q", s.cursor, string(s.editBuffer))
	}
	s.moveUp()
	if s.cursor != 0 || string(s.editBuffer) != wrapped {
		t.Fatalf("Up to line start must not browse history: cursor=%d buffer=%q", s.cursor, string(s.editBuffer))
	}
	s.moveUp()
	if s.histIdx != 1 || string(s.editBuffer) != "second" {
		t.Fatalf("Up at line start: histIdx=%d buffer=%q, want 1/second", s.histIdx, string(s.editBuffer))
	}
	s.moveUp()
	if s.histIdx != 0 || string(s.editBuffer) != "first" {
		t.Fatalf("Up browsing history: histIdx=%d buffer=%q, want 0/first", s.histIdx, string(s.editBuffer))
	}
	s.moveDown()
	if s.histIdx != 1 || string(s.editBuffer) != "second" {
		t.Fatalf("Down browsing history: histIdx=%d buffer=%q, want 1/second", s.histIdx, string(s.editBuffer))
	}
	s.moveDown()
	if s.histIdx != len(s.hist) || string(s.editBuffer) != wrapped {
		t.Fatalf("Down after history must restore draft: histIdx=%d buffer=%q", s.histIdx, string(s.editBuffer))
	}
}

// TestWrapEditorInputCursorPositions pins the cursor mapping used by both
// rendering and vertical movement: trailing newline keeps an empty visual row,
// and a cursor on a soft-wrap boundary belongs to the next visual row.
func TestWrapEditorInputCursorPositions(t *testing.T) {
	lines, row, col := wrapEditorInput([]rune("hello\n"), 6, 80)
	if len(lines) != 2 || lines[1] != "" || row != 1 || col != 0 {
		t.Fatalf("trailing newline wrap = %q row=%d col=%d", lines, row, col)
	}
	lines, row, col = wrapEditorInput([]rune("hello\nworld\n"), 12, 80)
	if len(lines) != 3 || lines[2] != "" || row != 2 || col != 0 {
		t.Fatalf("trailing newline after two lines wrap = %q row=%d col=%d", lines, row, col)
	}
	long := strings.Repeat("x", 100)
	lines, row, col = wrapEditorInput([]rune(long), 80, 80)
	if len(lines) != 2 || row != 1 || col != 0 {
		t.Fatalf("soft-wrap boundary cursor = %q row=%d col=%d", lines, row, col)
	}
	exact := strings.Repeat("x", 80)
	lines, row, col = wrapEditorInput([]rune(exact), 80, 80)
	if len(lines) != 1 || row != 0 || col != 80 {
		t.Fatalf("exact-width cursor = %q row=%d col=%d, want one row row=0 col=80", lines, row, col)
	}
}

// TestSoftWrapDownMovesToLineEnd checks Down from the first visual row of a
// wrapped line reaches the end of the logical line in two presses.
func TestSoftWrapDownMovesToLineEnd(t *testing.T) {
	s := editorTestSession()
	s.lastFrameCols = 80
	s.editBuffer = []rune(strings.Repeat("y", 100))
	s.cursor = 80

	s.moveDown()
	if s.cursor != len(s.editBuffer) {
		t.Fatalf("Down from wrapped first row: cursor = %d, want %d", s.cursor, len(s.editBuffer))
	}
}

// TestCtrlJInsertsVisibleNewlineRow covers BUG 0118: Ctrl+J adds a newline
// that renders as an extra visual row, with the cursor moved onto that row
// instead of jumping to the start of the previous line.
func TestCtrlJInsertsVisibleNewlineRow(t *testing.T) {
	s := editorTestSession()
	s.lastFrameCols = 80
	ctx := context.Background()
	s.insertText("hello")
	s.handleKeyName(ctx, "ctrl+j", 0, nil)
	if string(s.editBuffer) != "hello\n" || s.cursor != 6 {
		t.Fatalf("after Ctrl+J buffer=%q cursor=%d, want %q/6", string(s.editBuffer), s.cursor, "hello\n")
	}
	lines, row, col := wrapEditorInput(s.editBuffer, s.cursor, 80)
	if len(lines) != 2 || lines[0] != "hello" || lines[1] != "" || row != 1 || col != 0 {
		t.Fatalf("Ctrl+J render = %q row=%d col=%d, want [hello \"\"] row=1 col=0", lines, row, col)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if s.cursor != 0 {
		t.Fatalf("Up after Ctrl+J: cursor=%d, want 0 (first row)", s.cursor)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if s.cursor != 6 {
		t.Fatalf("Down after Ctrl+J: cursor=%d, want 6 (empty second row)", s.cursor)
	}
}

// EOF: "editor_visual_move_test.go"
