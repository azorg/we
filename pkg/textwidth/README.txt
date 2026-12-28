package textwidth // import "github.com/azorg/we/pkg/textwidth"

Package textwidth measures terminal text in cells and wraps whole graphemes.
It handles rendered CSI and OSC sequences and can strip ANSI escape sequences as
a unit; it does not sanitize other untrusted input.

FUNCTIONS

func EscapeLen(s string, i int) int
    EscapeLen returns the byte length of a CSI or OSC escape sequence starting
    at i, or zero when no complete sequence starts there.

func Following(rs []rune, pos int) int
    Following returns the next grapheme boundary from a rune cursor.

func Next(s string) (int, int)
    Next returns the byte length and width of the first plain grapheme.

func Previous(rs []rune, pos int) int
    Previous returns the start of the grapheme preceding a rune cursor. Only the
    current logical line can affect a grapheme boundary.

func RuneIndex(s string, col int) int
    RuneIndex maps a zero-based column in plain text to a rune offset, rounding
    toward the start of a grapheme if the column falls inside a wide glyph.

func RuneWidth(r rune) int
    RuneWidth measures an isolated rune, counting a tab as four cells.

func SetTerminalProfile(p TerminalProfile)
    SetTerminalProfile installs the measured terminal width profile.

func StripANSI(s string) string
    StripANSI removes complete ANSI escape sequences together with their
    parameters and terminators: CSI, OSC (including OSC 8 hyperlinks), DCS,
    SOS, PM, APC, short ESC sequences (charset selection, keypad modes,
    RIS) and their C1 introducer forms. Unterminated sequences at the end of s
    are removed through the end of s; other text and control characters are left
    untouched.

func StripANSIExceptSGR(s string) string
    StripANSIExceptSGR removes terminal escapes except numeric CSI SGR styles.

func Truncate(s string, width int) string
    Truncate keeps a prefix of whole graphemes, closing styles and links at the
    cut. A nonpositive width preserves the unbounded Markdown convention.

func Width(s string) int
    Width counts terminal cells in one styled line. A tab represents four
    spaces. Width counts terminal cells in one styled line. A tab represents
    four spaces.

func Wrap(s string, width int) []string
    Wrap splits text at word boundaries, then Unicode break opportunities,
    keeping common combining and emoji sequences intact even on narrow lines.


TYPES

type TerminalProfile = cellwidth.Profile
    TerminalProfile is the terminal grapheme width behavior measured during
    startup.

func CurrentTerminalProfile() TerminalProfile
    CurrentTerminalProfile returns the active terminal width profile.

