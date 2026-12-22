// File: "markdown_wrap_test.go"

package tui

import "testing"

func TestEditorUnicodeWrap(t *testing.T) {
	input := []rune("👩‍💻a")
	rows := editorVisualRows(input, 2)
	if len(rows) != 2 || rows[0].end != 3 || rows[1].start != 3 {
		t.Errorf("split emoji: %+v", rows)
	}
}

// EOF: "markdown_wrap_test.go"
