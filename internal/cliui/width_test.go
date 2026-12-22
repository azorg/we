// File: "width_test.go"

package cliui

import "testing"

func TestEditorCellWidth(t *testing.T) {
	e := lineEditor{prompt: "界", buf: []rune("é✅"), cursor: 2}
	if e.cursorCells() != 3 || e.totalCells() != 5 || e.cellWidth("é") != 1 {
		t.Fatalf("cursor=%d total=%d", e.cursorCells(), e.totalCells())
	}
}

func TestMoveAndDeleteCluster(t *testing.T) {
	e := lineEditor{}
	e.setLine("🇯🇵👍🏽")
	if _, _, err := e.handleKey("left"); err != nil || e.cursor != 2 {
		t.Fatalf("left: %d/%v", e.cursor, err)
	}
	e.backspace()
	if string(e.buf) != "👍🏽" || e.cursor != 0 {
		t.Fatalf("backspace: %q", string(e.buf))
	}
	e.deleteForward()
	if len(e.buf) != 0 {
		t.Errorf("partial cluster: %q", string(e.buf))
	}
}

// EOF: "width_test.go"
