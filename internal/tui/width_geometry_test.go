// File: "width_geometry_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestTerminalGeometry(t *testing.T) {
	if got := markdownTruncatePlain("界界", 2); got != "…" {
		t.Errorf("menu overflow: %q", got)
	}
	if got := markdownTruncatePlain("é", 1); got != "é" {
		t.Errorf("unneeded ellipsis: %q", got)
	}
	if got := composeOverlayLine("界abc", "X", 1, 5); got != " Xabc" {
		t.Errorf("left edge: %q", got)
	}
	if got := composeOverlayLine("界abc", "X", 0, 5); got != "X abc" {
		t.Errorf("right edge: %q", got)
	}
	const url = "https://example.org"
	osc := string(rune(27)) + "]8;;"
	link := "✅" + osc + url + string(rune(7)) + "X" + osc + string(rune(7))
	if linkAt(link, 2) != "" || linkAt(link, 3) != url {
		t.Error("OSC 8 hit area offset")
	}
	for _, glyph := range []string{"✅", "👍🏽", "👩‍💻", "🇯🇵"} {
		if editorRuneIndexAtVisualCol([]rune(glyph+"x"), 1) != 0 || editorRuneIndexAtVisualCol([]rune(glyph+"x"), 2) != len([]rune(glyph)) {
			t.Errorf("cursor split %q", glyph)
		}
		s := session{renderedAll: []string{glyph + "x"}, selection: textSelection{active: true, acol: 1, hcol: 1}}
		if got := s.selectedText(); got != glyph {
			t.Errorf("copied %q instead of %q", got, glyph)
		}
		if !strings.Contains(s.highlightSelectionLine(glyph+"x", 0), "[7m"+glyph) {
			t.Errorf("partial highlight %q", glyph)
		}
	}
}

// EOF: "width_geometry_test.go"
