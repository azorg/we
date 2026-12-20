package diff // import "github.com/azorg/we/pkg/diff"


FUNCTIONS

func Render(text string, style Style) []string
    Render colorizes a unified diff (or a diff-like block) line by line. Control
    characters are sanitized before styling.


TYPES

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
    Style configures unified diff colorization.

func DefaultStyle(colors bool) Style
    DefaultStyle returns a readable ANSI style when colors is true.

