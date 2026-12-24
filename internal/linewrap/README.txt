package linewrap // import "github.com/azorg/we/internal/linewrap"

Package linewrap chooses terminal line breaks without changing source text.

FUNCTIONS

func Next(s string) (int, int)
    Next returns the byte length and cell count of the first plain grapheme.

func Space(r rune) bool
    Space reports a removable word separator, excluding non-breaking spaces.

func Split(s string, width int, escape func(string, int) int) []string
    Split returns contiguous slices of one logical line. A nil escape scanner
    selects lossless editor mode; display mode can trim a separator at the
    margin. All offsets are absolute: even a forced break inside a long token
    retains the next Unicode break and the end of the current plain span.

