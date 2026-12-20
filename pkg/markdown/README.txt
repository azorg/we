package markdown // import "github.com/azorg/we/pkg/markdown"


FUNCTIONS

func HiddenRune(r rune) bool
    HiddenRune reports whether r is a bidirectional control or zero-width
    formatting character that can hide or spoof displayed text (REQ-SEC-036).

func Render(text string, style Style) []string
    Render converts markdown text into sanitized display lines, applying ANSI
    styling when style.Colors is enabled. Fenced code blocks, diff blocks,
    headings, lists, blockquotes, links, inline code and bold are supported.

func RuneWidth(r rune) int
    RuneWidth returns the display cell width of one rune: 0 for combining and
    format controls, 2 for East Asian wide/emoji, 4 for tab, otherwise 1.

func Truncate(s string, width int) string
    Truncate cuts a styled line to at most width visible runes, preserving ANSI
    SGR sequences and appending a reset if any escape was emitted.

func VisibleWidth(s string) int
    VisibleWidth returns the display width of a line ignoring ANSI SGR escapes.

func Wrap(s string, width int) []string
    Wrap splits a (possibly ANSI-styled) line into display lines no wider than
    width visible runes. Long words are broken to fit the width.


TYPES

type Style struct {
	// Colors enables ANSI SGR wrapping.
	Colors bool
	// Text colors plain text not matched by inline rules.
	Text string
	// Background sets a base background SGR for every rendered line.
	Background string
	// Heading colors headings (# .. ######).
	Heading string
	// Bold colors **bold** text.
	Bold string
	// Code colors inline `code`.
	Code string
	// CodeBlock is the base style for fenced code blocks.
	CodeBlock string
	// Link colors markdown links.
	Link string
	// Muted colors blockquotes/rules/indent markers.
	Muted string
	// Plus/Minus/Hunk are diff line styles inside ```diff blocks.
	Plus  string
	Minus string
	Hunk  string
}
    Style configures ANSI styling for markdown rendering.

func DefaultStyle(colors bool) Style
    DefaultStyle returns a readable style (colors can be disabled for line
    mode).

