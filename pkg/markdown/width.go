// File: "width.go"

package markdown

import "github.com/azorg/we/pkg/textwidth"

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

// RuneWidth measures an isolated rune. Use VisibleWidth for complete strings.
func RuneWidth(r rune) int { return textwidth.RuneWidth(r) }

// EOF: "width.go"
