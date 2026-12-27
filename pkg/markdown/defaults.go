// File: "defaults.go"

package markdown

// DefaultStyle ANSI colors.
const (
	// DefaultHeadingStyle is the heading SGR color.
	DefaultHeadingStyle = "38;5;39;1"

	// DefaultBoldStyle is the bold SGR color.
	DefaultBoldStyle = "1"

	// DefaultItalicStyle is the italic SGR attribute.
	DefaultItalicStyle = "3"

	// DefaultStrikeStyle is the strikethrough SGR attribute.
	DefaultStrikeStyle = "9"

	// DefaultCodeStyle is the inline code SGR color.
	DefaultCodeStyle = "38;5;214"

	// DefaultCodeBlockStyle is the code block SGR color.
	DefaultCodeBlockStyle = "38;5;250"

	// DefaultLinkStyle is the link SGR color.
	DefaultLinkStyle = "38;5;45"

	// DefaultMutedStyle is the muted SGR color.
	DefaultMutedStyle = "38;5;244"

	// DefaultPlusStyle is the diff addition SGR color.
	DefaultPlusStyle = "38;5;78"

	// DefaultMinusStyle is the diff deletion SGR color.
	DefaultMinusStyle = "38;5;203"

	// DefaultHunkStyle is the diff hunk SGR color.
	DefaultHunkStyle = "38;5;51"

	// DefaultSyntaxKeywordStyle is the code keyword SGR color.
	DefaultSyntaxKeywordStyle = "38;5;141"

	// DefaultSyntaxStringStyle is the code string SGR color.
	DefaultSyntaxStringStyle = "38;5;114"

	// DefaultSyntaxCommentStyle is the code comment SGR color.
	DefaultSyntaxCommentStyle = "38;5;244"

	// DefaultSyntaxNumberStyle is the code number SGR color.
	DefaultSyntaxNumberStyle = "38;5;179"
)

// EOF: "defaults.go"
