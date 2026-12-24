// File: "inline_style_test.go"

package markdown

import (
	"strings"
	"testing"
)

func TestStyleBeforeLink(t *testing.T) {
	for _, colors := range []bool{true, false} {
		for _, links := range []bool{true, false} {
			style := DefaultStyle(colors)
			style.Hyperlinks = links
			const label = "[docs](https://example.org)"
			for _, prefix := range []string{"**bold**", "*italic*", "~~strike~~"} {
				input := prefix + " " + label
				want := inline(prefix, style) + " " + inline(label, style)
				if got := Render(input, style)[0]; got != want {
					t.Errorf("style before link: %q, want %q", got, want)
				}
				if got := Render("| a | b |\n| --- | --- |\n| "+input+" | x |", style); !strings.Contains(strings.Join(got, ""), want) {
					t.Errorf("table link: %q", got)
				}
			}
		}
	}
}

// EOF: "inline_style_test.go"
