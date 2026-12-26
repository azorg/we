// File: "mouse_drag_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestMouseDragSelectionWithoutShift(t *testing.T) {
	s, f := newFollowTestSession(t, 40)
	s.cfg.FullscreenCopyOnSelect = false
	s.handleMouse(64, 10, 5, true, f)
	rows := renderPlainFrame(t, s, f, 80, 24)
	if s.scroll == 0 || !s.followPaused {
		t.Fatalf("wheel did not scroll the transcript: scroll=%d paused=%v", s.scroll, s.followPaused)
	}
	// The second frame comes from the mouse-tracking (1002) path: motion
	// reports have bit 32 set and update the selection without Shift.
	s.handleMouse(0, 2, 1, true, f)
	s.handleMouse(32, 12, 3, true, f)
	if !s.selection.active || !s.selection.drag {
		t.Fatalf("left-button drag did not start a selection: %+v", s.selection)
	}
	if text := s.selectedText(); text == "" || strings.ContainsAny(text, "│┃") {
		t.Fatalf("selected text must exclude scrollbar glyphs: %q", text)
	}
	s.handleMouse(0, 12, 3, false, f)
	if s.selection.drag {
		t.Fatal("button release did not finish the selection")
	}
	if len(rows) == 0 {
		t.Fatal("initial frame is empty")
	}
}

func TestTranscriptScrollbarDragKeepsGesture(t *testing.T) {
	s, f := newFollowTestSession(t, 60)
	s.scrollbarMode = "always"
	s.renderRawAt(f, nil, 80, 24)
	s.handleMouse(0, 80, 1, true, f)
	if !s.scrollbarDragging || s.selection.active {
		t.Fatal("scrollbar press must start a scrollbar gesture, not a selection")
	}
	if s.scroll == 0 {
		t.Fatal("top scrollbar press did not scroll up")
	}
	// Motion after leaving the track still belongs to the scrollbar drag.
	s.handleMouse(32, 70, s.renderedVisible, true, f)
	if s.selection.active {
		t.Fatal("dragging from the scrollbar into text started a selection")
	}
	if s.scroll != 0 {
		t.Fatalf("dragging to the bottom track row did not scroll to the end: scroll=%d", s.scroll)
	}
	s.handleMouse(0, 70, s.renderedVisible, false, f)
	if s.scrollbarDragging {
		t.Fatal("button release did not finish the scrollbar drag")
	}
}

// EOF: "mouse_drag_test.go"
