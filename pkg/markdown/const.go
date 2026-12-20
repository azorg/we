// File: "const.go"

package markdown

// Immutable display width and sanitization constants.
const (
	// tabWidth is the displayed width of a tab in cells.
	tabWidth = 4
	// wideRuneWidth is the cell width of East Asian wide/emoji runes.
	wideRuneWidth = 2
	// minPrintableRune and maxASCIIRune bound printable ASCII input.
	minPrintableRune = 0x20
	maxASCIIRune     = 0x7f
)

// EOF: "const.go"
