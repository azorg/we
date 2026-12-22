// File: "editor_word_wrap_test.go"

package tui

import (
	"strings"
	"testing"
)

// TestEditorVisualRowsWordWrap pins the pi word-aware wrapping rules: break
// after the last whitespace run before a word, break between CJK runes, and
// hard-break words wider than the available width.
func TestEditorVisualRowsWordWrap(t *testing.T) {
	cases := []struct {
		text  string
		width int
		want  []string
	}{
		{"hello world foo bar", 11, []string{"hello ", "world foo ", "bar"}},
		{"hello world foo bar", 7, []string{"hello ", "world ", "foo bar"}},
		{"aaaa bbbb cccc", 9, []string{"aaaa ", "bbbb cccc"}},
		{strings.Repeat("x", 100), 79, []string{strings.Repeat("x", 79), strings.Repeat("x", 21)}},
		{"short", 79, []string{"short"}},
		{"supercalifragilistic word", 10, []string{"supercalif", "ragilistic", " word"}},
		{"日本語テスト hello", 7, []string{"日本語", "テスト ", "hello"}},
	}
	for _, tc := range cases {
		input := []rune(tc.text)
		rows := editorVisualRows(input, tc.width)
		got := make([]string, 0, len(rows))
		for _, row := range rows {
			got = append(got, string(input[row.start:row.end]))
		}
		if len(got) != len(tc.want) {
			t.Fatalf("width=%d text=%q rows=%q, want %q", tc.width, tc.text, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("width=%d text=%q row[%d]=%q, want %q (all=%q)", tc.width, tc.text, i, got[i], tc.want[i], got)
			}
		}
	}
}

// TestEditorWrapWidthReservesCursorColumn checks that the editor wraps at
// cols-1 like pi (one column reserved for the end-of-line cursor) and that a
// line of exactly the layout width stays on one visual row.
func TestEditorWrapWidthReservesCursorColumn(t *testing.T) {
	if got := editorWrapWidthFor(80); got != 79 {
		t.Fatalf("editorWrapWidthFor(80) = %d, want 79", got)
	}
	if got := editorWrapWidthFor(1); got != 1 {
		t.Fatalf("editorWrapWidthFor(1) = %d, want 1", got)
	}
	s := editorTestSession()
	s.lastFrameCols = 80
	exact := strings.Repeat("y", 79)
	s.editBuffer = []rune(exact)
	s.cursor = len(s.editBuffer)
	lines, row, col := wrapEditorInput(s.editBuffer, s.cursor, s.editorWrapWidth())
	if len(lines) != 1 || row != 0 || col != 79 {
		t.Fatalf("79 runes at 80 cols = %q row=%d col=%d, want one row row=0 col=79", lines, row, col)
	}
	over := strings.Repeat("y", 80)
	s.editBuffer = []rune(over)
	s.cursor = len(s.editBuffer)
	lines, row, col = wrapEditorInput(s.editBuffer, s.cursor, s.editorWrapWidth())
	if len(lines) != 2 || len([]rune(lines[0])) != 79 || lines[1] != "y" || row != 1 || col != 1 {
		t.Fatalf("80 runes at 80 cols = %q row=%d col=%d, want [79,1] row=1 col=1", lines, row, col)
	}
}

// TestSoftWrapWordAwareUpDown checks vertical movement and the cursor mapping
// across word-wrapped rows.
func TestSoftWrapWordAwareUpDown(t *testing.T) {
	s := editorTestSession()
	s.lastFrameCols = 80
	text := strings.Repeat("word ", 16) // 80 runes, wrap width 79: [0,75) and [75,80)
	s.editBuffer = []rune(text)
	s.cursor = len(s.editBuffer)
	lines, row, col := wrapEditorInput(s.editBuffer, s.cursor, s.editorWrapWidth())
	if len(lines) != 2 || lines[0] != strings.Repeat("word ", 15) || lines[1] != "word " || row != 1 || col != 5 {
		t.Fatalf("word wrap = %q row=%d col=%d", lines, row, col)
	}
	s.moveUp()
	if s.cursor != 5 {
		t.Fatalf("Up from word-wrapped tail: cursor=%d, want 5", s.cursor)
	}
	s.moveUp()
	if s.cursor != 0 {
		t.Fatalf("Up at first visual row: cursor=%d, want 0 (line start)", s.cursor)
	}
	s.moveDown()
	if s.cursor != 75 {
		t.Fatalf("Down to second visual row: cursor=%d, want 75", s.cursor)
	}
	s.moveDown()
	if s.cursor != len(s.editBuffer) {
		t.Fatalf("Down to line end: cursor=%d, want %d", s.cursor, len(s.editBuffer))
	}
}

// EOF: "editor_word_wrap_test.go"
