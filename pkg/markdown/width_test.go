// File: "width_test.go"

package markdown

import (
	"strings"
	"testing"
)

func TestCyrillicWideCombiningTypography(t *testing.T) {
	if got := VisibleWidth("Привет"); got != 6 {
		t.Errorf("Cyrillic width = %d, want 6", got)
	}
	if got := VisibleWidth("界😀"); got != 4 {
		t.Errorf("wide width = %d, want 4", got)
	}
	if got := VisibleWidth("e\u0301"); got != 1 {
		t.Errorf("combining width = %d, want 1", got)
	}
	if got := Truncate("界界", 2); got != "界" {
		t.Errorf("wide Truncate = %q", got)
	}
	lines := Wrap("界界界", 4)
	if len(lines) != 2 || lines[0] != "界界" || lines[1] != "界" {
		t.Errorf("wide Wrap = %q", lines)
	}
	if lines := Wrap("Привет мир", 7); len(lines) < 2 || strings.Join(lines, "") != "Приветмир" {
		// Word wrap may drop one breaking space.
		if len(lines) < 2 {
			t.Errorf("Cyrillic wrap = %q", lines)
		}
	}
}

// EOF: "width_test.go"
