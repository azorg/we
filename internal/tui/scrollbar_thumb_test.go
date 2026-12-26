// File: "scrollbar_thumb_test.go"

package tui

import (
	"strings"
	"testing"
)

// thumbRows returns the thumb (┃) row indices for a track of view rows.
func thumbRows(view, total, start int) []int {
	s := &session{}
	var rows []int
	for i := 0; i < view; i++ {
		if s.scrollbarGlyph(i, view, total, start) == "┃" {
			rows = append(rows, i)
		}
	}
	return rows
}

// TestScrollbarThumbGeometryPiParity pins REQ-TUI-041: the thumb size is
// round(view*view/total) with a minimum of min(2, view) rows and the offset is
// round(start*(view-thumb)/(total-view)), matching the pi geometry.
func TestScrollbarThumbGeometryPiParity(t *testing.T) {
	cases := []struct {
		name      string
		view      int
		total     int
		start     int
		wantThumb int
		wantTop   int
	}{
		{"fits-exactly", 19, 19, 0, 0, 0},
		{"small-overflow", 19, 20, 0, 18, 0},
		{"pi-round-half-up", 19, 30, 0, 12, 0},
		{"pi-round-down", 19, 100, 0, 4, 0},
		{"pi-offset-round-up", 19, 100, 30, 4, 6},
		{"pi-min-two-rows", 19, 200, 30, 2, 3},
		{"pi-min-two-long-log", 19, 1000, 0, 2, 0},
		{"pi-min-two-huge-log", 19, 5000, 2490, 2, 8},
		{"bottom-anchors-thumb", 19, 100, 81, 4, 15},
		{"single-row-track", 1, 50, 0, 1, 0},
		{"two-row-track-full-thumb", 2, 50, 0, 2, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := thumbRows(tc.view, tc.total, tc.start)
			if len(rows) != tc.wantThumb {
				t.Fatalf("thumb rows = %v, want %d rows", rows, tc.wantThumb)
			}
			if tc.wantThumb == 0 {
				return
			}
			if rows[0] != tc.wantTop {
				t.Fatalf("thumb top = %d, want %d (rows %v)", rows[0], tc.wantTop, rows)
			}
			if rows[len(rows)-1] != tc.wantTop+tc.wantThumb-1 {
				t.Fatalf("thumb rows are not contiguous from %d: %v", tc.wantTop, rows)
			}
			if rows[len(rows)-1] > tc.view-1 {
				t.Fatalf("thumb leaves the track: rows %v, view %d", rows, tc.view)
			}
		})
	}
}

// TestScrollbarThumbContiguous sweeps totals and offsets: the thumb stays one
// contiguous run inside the track, anchored to the top at start 0 and to the
// bottom at the last start.
func TestScrollbarThumbContiguous(t *testing.T) {
	view := 19
	for total := view + 1; total <= 400; total += 7 {
		for _, start := range []int{0, 1, 5, (total - view) / 2, total - view - 1, total - view} {
			rows := thumbRows(view, total, start)
			if len(rows) < 2 && view >= 2 {
				t.Fatalf("total=%d start=%d: thumb has %d rows, want >= 2", total, start, len(rows))
			}
			for i := 1; i < len(rows); i++ {
				if rows[i] != rows[i-1]+1 {
					t.Fatalf("total=%d start=%d: thumb not contiguous: %v", total, start, rows)
				}
			}
			if rows[0] < 0 || rows[len(rows)-1] > view-1 {
				t.Fatalf("total=%d start=%d: thumb outside track: %v", total, start, rows)
			}
			if start == 0 && rows[0] != 0 {
				t.Fatalf("total=%d: thumb not anchored to the top: %v", total, rows)
			}
			if start == total-view && rows[len(rows)-1] != view-1 {
				t.Fatalf("total=%d: thumb not anchored to the bottom: %v", total, rows)
			}
		}
	}
}

// TestScrollbarThumbGlyphWidth guards that the track keeps rendering only the
// two scrollbar glyphs on every row.
func TestScrollbarThumbGlyphWidth(t *testing.T) {
	s := &session{}
	for i := 0; i < 19; i++ {
		g := s.scrollbarGlyph(i, 19, 100, 10)
		if g != "│" && g != "┃" {
			t.Fatalf("row %d glyph = %q, want track or thumb", i, g)
		}
	}
	if got := s.scrollbarGlyph(0, 19, 19, 0); got != "" {
		t.Fatalf("no overflow: glyph = %q, want empty", got)
	}
	if got := strings.TrimSpace(s.scrollbarGlyph(0, 0, 100, 0)); got != "" {
		t.Fatalf("empty viewport: glyph = %q, want empty", got)
	}
}

// EOF: "scrollbar_thumb_test.go"
