// File: "split_test.go"

package linewrap

import (
	"slices"
	"strings"
	"testing"
)

func TestSpace(t *testing.T) {
	for _, tc := range []struct {
		r    rune
		want bool
	}{
		{' ', true}, {'\t', true}, {'\u2003', true},
		{'\u00a0', false}, {'\u202f', false}, {'\u2007', false}, {'界', false},
	} {
		if got := Space(tc.r); got != tc.want {
			t.Errorf("Space(%U) = %t, want %t", tc.r, got, tc.want)
		}
	}
}

func TestNextGraphemeBytesAndCells(t *testing.T) {
	for _, tc := range []struct {
		input        string
		bytes, cells int
	}{
		{"", 0, 0}, {"\tx", 1, 4}, {"e\u0301x", 3, 1}, {"界x", 3, 2},
		{"👩‍💻x", len("👩‍💻"), 2}, {"\u0301x", 2, 0},
	} {
		if n, w := Next(tc.input); n != tc.bytes || w != tc.cells {
			t.Errorf("Next(%q) = (%d, %d), want (%d, %d)", tc.input, n, w, tc.bytes, tc.cells)
		}
	}
}

func TestSplitBoundaries(t *testing.T) {
	const color, reset = "\x1b[31m", "\x1b[0m"
	scan := func(s string, i int) int {
		for _, seq := range []string{color, reset} {
			if strings.HasPrefix(s[i:], seq) {
				return len(seq)
			}
		}
		return 0
	}
	for _, tc := range []struct {
		name, input string
		width       int
		display     bool
		want        []string
	}{
		{"empty", "", 3, false, []string{""}},
		{"zero width", "a b", 0, false, []string{"a b"}},
		{"exact and word break", "hi abc xyz", 6, false, []string{"hi ", "abc ", "xyz"}},
		{"forced then word break", "abcde f", 3, false, []string{"abc", "de ", "f"}},
		{"soft break", "ab-cd", 4, false, []string{"ab-", "cd"}},
		{"wide over margin", "界x", 1, false, []string{"界", "x"}},
		{"combining cluster", "e\u0301x", 1, false, []string{"e\u0301", "x"}},
		{"editor margin separator", "ab cd", 2, false, []string{"ab", " ", "cd"}},
		{"display margin separator", "ab cd", 2, true, []string{"ab ", "cd"}},
		{"display escape spans", color + "ab" + reset + "c", 2, true, []string{color + "ab" + reset, "c"}},
		{"unrecognized escape", "a\x1bb", 1, true, []string{"a\x1b", "b"}},
		{"escape only", reset, 1, true, []string{reset}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var escape func(string, int) int
			if tc.display {
				escape = scan
			}
			if got := Split(tc.input, tc.width, escape); !slices.Equal(got, tc.want) {
				t.Errorf("Split(%q, %d) = %q, want %q", tc.input, tc.width, got, tc.want)
			}
		})
	}
}

// EOF: "split_test.go"
