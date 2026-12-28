// File: "width.go"

// Package textwidth measures terminal text in cells and wraps whole graphemes.
// It handles rendered CSI and OSC sequences and can strip ANSI escape
// sequences as a unit; it does not sanitize other untrusted input.
package textwidth

import (
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/cellwidth"
	"github.com/azorg/we/internal/linewrap"
	"github.com/clipperhouse/displaywidth"
)

// StripANSI removes complete ANSI escape sequences together with their
// parameters and terminators: CSI, OSC (including OSC 8 hyperlinks), DCS,
// SOS, PM, APC, short ESC sequences (charset selection, keypad modes, RIS)
// and their C1 introducer forms. Unterminated sequences at the end of s are
// removed through the end of s; other text and control characters are left
// untouched.
func StripANSI(s string) string {
	return stripANSI(s, false)
}

// StripANSIExceptSGR removes terminal escapes except numeric CSI SGR styles.
func StripANSIExceptSGR(s string) string {
	return stripANSI(s, true)
}

func stripANSI(s string, keepSGR bool) string {
	if strings.IndexByte(s, 0x1b) < 0 &&
		!strings.ContainsAny(s, "\u009b\u009d\u0090\u0098\u009e\u009f") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if n := ansiSeqLen(s, i); n > 0 {
			if keepSGR && isSGR(s[i:i+n]) {
				b.WriteString(s[i : i+n])
			}
			i += n
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func isSGR(seq string) bool {
	if len(seq) < 3 || len(seq) > 64 || !strings.HasPrefix(seq, "\x1b[") || seq[len(seq)-1] != 'm' {
		return false
	}
	for _, c := range seq[2 : len(seq)-1] {
		if (c < '0' || c > '9') && c != ';' && c != ':' {
			return false
		}
	}
	return true
}

// ansiSeqLen returns the byte length of one ANSI escape sequence starting at
// i, or zero when i does not start a supported sequence.
func ansiSeqLen(s string, i int) int {
	if s[i] == 0x1b {
		if i+1 >= len(s) {
			return 1
		}
		switch s[i+1] {
		case '[':
			return 2 + csiSeqLen(s, i+2)
		case ']', 'P', 'X', '^', '_':
			return 2 + strSeqLen(s, i+2)
		default:
			j := i + 1
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
				j++
			}
			if j < len(s) && s[j] >= 0x30 && s[j] <= 0x7e {
				j++
			}
			return j - i
		}
	}
	if s[i] == 0xc2 && i+1 < len(s) {
		switch s[i+1] {
		case 0x9b:
			return 2 + csiSeqLen(s, i+2)
		case 0x9d, 0x90, 0x98, 0x9e, 0x9f:
			return 2 + strSeqLen(s, i+2)
		}
	}
	return 0
}

// csiSeqLen consumes CSI parameters/intermediates and an optional final byte.
// A missing final byte still drops the introducer and parameters so that raw
// SGR fragments never reach the transcript.
func csiSeqLen(s string, start int) int {
	j := start
	for j < len(s) && s[j] >= 0x20 && s[j] <= 0x3f {
		j++
	}
	if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
		j++
	}
	return j - start
}

// strSeqLen consumes an OSC/DCS/SOS/PM/APC body through BEL, ST (ESC \ or C1
// 0x9C), or the end of s when the terminator is missing.
func strSeqLen(s string, start int) int {
	for j := start; j < len(s); j++ {
		if s[j] == 0x07 {
			return j - start + 1
		}
		if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
			return j - start + 2
		}
		if s[j] == 0xc2 && j+1 < len(s) && s[j+1] == 0x9c {
			return j - start + 2
		}
	}
	return len(s) - start
}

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

// TerminalProfile is the terminal grapheme width behavior measured during startup.
type TerminalProfile = cellwidth.Profile

// CurrentTerminalProfile returns the active terminal width profile.
func CurrentTerminalProfile() TerminalProfile { return cellwidth.CurrentProfile() }

// SetTerminalProfile installs the measured terminal width profile.
func SetTerminalProfile(p TerminalProfile) { cellwidth.SetProfile(p) }

// Width counts terminal cells in one styled line. A tab represents four spaces.
// Width counts terminal cells in one styled line. A tab represents four spaces.
func Width(s string) int {
	total := 0
	for len(s) > 0 {
		j := strings.IndexAny(s, "\x1b\t")
		if j < 0 {
			return total + cellwidth.StringWidth(s)
		}
		total += cellwidth.StringWidth(s[:j])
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
