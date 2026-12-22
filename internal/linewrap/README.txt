package linewrap // import "github.com/azorg/we/internal/linewrap"

Package linewrap chooses terminal line breaks without changing source text.

FUNCTIONS

func Next(s string, cells func(rune) int) (int, int)
    Next returns the end offset and cell count of one indivisible unit.
    It groups common marks, emoji modifiers, ZWJ sequences and flag pairs.

func Space(r rune) bool
    Space reports a removable word separator, excluding non-breaking spaces.

func Split(s string, width int, cells func(rune) int, escape func(string, int) int) []string
    Split returns contiguous slices of one logical line. A nil escape scanner
    selects lossless editor mode; display mode may consume a boundary space
    beyond the margin, which the caller trims before painting.

