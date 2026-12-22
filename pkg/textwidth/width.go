// File: "width.go"

// Package textwidth measures terminal text in cells and wraps whole graphemes.
// It handles rendered CSI and OSC sequences; it does not sanitize untrusted input.
package textwidth

import (
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/linewrap"
	"github.com/clipperhouse/displaywidth"
)

// EscapeLen returns the byte length of a CSI or OSC escape sequence starting
// at i, or zero when no complete sequence starts there.
func EscapeLen(s string, i int) int {
	if i < 0 || i >= len(s)-1 || s[i] != 0x1b {
		return 0
	}
	switch s[i+1] {
	case '[':
		j := i + 2
		for j < len(s) {
			if s[j] == 27 {
				return 0
			}
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j - i + 1
			}
			j++
		}
	case ']':
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j - i + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j - i + 2
			}
			if s[j] == 27 {
				return 0
			}
		}
	}
	return 0
}

// Next returns the byte length and width of the first plain grapheme.
func Next(s string) (int, int) { return linewrap.Next(s) }

// RuneWidth measures an isolated rune, counting a tab as four cells.
func RuneWidth(r rune) int {
	if r == '\t' {
		return 4
	}
	return displaywidth.Rune(r)
}

// Width counts terminal cells in one styled line. A tab represents four spaces.
func Width(s string) int {
	total := 0
	for len(s) > 0 {
		j := strings.IndexAny(s, "\x1b\t")
		if j < 0 {
			return total + displaywidth.String(s)
		}
		total += displaywidth.String(s[:j])
		s = s[j:]
		if n := EscapeLen(s, 0); n > 0 {
			s = s[n:]
			continue
		}
		if s[0] == '\t' {
			total += 4
		}
		s = s[1:]
	}
	return total
}

// RuneIndex maps a zero-based column in plain text to a rune offset, rounding
// toward the start of a grapheme if the column falls inside a wide glyph.
func RuneIndex(s string, col int) int {
	if col <= 0 {
		return 0
	}
	i := 0
	for i < len(s) {
		n, w := Next(s[i:])
		if w > col {
			break
		}
		col -= w
		i += n
	}
	return utf8.RuneCountInString(s[:i])
}

// Truncate keeps a prefix of whole graphemes, closing styles and links at
// the cut. A nonpositive width preserves the unbounded Markdown convention.
func Truncate(s string, width int) string {
	if width <= 0 || Width(s) <= width {
		return s
	}
	i := 0
	for i < len(s) {
		if n := EscapeLen(s, i); n > 0 {
			i += n
			continue
		}
		n, w := Next(s[i:])
		if w > width {
			break
		}
		width -= w
		i += n
	}
	var st wrapStyle
	return st.paint(s[:i])
}

// Previous returns the start of the grapheme preceding a rune cursor.
// Only the current logical line can affect a grapheme boundary.
func Previous(rs []rune, pos int) int {
	pos = min(pos, len(rs))
	if pos <= 0 {
		return 0
	}
	if rs[pos-1] < utf8.RuneSelf && (pos == 1 || rs[pos-2] < utf8.RuneSelf) {
		return pos - 1
	}
	start := pos - 1
	for start > 0 && rs[start-1] != '\n' {
		start--
	}
	s := string(rs[start:pos])
	for len(s) > 0 {
		n, _ := Next(s)
		if n == len(s) {
			break
		}
		start += utf8.RuneCountInString(s[:n])
		s = s[n:]
	}
	return start
}

// Following returns the next grapheme boundary from a rune cursor.
func Following(rs []rune, pos int) int {
	pos = max(pos, 0)
	if pos >= len(rs) {
		return len(rs)
	}
	if pos+1 == len(rs) || rs[pos+1] < utf8.RuneSelf {
		return pos + 1
	}
	end := pos + 1
	for end < len(rs) && rs[end] != '\n' {
		end++
	}
	s := string(rs[pos:end])
	n, _ := Next(s)
	return pos + utf8.RuneCountInString(s[:n])
}

// EOF: "width.go"
