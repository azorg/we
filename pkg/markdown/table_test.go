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

// Pipes escaped as `\|` inside a GFM table cell (for example in a code span)
// must stay part of the cell and render as a literal pipe (BUG-0181).
func TestTableEscapedPipeInCodeSpan(t *testing.T) {
	const src = "| Setting | Values |\n| --- | --- |\n| `say_language` | `auto\\|ru\\|en\\|mixed` |"
	lines := Render(src, DefaultStyle(false))
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "auto|ru|en|mixed") {
		t.Fatalf("escaped pipes were not unescaped in the cell: %q", joined)
	}
	if strings.ContainsRune(joined, '\\') {
		t.Fatalf("backslash leaked into rendered table: %q", joined)
	}
	if strings.Count(lines[3], "│") != 3 {
		t.Fatalf("row was split into extra columns: %q", lines[3])
	}
}

// EOF: "table_test.go"
