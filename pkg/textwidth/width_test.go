// File: "width_test.go"

package textwidth

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestGeometry(t *testing.T) {
	for _, s := range []string{"✅", "⚠️", "1️⃣", "👍🏽", "🇯🇵", "👩‍💻", "가"} {
		if Width(s) != 2 || RuneIndex(s+"X", 1) != 0 || RuneIndex(s+"X", 2) != len([]rune(s)) {
			t.Errorf("bad geometry for %q", s)
		}
	}
	if got := Width("A\tB"); got != 6 {
		t.Errorf("tab width = %d", got)
	}
	if got := strings.Join(Wrap("中文。测试", 4), "|"); got != "中|文。|测试" {
		t.Errorf("CJK punctuation: %q", got)
	}
	for _, s := range []string{"A" + string(rune(27)) + "B", "abc" + string(rune(27)) + "[", strings.Repeat("x", 131072)} {
		if got := strings.Join(Wrap(s, 1), ""); got != s {
			t.Fatalf("lost content: %d / %d", len(got), len(s))
		}
	}
}

func TestCalibratedProfile(t *testing.T) {
	t.Cleanup(func() { SetTerminalProfile(TerminalProfile{}) })
	SetTerminalProfile(TerminalProfile{IgnoreVariationSelector16: true, AdditiveZWJ: true, AdditiveModifiers: true})
	for s, want := range map[string]int{"⚠️": 1, "🖥️": 1, "👩‍💻": 4, "👍🏽": 4, "✅": 2} {
		if got := Width(s); got != want {
			t.Errorf("Width(%q) = %d, want %d", s, got, want)
		}
		if got, _ := Next(s); got != len(s) {
			t.Errorf("Next(%q) advanced %d bytes", s, got)
		}
	}
	if got := strings.Join(Wrap("A⚠️B", 2), "|"); got != "A⚠️|B" {
		t.Errorf("calibrated wrap = %q", got)
	}
	if got := Truncate("A⚠️B", 2); got != "A⚠️" {
		t.Errorf("calibrated truncate = %q", got)
	}
}

func BenchmarkLongToken(b *testing.B) {
	for _, n := range []int{8192, 32768, 131072} {
		b.Run("x"+strconv.Itoa(n), func(b *testing.B) {
			s := strings.Repeat("x", n)
			b.SetBytes(int64(n))
			for b.Loop() {
				Wrap(s, 78)
			}
		})
	}
}

func TestEscapeLen(t *testing.T) {
	for _, tc := range []struct {
		name, text   string
		offset, want int
	}{
		{"CSI after text", "a\x1b[31;1mb", 1, 7},
		{"OSC with BEL", "\x1b]8;;\x07x", 0, 6},
		{"OSC with ST", "\x1b]8;;\x1b\\x", 0, 7},
		{"negative offset", "\x1b[m", -1, 0},
		{"past end", "\x1b[m", 3, 0},
		{"plain text", "abc", 0, 0},
		{"lone escape", "\x1b", 0, 0},
		{"unrecognized escape", "\x1bX", 0, 0},
		{"unfinished CSI", "\x1b[31", 0, 0},
		{"interrupted CSI", "\x1b[31\x1b[m", 0, 0},
		{"unfinished OSC", "\x1b]8;;url", 0, 0},
		{"interrupted OSC", "\x1b]8;;url\x1b[m", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EscapeLen(tc.text, tc.offset); got != tc.want {
				t.Errorf("EscapeLen(%q, %d) = %d, want %d", tc.text, tc.offset, got, tc.want)
			}
		})
	}
}

func TestGraphemeCursor(t *testing.T) {
	const cluster = "e\u0301"
	if n, w := Next(cluster + "界"); n != 3 || w != 1 {
		t.Errorf("Next combining grapheme = (%d, %d), want (3, 1)", n, w)
	}
	if n, w := Next(""); n != 0 || w != 0 {
		t.Errorf("Next empty text = (%d, %d), want (0, 0)", n, w)
	}
	for r, want := range map[rune]int{'\t': 4, '界': 2, '\u0301': 0, 'x': 1} {
		if got := RuneWidth(r); got != want {
			t.Errorf("RuneWidth(%q) = %d, want %d", r, got, want)
		}
	}
	rs := []rune("ab\n界" + cluster + "z")
	for _, tc := range []struct{ pos, prev, next int }{
		{-1, 0, 1}, {0, 0, 1}, {2, 1, 3}, {3, 2, 4}, {4, 3, 6}, {6, 4, 7}, {7, 6, 7}, {99, 6, 7},
	} {
		if got := Previous(rs, tc.pos); got != tc.prev {
			t.Errorf("Previous at %d = %d, want %d", tc.pos, got, tc.prev)
		}
		if got := Following(rs, tc.pos); got != tc.next {
			t.Errorf("Following at %d = %d, want %d", tc.pos, got, tc.next)
		}
	}
	if got := RuneIndex(cluster+"界", 0); got != 0 {
		t.Errorf("RuneIndex at column zero = %d, want 0", got)
	}
}

func TestStyledTruncateAndWrap(t *testing.T) {
	const red, reset = "\x1b[31m", "\x1b[0m"
	const link, closeLink = "\x1b]8;;https://example.org\x07", "\x1b]8;;\x1b\\"
	styled := red + link + "ab界c" + closeLink + reset
	if got := Width(styled); got != 5 {
		t.Errorf("styled width = %d, want 5", got)
	}
	for _, tc := range []struct {
		text  string
		width int
		want  string
	}{
		{styled, 3, red + link + "ab" + closeLink + reset},
		{styled, 5, styled},
		{styled, 0, styled},
		{"e\u0301界", 1, "e\u0301"},
		{"界z", 1, ""},
	} {
		if got := Truncate(tc.text, tc.width); got != tc.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
	for _, tc := range []struct {
		text  string
		width int
		want  []string
	}{
		{styled, 2, []string{red + link + "ab" + closeLink + reset, red + link + "界" + closeLink + reset, red + link + "c" + closeLink + reset}},
		{"  \nalpha beta\nx", 5, []string{"  ", "alpha", "beta", "x"}},
		{"     ", 2, []string{""}},
		{"a\nb", 0, []string{"a\nb"}},
	} {
		got := Wrap(tc.text, tc.width)
		if !slices.Equal(got, tc.want) {
			t.Errorf("Wrap(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
}

func TestStripANSI(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{"plain", "plain\n\ttext", "plain\n\ttext"},
		{"sgr", "\x1b[38;5;244m+++ b/x.go\x1b[0m", "+++ b/x.go"},
		{"csi cursor", "a\x1b[2K\x1b[1Gb", "ab"},
		{"osc bel", "\x1b]0;title\x07text", "text"},
		{"osc st", "\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\", "link"},
		{"dcs sos pm apc", "\x1bPqdata\x1b\\x\x1bXdata\x1b\\y\x1b^data\x1b\\z\x1b_Gdata\x1b\\ok", "xyzok"},
		{"short esc", "\x1b(Bhello\x1bc", "hello"},
		{"c1 csi", "\u009b31mred\u009b0m", "red"},
		{"c1 osc", "\u009d0;title\u009ctext", "text"},
		{"unterminated", "a\x1b[38;5\x1b]0;title", "a"},
		{"lone esc", "a\x1b", "a"},
		{"not an escape", "[31m literal", "[31m literal"},
	} {
		if got := StripANSI(tc.in); got != tc.want {
			t.Errorf("%s: StripANSI(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

// EOF: "width_test.go"
