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

func TestWrapLongLines(t *testing.T) {
	lines := Wrap("abcdefghij", 4)
	if len(lines) != 3 || strings.Join(lines, "") != "abcdefghij" {
		t.Errorf("plain wrap = %q", lines)
	}
	styled := "\x1b[38;5;39;1mabcdef\x1b[0m"
	wrapped := Wrap(styled, 3)
	if len(wrapped) != 2 || VisibleWidth(wrapped[0]) != 3 || VisibleWidth(wrapped[1]) != 3 {
		t.Errorf("styled wrap = %q widths=%d/%d", wrapped, VisibleWidth(wrapped[0]), VisibleWidth(wrapped[1]))
	}
	if got := strings.Join(Wrap("short", 10), ""); got != "short" {
		t.Errorf("short wrap = %q", got)
	}
	// Word-aware wrap: break at spaces before splitting words.
	got := Wrap("Press Ctrl+J to insert a new line.", 16)
	for _, l := range got {
		if VisibleWidth(l) > 16 {
			t.Errorf("word wrap line too wide: %q", l)
		}
	}
	if strings.Join(got, " ") != "Press Ctrl+J to insert a new line." {
		t.Errorf("word wrap lost text: %q", got)
	}
	if len(got) < 2 || strings.Contains(got[0], "ne") && strings.HasSuffix(got[0], "li") {
		t.Errorf("word wrap split word unexpectedly: %q", got)
	}
	// Footer fields should not split key:value mid-token when a boundary exists.
	footer := Wrap("dir:/home/user/work/we  git:develop  model:provider/model  mode:chat  think:off", 80)
	for _, l := range footer {
		if strings.HasSuffix(l, "mod") || strings.HasSuffix(l, "thi") {
			t.Errorf("field split mid-token: %q", footer)
		}
	}
	// Very long word still hard-breaks within width.
	long := Wrap(strings.Repeat("x", 20), 6)
	if len(long) != 4 || long[0] != "xxxxxx" || long[3] != "xx" {
		t.Errorf("long word wrap = %q", long)
	}
}

func TestRenderTablesItalicStrikeAndCodeHighlight(t *testing.T) {
	src := "| Name | Value |\n| --- | ---: |\n| **a** | `b` |\n| c | d |\n\n*italic* _under_ ~~gone~~\n\n```go\n// note\nfunc main() { x := 42; println(\"hi\") }\n```\n\n```latex\nx^2\n```\n"
	plain := Render(src, DefaultStyle(false))
	joined := strings.Join(plain, "\n")
	for _, want := range []string{"┌", "│ Name", "│ a", "italic under gone", "func main() { x := 42; println(\"hi\") }", "[latex text fallback]", "x^2"} {
		if !strings.Contains(joined, want) {
			t.Errorf("plain render missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "\x1b[") {
		t.Errorf("plain render emitted ANSI escapes")
	}
	colored := strings.Join(Render(src, DefaultStyle(true)), "\n")
	if !strings.Contains(colored, "\x1b[") {
		t.Errorf("colored render lacks ANSI: %q", colored)
	}
	// OSC 8 hyperlinks are zero-width for wrapping/truncation.
	st := DefaultStyle(true)
	st.Hyperlinks = true
	out := Render("[docs](https://example.com/a)", st)
	if !strings.Contains(strings.Join(out, ""), "\x1b]8;;https://example.com/a\x1b\\") {
		t.Errorf("OSC 8 link missing: %q", out)
	}
	if got := VisibleWidth(strings.Join(out, "")); got != len("docs") {
		t.Errorf("OSC 8 width = %d, want 4", got)
	}
	if got := Truncate(strings.Join(out, ""), 2); VisibleWidth(got) != 2 {
		t.Errorf("OSC 8 truncate width = %d: %q", VisibleWidth(got), got)
	}
	wrapped := Wrap(strings.Join(out, ""), 2)
	if len(wrapped) < 2 || VisibleWidth(wrapped[0]) > 2 {
		t.Errorf("OSC 8 wrap = %q", wrapped)
	}
}

// EOF: "render_test.go"

func TestRenderStripsHiddenUnicode(t *testing.T) {
	out := Render("safe\u202etxt\u2066x\u200bend", DefaultStyle(false))
	joined := strings.Join(out, "\n")
	for _, bad := range []string{"\u202e", "\u2066", "\u200b"} {
		if strings.Contains(joined, bad) {
			t.Errorf("hidden rune %q leaked: %q", bad, joined)
		}
	}
	if !strings.Contains(joined, "safe") || !strings.Contains(joined, "end") {
		t.Errorf("visible text lost: %q", joined)
	}
}

func TestRenderStripsWholeAnsiSequences(t *testing.T) {
	out := Render("hello \x1b[31mred\x1b[0m \x1b]0;title\x07plain", DefaultStyle(false))
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, "hello red plain") {
		t.Errorf("visible text lost: %q", joined)
	}
	for _, leaked := range []string{"[31m", "[0m", "0;title", "�"} {
		if strings.Contains(joined, leaked) {
			t.Errorf("escape remnant %q leaked: %q", leaked, joined)
		}
	}
}

func TestRenderStripsC1Controls(t *testing.T) {
	joined := strings.Join(Render("a\u0085b\u009cc", DefaultStyle(false)), "\n")
	if joined != "abc" {
		t.Errorf("C1 controls not stripped: %q", joined)
	}
}
