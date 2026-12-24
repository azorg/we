// File: "geometry_test.go"

package markdown

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/textwidth"
)

func TestCellGeometry(t *testing.T) {
	for _, tc := range []struct {
		s string
		w int
	}{{"✅", 2}, {"❌", 2}, {"🖥", 1}, {"🖥️", 2}, {"⚠️", 2}, {"👩‍💻", 2}, {"🇯🇵", 2}, {"👍🏽", 2}, {"가", 2}, {"é", 1}} {
		if got := VisibleWidth(tc.s); got != tc.w {
			t.Errorf("width of %q = %d, want %d", tc.s, got, tc.w)
		}
		if got := Truncate("a"+tc.s+"b", tc.w); got != "a" {
			t.Errorf("partial cluster: %q", got)
		}
		if got := Truncate(tc.s+"abc", tc.w); got != tc.s {
			t.Errorf("missing cluster: %q", got)
		}
	}
	if got := strings.Join(Wrap("A✅B", 3), "|"); got != "A✅|B" {
		t.Errorf("overflow: %q", got)
	}
	src := "| ID | Push |\n| --- | --- |\n| 1 | ✅ |\n| 2 | 🖥 |\n| 3 | OK |"
	got := Render(src, DefaultStyle(false))
	if got[3] != "│ 1  │ ✅   │" || got[4] != "│ 2  │ 🖥    │" {
		t.Fatalf("cell padding: %q", got)
	}
}

func TestCellGeometryCalibratedProfile(t *testing.T) {
	t.Cleanup(func() { textwidth.SetTerminalProfile(textwidth.TerminalProfile{}) })
	textwidth.SetTerminalProfile(textwidth.TerminalProfile{AdditiveZWJ: true})
	src := "| Test | B |\n|---|---|\n| ⚠️ | B |\n| 🖥️ | B |\n| 👩‍💻 | B |"
	got := Render(src, DefaultStyle(false))
	if len(got) < 6 {
		t.Fatalf("rendered table too short: %q", got)
	}
	for i, line := range got {
		if w := VisibleWidth(line); w != 12 {
			t.Errorf("row %d width = %d, want 12: %q", i, w, line)
		}
	}
}

// EOF: "geometry_test.go"
