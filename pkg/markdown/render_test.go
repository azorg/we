// File: "render_test.go"

package markdown

import (
	"strings"
	"testing"
)

func TestRenderMarkdownStructures(t *testing.T) {
	src := "# Title\n\nHello **bold** and `code` and [link](https://example.com).\n\n- one\n- two\n\n> quote\n\n```go\nfmt.Println()\n```\n\n```diff\n@@ -1 +1 @@\n-old\n+new\n```\n"
	plain := Render(src, DefaultStyle(false))
	joined := strings.Join(plain, "\n")
	for _, want := range []string{"Title", "Hello bold and code and link (https://example.com).", "• one", "│ quote", "fmt.Println()", "-old", "+new"} {
		if !strings.Contains(joined, want) {
			t.Errorf("plain render missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "\x1b[") {
		t.Errorf("plain render emitted ANSI escapes")
	}
	colored := Render(src, DefaultStyle(true))
	if !strings.Contains(strings.Join(colored, "\n"), "\x1b[") {
		t.Errorf("colored render emitted no ANSI escapes")
	}
	// Control/escape injection is sanitized (input ESC never passed through).
	evil := Render("hello \x1b[31mred\x07", DefaultStyle(false))
	if strings.Contains(strings.Join(evil, ""), "\x1b") || strings.Contains(strings.Join(evil, ""), "\x07") {
		t.Errorf("sanitization failed: %q", evil)
	}
}

func TestVisibleWidthAndTruncate(t *testing.T) {
	styled := "\x1b[38;5;39;1mhead\x1b[0m"
	if got := VisibleWidth(styled); got != 4 {
		t.Errorf("VisibleWidth = %d, want 4", got)
	}
	tr := Truncate(styled, 2)
	if VisibleWidth(tr) != 2 || !strings.Contains(tr, "\x1b[") {
		t.Errorf("Truncate = %q width=%d", tr, VisibleWidth(tr))
	}
}

// EOF: "render_test.go"
