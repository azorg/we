// File: "wrap_test.go"

package markdown

import (
	"strings"
	"testing"
)

func TestWrapUnicodeBoundaries(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
		want  string
	}{
		{"one мир", 5, "one|мир"}, {"a\u2003bbb", 3, "a|bbb"}, {"a\u00a0b c", 3, "a\u00a0b|c"},
		{"ab-cdef", 4, "ab-|cdef"}, {"ab\u200bcdef", 4, "ab\u200b|cdef"},
		{"中文。测试", 4, "中|文。|测试"}, {"文（中文", 4, "文|（中|文"},
		{"e\u0301x", 1, "e\u0301|x"}, {"👍🏽x", 1, "👍🏽|x"}, {"👩‍💻x", 1, "👩‍💻|x"}, {"🇯🇵🇫🇷", 1, "🇯🇵|🇫🇷"},
		{"a\nb\n", 2, "a|b|"},
	} {
		if got := strings.Join(Wrap(tc.text, tc.width), "|"); got != tc.want {
			t.Errorf("Wrap(%q,%d)=%q want %q", tc.text, tc.width, got, tc.want)
		}
	}
}

func TestWrapIsolatesStyleAndLink(t *testing.T) {
	styled := func(s string) string { return "\x1b[31m" + osc8Link(s, "https://example.org") + "\x1b[0m" }
	lines := Wrap(styled("abc def"), 4)
	if len(lines) != 2 || lines[0] != styled("abc") || lines[1] != styled("def") {
		t.Fatalf("unbalanced styles: %q", lines)
	}
}

// EOF: "wrap_test.go"
