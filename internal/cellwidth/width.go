// File: "width.go"

// Package cellwidth selects the terminal grapheme width profile.
package cellwidth

import (
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// Profile describes measured terminal grapheme width behavior.
type Profile struct {
	// IgnoreVariationSelector16 treats emoji variation selectors as not widening glyphs.
	IgnoreVariationSelector16 bool

	// AdditiveZWJ sums the cells of ZWJ-separated components.
	AdditiveZWJ bool

	// AdditiveModifiers sums the cells of emoji tone modifiers.
	AdditiveModifiers bool
}

var active atomic.Pointer[Profile]

// SetProfile installs the active terminal width profile.
func SetProfile(p Profile) {
	if p == (Profile{}) {
		active.Store(nil)
		return
	}
	active.Store(&p)
}

// CurrentProfile returns the active terminal width profile.
func CurrentProfile() Profile {
	if p := active.Load(); p != nil {
		return *p
	}
	return Profile{}
}

// GraphemeWidth returns the width of one grapheme under the active profile.
func GraphemeWidth(grapheme string, fallback int) int {
	p := CurrentProfile()
	if p == (Profile{}) {
		return fallback
	}
	if p.AdditiveZWJ && strings.ContainsRune(grapheme, '\u200d') {
		total := 0
		for _, part := range strings.Split(grapheme, "\u200d") {
			total += componentWidth(part, p)
		}
		return total
	}
	return componentWidth(grapheme, p)
}

func componentWidth(g string, p Profile) int {
	if p.AdditiveModifiers {
		total, start := 0, 0
		for i, r := range g {
			if r >= 0x1f3fb && r <= 0x1f3ff {
				total += componentWidthPlain(g[start:i], p)
				total += displaywidth.String(string(r))
				start = i + utf8.RuneLen(r)
			}
		}
		if start > 0 {
			return total + componentWidthPlain(g[start:], p)
		}
	}
	return componentWidthPlain(g, p)
}

func componentWidthPlain(g string, p Profile) int {
	if p.IgnoreVariationSelector16 && strings.ContainsRune(g, '\ufe0f') {
		g = strings.ReplaceAll(g, "\ufe0f", "")
		if g == "" {
			return 0
		}
	}
	return displaywidth.String(g)
}

// StringWidth returns the display width under the active profile.
func StringWidth(s string) int {
	if CurrentProfile() == (Profile{}) {
		return displaywidth.String(s)
	}
	total := 0
	g := displaywidth.StringGraphemes(s)
	for g.Next() {
		total += GraphemeWidth(g.Value(), g.Width())
	}
	return total
}

// EOF: "width.go"
