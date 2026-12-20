// File: "interface.go"

package markdown

// Style configures ANSI styling for markdown rendering.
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

// DefaultStyle returns a readable style (colors can be disabled for line mode).
func DefaultStyle(colors bool) Style {
	return Style{
		Colors:    colors,
		Heading:   DefaultHeadingStyle,
		Bold:      DefaultBoldStyle,
		Code:      DefaultCodeStyle,
		CodeBlock: DefaultCodeBlockStyle,
		Link:      DefaultLinkStyle,
		Muted:     DefaultMutedStyle,
		Plus:      DefaultPlusStyle,
		Minus:     DefaultMinusStyle,
		Hunk:      DefaultHunkStyle,
	}
}

// EOF: "interface.go"
