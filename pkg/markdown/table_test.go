// File: "table_test.go"

package markdown

import (
	"strings"
	"testing"
)

func TestTableFitsWidth(t *testing.T) {
	const src = "| ID | Long name |\n| --- | --- |\n| 1 | **alpha beta gamma** |\n| 2 | Привет мир |"
	for _, colors := range []bool{false, true} {
		style := DefaultStyle(colors)
		natural := Render(src, style)
		for _, w := range []int{18, 80, 18, 12, 8, 4, 1} {
			style.Width = w
			lines := Render(src, style)
			if w == 80 && strings.Join(lines, "\n") != strings.Join(natural, "\n") {
				t.Error("wide layout changed")
			}
			for _, line := range lines {
				if n := VisibleWidth(line); n > w || w >= 12 && n != VisibleWidth(lines[0]) {
					t.Errorf("width %d: %d cells: %q", w, n, line)
				}
			}
			if w == 18 {
				for _, word := range []string{"Long", "name", "alpha", "beta", "gamma", "Привет", "мир"} {
					if !strings.Contains(strings.Join(lines, "\n"), word) {
						t.Errorf("lost word %q: %q", word, lines)
					}
				}
			}
		}
	}
}

// EOF: "table_test.go"
