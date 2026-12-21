// File: "follow_end_test.go"

package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
)

func newFollowTestSession(t *testing.T, n int) (*session, *os.File) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	ts := make([]string, 0, n)
	for i := 0; i < n; i++ {
		ts = append(ts, fmt.Sprintf("line-%03d", i))
	}
	s := &session{
		out: f, cfg: cfg, mode: core.PermissionChat, modelRef: "m",
		themeName: "dark", theme: th, redaction: redact.NewDefault(),
		opts: Options{WorkDir: t.TempDir()}, transcript: ts,
	}
	return s, f
}

func renderFollow(s *session, f *os.File) string {
	s.renderRawAt(f, nil, 80, 24)
	data, _ := os.ReadFile(f.Name())
	return string(data)
}

func TestFollowEndPausesOnScrollAndAnchorsNewContent(t *testing.T) {
	s, f := newFollowTestSession(t, 120)
	renderFollow(s, f)
	if s.scroll != 0 || s.followPaused {
		t.Fatalf("initial follow state scroll=%d paused=%v, want 0/false", s.scroll, s.followPaused)
	}
	initialStart := s.renderedStart
	if initialStart <= 0 {
		t.Fatalf("test session must overflow: renderedStart=%d", initialStart)
	}

	s.scrollUp()
	if s.scroll == 0 || !s.followPaused {
		t.Fatalf("manual scroll up: scroll=%d paused=%v, want >0/true", s.scroll, s.followPaused)
	}
	renderFollow(s, f)
	pinnedStart := s.renderedStart
	if pinnedStart >= initialStart {
		t.Fatalf("manual scroll did not move viewport up: start %d -> %d", initialStart, pinnedStart)
	}
	pinnedTop := s.renderedAll[pinnedStart]

	for i := 0; i < 40; i++ {
		s.transcript = append(s.transcript, fmt.Sprintf("new-%03d", i))
	}
	out := renderFollow(s, f)
	if !s.followPaused {
		t.Fatalf("new content resumed follow while scrolled away")
	}
	if s.renderedStart != pinnedStart || s.renderedAll[s.renderedStart] != pinnedTop {
		t.Fatalf("new content moved pinned viewport: start %d -> %d, top %q -> %q",
			pinnedStart, s.renderedStart, pinnedTop, s.renderedAll[s.renderedStart])
	}
	if !strings.Contains(out, "↓ Jump to latest message") {
		t.Fatalf("jump-to-latest indicator missing while paused")
	}

	s.busy = true
	s.finishExec(context.Background(), execOutcome{res: core.Result{Text: "finished-turn", Messages: s.history}})
	if !s.followPaused || s.scroll == 0 {
		t.Fatalf("turn completion resumed follow: scroll=%d paused=%v", s.scroll, s.followPaused)
	}
	out = renderFollow(s, f)
	if s.renderedStart != pinnedStart || s.renderedAll[s.renderedStart] != pinnedTop {
		t.Fatalf("turn completion moved pinned viewport: start %d -> %d, top %q -> %q",
			pinnedStart, s.renderedStart, pinnedTop, s.renderedAll[s.renderedStart])
	}
	if !strings.Contains(out, "↓ Jump to latest message") {
		t.Fatalf("jump-to-latest indicator disappeared after turn completion")
	}

	s.scrollBottom()
	if s.scroll != 0 || s.followPaused {
		t.Fatalf("scroll to end: scroll=%d paused=%v, want 0/false", s.scroll, s.followPaused)
	}
	renderFollow(s, f)
	s.transcript = append(s.transcript, "tail-after-resume")
	out = renderFollow(s, f)
	if s.followPaused || s.scroll != 0 {
		t.Fatalf("resumed follow did not stay at tail: scroll=%d paused=%v", s.scroll, s.followPaused)
	}
	if !strings.Contains(out, "tail-after-resume") {
		t.Fatalf("resumed follow hid new tail output")
	}
}

func TestFollowEndResumesOnlyAtEndForAllScrollInputs(t *testing.T) {
	s, f := newFollowTestSession(t, 120)
	renderFollow(s, f)

	s.bindings = LoadKeybindings("")
	s.handleMouse(64, 10, 5, true, nil)
	if !s.followPaused {
		t.Fatalf("wheel up did not pause follow")
	}
	renderFollow(s, f)
	s.handleMouse(65, 10, 5, true, nil)
	if s.scroll != 0 || s.followPaused {
		t.Fatalf("wheel back to end: scroll=%d paused=%v, want 0/false", s.scroll, s.followPaused)
	}

	s.dispatchEscape(context.Background(), "5~", 0, nil)
	if !s.followPaused {
		t.Fatalf("PageUp did not pause follow")
	}
	renderFollow(s, f)
	s.scrollBottom()
	if s.followPaused {
		t.Fatalf("jump to end did not resume follow")
	}

	s.scrollTop()
	if !s.followPaused {
		t.Fatalf("Ctrl+Home did not pause follow")
	}
	renderFollow(s, f)
	if s.scroll == 0 {
		t.Fatalf("Ctrl+Home did not scroll away from end")
	}
	s.scrollBottom()
	if s.followPaused {
		t.Fatalf("Ctrl+End did not resume follow")
	}

	renderFollow(s, f)
	s.jumpScrollbar(1)
	if !s.followPaused {
		t.Fatalf("scrollbar drag to top did not pause follow")
	}
	s.jumpScrollbar(s.renderedVisible)
	if s.followPaused {
		t.Fatalf("scrollbar drag to bottom did not resume follow")
	}

	s.scrollToTranscriptLine(0)
	if !s.followPaused {
		t.Fatalf("search jump to top did not pause follow")
	}
	s.scrollToTranscriptLine(len(s.searchSourceLines()) - 1)
	if s.followPaused {
		t.Fatalf("search jump to end did not resume follow")
	}
}

// EOF: "follow_end_test.go"
