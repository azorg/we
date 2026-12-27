package markdown // import "github.com/azorg/we/pkg/markdown"


CONSTANTS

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
    DefaultStyle ANSI colors.

const (
	// OSC133A marks the prompt start.
	OSC133A = "\x1b]133;A\x07"

	// OSC133B marks the command/input start.
	OSC133B = "\x1b]133;B\x07"

	// OSC133C marks the command output/result start.
	OSC133C = "\x1b]133;C\x07"
)
    OSC 133 prompt boundary markers used by TUI transcript navigation. They must
    only be emitted on interactive terminals and never in pipes/logs.


FUNCTIONS

func HiddenRune(r rune) bool
    HiddenRune reports whether r is a bidirectional control or zero-width
    formatting character that can hide or spoof displayed text (REQ-SEC-036).

func IsImageLine(line string) bool
    IsImageLine reports whether a line is a standalone markdown image
    `![alt](src)` (optional surrounding spaces), the form Render hands to
    Style.Image instead of formatting it as a link.

func Render(text string, style Style) []string
    Render converts markdown text into sanitized display lines, applying ANSI
    styling when style.Colors is enabled. Fenced code blocks (including syntax
    highlighting, Mermaid diagrams per style.Mermaid and LaTeX/Mermaid text
    fallback), diff blocks, headings, lists, blockquotes, tables, links/OSC 8,
    hr, inline code and bold/italic/strike are supported.

func RenderInlineMath(text string, width int) string
    RenderInlineMath renders inline LaTeX math in plain text (no markdown
    formatting) at most width cells wide; width <= 0 disables the width check.
    Unsupported, malformed, pending or over-wide formulas stay as raw source.
    TUI user prompts use it to show math while keeping the `> ` prompt format.

func RuneWidth(r rune) int
    RuneWidth measures an isolated rune. Use VisibleWidth for complete strings.

func Truncate(s string, width int) string
    Truncate limits a styled line to complete graphemes within the cell budget.

func VisibleWidth(s string) int
func Wrap(s string, width int) []string
    Wrap splits styled text at word and Unicode boundaries in terminal cells.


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

	// LinkMetadata emits OSC 8 markers for HTTP(S) links, including bare URLs,
	// even in plain style. The caller must strip markers before plain output.
	LinkMetadata bool

	// Muted colors blockquotes/rules/indent markers and table borders.
	Muted string

	// Image renders a markdown image line `![alt](src)` that occupies the whole
	// line (trimmed). It returns the output lines to emit verbatim (no
	// styling, wrapping or prefixes); ok=false keeps the default text
	// rendering as a link. Inline images inside a paragraph always render as
	// links.
	Image func(alt, src string) (lines []string, ok bool)

	// Mermaid selects the fenced ```mermaid rendering mode: "off", "final" or
	// "streaming" (empty means "streaming", the pi default). off keeps the
	// text fallback, final renders closed blocks in completed text, and
	// streaming also renders partial blocks while text is streaming.
	Mermaid string

	// MermaidStreaming marks the rendered text as still streaming, so the
	// "final" mode keeps the fallback until the message completes and
	// "streaming" mode tolerates incomplete diagrams with warnings.
	MermaidStreaming bool

	// Width limits tables, LaTeX math and Mermaid diagrams in display
	// cells. Tables wrap inside cells; oversized math and diagrams fall
	// back to source. Zero means unbounded rendering.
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
    Style configures ANSI styling for markdown rendering.

func DefaultStyle(colors bool) Style
    DefaultStyle returns a readable style (colors can be disabled for line
    mode).

