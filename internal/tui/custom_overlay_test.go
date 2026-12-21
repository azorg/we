// File: "custom_overlay_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestOverlayRegistryAnchorGeometryAndBlocking(t *testing.T) {
	reg := NewOverlayRegistry()
	reg.Set(OverlaySpec{ID: "a", Anchor: "top-left", Width: 10, Height: 4, Margin: 1, Visible: true, Content: []string{"hello"}})
	reg.Set(OverlaySpec{ID: "b", Anchor: "bottom-right", Width: 12, Height: 3, Visible: true, Blocked: true, Content: []string{"dialog"}})
	if !reg.Blocking() || len(reg.Active()) != 2 || len(reg.OverlayIDs()) != 2 {
		t.Fatalf("registry state = %+v active=%v ids=%v", reg.List(), reg.Active(), reg.OverlayIDs())
	}
	x, y, w, h := ComputeOverlayRect(reg.List()[0], 80, 24)
	if x != 2 || y != 2 || w != 10 || h != 4 {
		t.Errorf("top-left rect = %d,%d %dx%d", x, y, w, h)
	}
	x, y, w, h = ComputeOverlayRect(reg.List()[1], 80, 24)
	if x != 80-12+1 || y != 24-3+1 || w != 12 || h != 3 {
		t.Errorf("bottom-right rect = %d,%d %dx%d", x, y, w, h)
	}
	lines, _, _ := RenderOverlayBox(reg.List()[0], 80, 24, false, "")
	if len(lines) != 4 || !strings.Contains(lines[1], "hello") || !strings.HasPrefix(lines[0], "┌") {
		t.Errorf("overlay box = %q", lines)
	}
	// Center default and clamping on tiny terminals.
	_, _, w, h = ComputeOverlayRect(OverlaySpec{ID: "big", Width: 200, Height: 100, Visible: true}, 40, 10)
	if w != 40 || h != 10 {
		t.Errorf("clamped size = %dx%d", w, h)
	}
	reg.Set(OverlaySpec{ID: "a", Anchor: "center", Visible: false})
	if ids := reg.OverlayIDs(); len(ids) != 2 {
		t.Errorf("ids after replace = %v", ids)
	}
	reg.Remove("b")
	if reg.Blocking() {
		t.Errorf("blocking after remove")
	}
	reg.Clear()
	if len(reg.List()) != 0 {
		t.Errorf("clear failed")
	}
}

// EOF: "custom_overlay_test.go"
