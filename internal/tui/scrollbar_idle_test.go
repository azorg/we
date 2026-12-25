// File: "scrollbar_idle_test.go"

package tui

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
)

func TestTranscriptScrollbarIdlePreservesLayout(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "screen")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{out: f, cfg: config.Default(), scrollbarMode: "auto"}
	s.cfg.FullscreenCopyOnSelect = false
	for range 40 {
		s.say(strings.Repeat("word ", 15) + "marker")
	}
	render := func() { s.renderRawAt(f, nil, 40, 24) }
	render()
	if s.scrollbarShown {
		t.Fatal("scrollbar shown before navigation")
	}
	s.scrollUp()
	render()
	if !s.scrollbarShown || !s.followPaused {
		t.Fatal("navigation did not show the scrollbar and pause follow-end")
	}
	start, rows := s.renderedStart, slices.Clone(s.renderedAll)
	s.handleMouse(0, 3, 1, true, f)
	render()
	if s.scrollbarShown || !s.selection.drag || !slices.Equal(rows, s.renderedAll) {
		t.Fatal("starting a selection must hide the scrollbar without rewrapping")
	}
	s.handleMouse(32, 40, 2, true, f)
	s.handleMouse(0, 40, 2, false, f)
	if text := s.selectedText(); text == "" || strings.ContainsAny(text, "│┃") {
		t.Fatalf("unexpected selection: %q", text)
	}
	// Simulate expiry on the next frame, without a wall-clock sleep.
	s.scrollbarVisibleUntil = time.Now().Add(-time.Second)
	render()
	if s.scrollbarShown || s.renderedStart != start || !slices.Equal(rows, s.renderedAll) {
		t.Fatal("expiry must remove only the scrollbar, not rewrap or move the viewport")
	}
	s.scrollDown()
	render()
	if !s.scrollbarShown {
		t.Fatal("scrolling again did not restore the scrollbar")
	}
}

func TestTranscriptScrollbarDragKeepsItVisible(t *testing.T) {
	s, f := newFollowTestSession(t, 60)
	s.scrollbarMode = "auto"
	s.cfg.FullscreenScrollbarIdleSeconds = 9
	before := time.Now()
	s.scrollUp()
	if delay := s.scrollbarVisibleUntil.Sub(before); delay < 9*time.Second || delay >= 10*time.Second {
		t.Fatalf("configured delay not applied: %s", delay)
	}
	s.renderRawAt(f, nil, 80, 24)
	s.handleMouse(0, 80, 1, true, f)
	s.scrollbarVisibleUntil = time.Now().Add(-time.Second)
	s.renderRawAt(f, nil, 80, 24)
	if !s.scrollbarShown || !s.scrollbarDragging {
		t.Fatal("scrollbar vanished during drag")
	}
	// A drag stays on the scrollbar even when the mouse leaves the column.
	s.handleMouse(32, 70, s.renderedVisible, true, f)
	if s.scroll != 0 || s.selection.active {
		t.Fatal("moving off the track should still scroll, not select text")
	}
	s.handleMouse(0, 70, s.renderedVisible, false, f)
	if s.scrollbarDragging || time.Until(s.scrollbarVisibleUntil) < 8*time.Second {
		t.Fatal("releasing the scrollbar did not restart the configured delay")
	}
}

// EOF: "scrollbar_idle_test.go"
