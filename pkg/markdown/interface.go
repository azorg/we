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

	// Italic colors *italic* and _italic_ text.
	Italic string

	// Strike colors ~~strikethrough~~ text.
	Strike string

	// Code colors inline `code`.
	Code string

	// CodeBlock is the base style for fenced code blocks.
	CodeBlock string

	// Link colors markdown links.
	Link string

	// Hyperlinks enables OSC 8 clickable links when colors are enabled.
	Hyperlinks bool

	// Muted colors blockquotes/rules/indent markers and table borders.
	Muted string

	// Width is the available display width in cells for rendered LaTeX
	// math; a rendered math line wider than Width falls back to raw source.
	// Zero disables the width check (unbounded rendering).
	Width int

	// Plus/Minus/Hunk are diff line styles inside ```diff blocks.
	Plus  string
	Minus string
	Hunk  string

	// Syntax colors inside fenced code blocks.
	SyntaxKeyword string
	SyntaxString  string
	SyntaxComment string
	SyntaxNumber  string
}

// DefaultStyle returns a readable style (colors can be disabled for line mode).
func DefaultStyle(colors bool) Style {
	return Style{
		Colors:        colors,
		Heading:       DefaultHeadingStyle,
		Bold:          DefaultBoldStyle,
		Italic:        DefaultItalicStyle,
		Strike:        DefaultStrikeStyle,
		Code:          DefaultCodeStyle,
		CodeBlock:     DefaultCodeBlockStyle,
		Link:          DefaultLinkStyle,
		Muted:         DefaultMutedStyle,
		Plus:          DefaultPlusStyle,
		Minus:         DefaultMinusStyle,
		Hunk:          DefaultHunkStyle,
		SyntaxKeyword: DefaultSyntaxKeywordStyle,
		SyntaxString:  DefaultSyntaxStringStyle,
		SyntaxComment: DefaultSyntaxCommentStyle,
		SyntaxNumber:  DefaultSyntaxNumberStyle,
	}
}

// EOF: "interface.go"
