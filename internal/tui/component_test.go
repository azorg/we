// File: "component_test.go"

package tui

import (
	"testing"
)

func TestCachedComponentRenderInvalidateAndFit(t *testing.T) {
	calls := 0
	c := NewCachedComponent(func(width int) []string {
		calls++
		return []string{"abcdefghij", "short"}
	})
	lines := c.Render(4)
	if calls != 1 || len(lines) != 2 || lines[0] != "abcd" || lines[1] != "shor" {
		t.Fatalf("render = %v calls=%d", lines, calls)
	}
	lines[0] = "mutated"
	again := c.Render(4)
	if calls != 1 || again[0] != "abcd" {
		t.Fatalf("cache immutable failed: calls=%d lines=%v", calls, again)
	}
	_ = c.Render(6)
	if calls != 2 {
		t.Fatalf("width change did not rerender: calls=%d", calls)
	}
	c.Invalidate()
	_ = c.Render(6)
	if calls != 3 {
		t.Fatalf("invalidate did not rerender: calls=%d", calls)
	}
}

// EOF: "component_test.go"
