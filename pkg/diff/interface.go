// File: "interface.go"

package diff

// Style configures unified diff colorization.
type Style struct {
	// Colors enables ANSI SGR wrapping.
	Colors bool

	// Plus colors added lines (default green).
	Plus string

	// Minus colors removed lines (default red).
	Minus string

	// Hunk colors hunk headers (default cyan).
	Hunk string

	// Context is the SGR for context lines (empty = plain).
	Context string
}

// DefaultStyle returns a readable ANSI style when colors is true.
func DefaultStyle(colors bool) Style {
	return Style{
		Colors:  colors,
		Plus:    "38;5;78",
		Minus:   "38;5;203",
		Hunk:    "38;5;51",
		Context: "",
	}
}

// EOF: "interface.go"
