package cellwidth // import "github.com/azorg/we/internal/cellwidth"

Package cellwidth selects the terminal grapheme width profile.

FUNCTIONS

func GraphemeWidth(grapheme string, fallback int) int
    GraphemeWidth returns the width of one grapheme under the active profile.

func SetProfile(p Profile)
    SetProfile installs the active terminal width profile.

func StringWidth(s string) int
    StringWidth returns the display width under the active profile.


TYPES

type Profile struct {
	// IgnoreVariationSelector16 treats emoji variation selectors as not widening glyphs.
	IgnoreVariationSelector16 bool

	// AdditiveZWJ sums the cells of ZWJ-separated components.
	AdditiveZWJ bool

	// AdditiveModifiers sums the cells of emoji tone modifiers.
	AdditiveModifiers bool
}
    Profile describes measured terminal grapheme width behavior.

func CurrentProfile() Profile
    CurrentProfile returns the active terminal width profile.

