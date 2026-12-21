// File: "width.go"

package markdown

import "unicode"

// HiddenRune reports whether r is a bidirectional control or zero-width
// formatting character that can hide or spoof displayed text (REQ-SEC-036).
func HiddenRune(r rune) bool {
	switch {
	case r >= 0x202a && r <= 0x202e,
		r >= 0x2066 && r <= 0x2069,
		r == 0x200b || r == 0x200c || r == 0x200d || r == 0x200e || r == 0x200f,
		r >= 0x2060 && r <= 0x2064,
		r == 0xfeff, r == 0x00ad:
		return true
	}
	return false
}

// RuneWidth returns the display cell width of one rune: 0 for combining and
// format controls, 2 for East Asian wide/emoji, 4 for tab, otherwise 1.
func RuneWidth(r rune) int {
	if r == 0 {
		return 0
	}
	if r == '\t' {
		return tabWidth
	}
	if r < 32 || (r >= 0x7f && r < 0xa0) {
		return 0
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r == 0x2329 || r == 0x232a,
		r >= 0x2e80 && r <= 0xa4cf && r != 0x303f,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe10 && r <= 0xfe19,
		r >= 0xfe30 && r <= 0xfe6f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f300 && r <= 0x1faff,
		r >= 0x20000 && r <= 0x3fffd:
		return wideRuneWidth
	}
	return 1
}

// EOF: "width.go"
