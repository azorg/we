// File: "scrollbar_jump_test.go"

package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/markdown"
)

// renderPlainFrame renders a full (non-differential) frame and returns its rows.
func renderPlainFrame(t *testing.T, s *session, f *os.File, cols, rows int) []string {
	t.Helper()
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.lastFrame = nil
	s.renderRawAt(f, nil, cols, rows)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if i := strings.Index(out, "\x1b[2J\x1b[H"); i >= 0 {
		out = out[i+len("\x1b[2J\x1b[H"):]
	}
	out = strings.TrimSuffix(out, "\x1b[?2026l")
	return strings.Split(out, "\r\n")
}

// stripRowEscapes drops CSI/OSC sequences so cell checks work on plain text.
func stripRowEscapes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j
			continue
		}
		if i+1 < len(s) && s[i+1] == ']' {
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 {
					j++
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// scrollbarColumn reports the scrollbar cell of each transcript row and the
// number of thumb (┃) rows.
func scrollbarColumn(t *testing.T, rows []string, visible, cols int) (string, int) {
	t.Helper()
	var cells strings.Builder
	thumb := 0
	for i := 0; i < visible; i++ {
		if got := markdown.VisibleWidth(rows[i]); got != cols {
			t.Errorf("row %d width=%d want %d: %q", i, got, cols, stripRowEscapes(rows[i]))
		}
		plain := strings.TrimRight(stripRowEscapes(rows[i]), " ")
		switch {
		case strings.HasSuffix(plain, "┃"):
			cells.WriteString("B")
			thumb++
		case strings.HasSuffix(plain, "│"):
			cells.WriteString("-")
		default:
			cells.WriteString("?")
		}
	}
	return cells.String(), thumb
}

// TestScrollbarKeepsJumpIndicatorRow pins REQ-TUI-007/014 with pi parity: the
// scrollbar track spans the whole transcript viewport, so the jump-to-latest
// row keeps its track/thumb cell and the thumb geometry does not change when
// the indicator appears or hides while scrolling.
func TestScrollbarKeepsJumpIndicatorRow(t *testing.T) {
	s, f := newFollowTestSession(t, 60)
	s.scrollbarMode = "always"
	s.colors = true
	s.bindings = LoadKeybindings("")
	rows := renderPlainFrame(t, s, f, 80, 24)
	visible := s.renderedVisible
	atBottom, thumbBottom := scrollbarColumn(t, rows, visible, 80)
	if strings.Contains(atBottom, "?") {
		t.Fatalf("bottom: scrollbar cell missing on transcript rows: %s", atBottom)
	}
	if thumbBottom == 0 || !strings.HasSuffix(atBottom, "B") {
		t.Fatalf("bottom: thumb must sit at the viewport bottom: %s", atBottom)
	}

	s.handleMouse(64, 10, 5, true, nil)
	rows = renderPlainFrame(t, s, f, 80, 24)
	scrolled, thumbScrolled := scrollbarColumn(t, rows, visible, 80)
	if !s.followPaused || s.scroll == 0 {
		t.Fatalf("wheel up did not pause follow: scroll=%d paused=%v", s.scroll, s.followPaused)
	}
	if !strings.Contains(stripRowEscapes(rows[visible-1]), "↓ Jump to latest message") {
		t.Fatalf("jump-to-latest indicator missing on the last transcript row: %q", stripRowEscapes(rows[visible-1]))
	}
	if strings.Contains(scrolled, "?") {
		t.Fatalf("scrolled: scrollbar cell missing on transcript rows (incl. jump row): %s", scrolled)
	}
	if thumbScrolled != thumbBottom {
		t.Fatalf("thumb height changed with the jump indicator: %d -> %d (%s -> %s)",
			thumbBottom, thumbScrolled, atBottom, scrolled)
	}
	if thumbScrolled >= len(scrolled) || strings.Contains(scrolled, "B") == false {
		t.Fatalf("scrolled: thumb missing from the track: %s", scrolled)
	}
}

// TestScrollbarJumpIndicatorNarrowColumn keeps the indicator inside the cells
// left of the scrollbar column on a narrow terminal.
func TestScrollbarJumpIndicatorNarrowColumn(t *testing.T) {
	s, f := newFollowTestSession(t, 60)
	s.bindings = LoadKeybindings("")
	renderPlainFrame(t, s, f, 40, 24)
	visible := s.renderedVisible
	s.handleMouse(64, 10, 5, true, nil)
	rows := renderPlainFrame(t, s, f, 40, 24)
	cells, _ := scrollbarColumn(t, rows, visible, 40)
	if strings.Contains(cells, "?") {
		t.Fatalf("narrow column: scrollbar cell missing: %s", cells)
	}
	if !strings.Contains(stripRowEscapes(rows[visible-1]), "Jump to latest") {
		t.Fatalf("narrow column: jump indicator lost: %q", stripRowEscapes(rows[visible-1]))
	}
}

// EOF: "scrollbar_jump_test.go"
