// File: "charset.go"

package transform

import (
	"errors"
	"sort"
	"strings"
	"unicode"
)

// runeRange is an inclusive range of runes.
type runeRange struct {
	lo rune
	hi rune
}

// charSet is a parsed set of runes described by named classes or by literal
// characters and ranges ("0-9", "a-z", "А-Я", "0-9A-F").
type charSet struct {
	ranges []runeRange
	single map[rune]bool
	count  int
}

func (s charSet) contains(r rune) bool {
	if s.single != nil && s.single[r] {
		return true
	}
	for _, rg := range s.ranges {
		if r >= rg.lo && r <= rg.hi {
			return true
		}
	}
	return false
}

func (s charSet) size() int {
	return s.count
}

// runes enumerates the set runes in sorted order.
func (s charSet) runes() []rune {
	out := make([]rune, 0, s.count)
	for _, rg := range s.ranges {
		for r := rg.lo; r <= rg.hi && len(out) < MaxCharSetRunes; r++ {
			out = append(out, r)
		}
	}
	if len(s.single) > 0 {
		extra := make([]rune, 0, len(s.single))
		for r := range s.single {
			extra = append(extra, r)
		}
		sort.Slice(extra, func(i, j int) bool { return extra[i] < extra[j] })
		seen := make(map[rune]bool, len(out))
		for _, r := range out {
			seen[r] = true
		}
		for _, r := range extra {
			if !seen[r] {
				out = append(out, r)
			}
		}
	}
	if len(out) > MaxCharSetRunes {
		out = out[:MaxCharSetRunes]
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// parseCharSet parses a character-class specification.
func parseCharSet(spec string) (charSet, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return charSet{}, errors.New("transform: empty character class")
	}
	if set, ok := namedCharSets[spec]; ok {
		return set, nil
	}
	return parseRawCharSet(spec)
}

func parseRawCharSet(spec string) (charSet, error) {
	runes := []rune(spec)
	var out charSet
	for i := 0; i < len(runes); i++ {
		lo := runes[i]
		if i+2 < len(runes) && runes[i+1] == '-' {
			hi := runes[i+2]
			if hi < lo {
				return charSet{}, errors.New("transform: invalid character range")
			}
			if int(hi-lo)+1 > MaxCharSetRunes {
				return charSet{}, errors.New("transform: character range is too large")
			}
			out.ranges = append(out.ranges, runeRange{lo: lo, hi: hi})
			out.count += int(hi-lo) + 1
			i += 2
			continue
		}
		if out.single == nil {
			out.single = map[rune]bool{}
		}
		if !out.single[lo] {
			out.single[lo] = true
			out.count++
		}
	}
	if out.count == 0 || out.count > MaxCharSetRunes {
		return charSet{}, errors.New("transform: invalid character class")
	}
	return out, nil
}

func mustCharSet(spec string) charSet {
	set, err := parseRawCharSet(spec)
	if err != nil {
		return charSet{}
	}
	return set
}

// namedCharSets are predefined character classes usable in Rules.
var namedCharSets = map[string]charSet{
	"digit":          mustCharSet("0-9"),
	"digits":         mustCharSet("0-9"),
	"latin_lower":    mustCharSet("a-z"),
	"latin_upper":    mustCharSet("A-Z"),
	"latin":          mustCharSet("A-Za-z"),
	"cyrillic_lower": mustCharSet("а-яё"),
	"cyrillic_upper": mustCharSet("А-ЯЁ"),
	"cyrillic":       mustCharSet("А-Яа-яЁё"),
	"greek_lower":    mustCharSet("α-ω"),
	"greek_upper":    mustCharSet("Α-Ω"),
	"hex_lower":      mustCharSet("0-9a-f"),
	"hex_upper":      mustCharSet("0-9A-F"),
	"alnum":          mustCharSet("0-9A-Za-z"),
	"alpha":          mustCharSet("A-Za-z"),
	"word":           mustCharSet("0-9A-Za-z_"),
}

// defaultCharClasses is the automatic character-class mapping:
// digits to digits, letters to the same script and case, everything else
// (separators, punctuation, whitespace) preserved.
var defaultCharClasses = [][2]string{
	{"0-9", "0-9"},
	{"a-z", "a-z"},
	{"A-Z", "A-Z"},
	{"а-яё", "а-яё"},
	{"А-ЯЁ", "А-ЯЁ"},
	{"α-ω", "α-ω"},
	{"Α-Ω", "Α-Ω"},
}

// classMap maps a source character class to a target character class.
type classMap struct {
	source      charSet
	target      charSet
	targetRunes []rune
}

// scriptRanges lists fallback letter ranges used for scripts not covered by
// the ASCII/Latin/Cyrillic/Greek automatic classes.
var scriptRanges = []struct {
	lo rune
	hi rune
}{
	{0x0530, 0x058F}, // Armenian
	{0x0590, 0x05FF}, // Hebrew
	{0x0600, 0x06FF}, // Arabic
	{0x0900, 0x097F}, // Devanagari
	{0x0980, 0x09FF}, // Bengali
	{0x0E00, 0x0E7F}, // Thai
	{0x10A0, 0x10FF}, // Georgian
	{0x1100, 0x11FF}, // Hangul Jamo
	{0x3040, 0x309F}, // Hiragana
	{0x30A0, 0x30FF}, // Katakana
	{0x4E00, 0x9FFF}, // CJK Unified Ideographs
	{0xAC00, 0xD7AF}, // Hangul Syllables
}

func fallbackLetter(r rune) rune {
	for _, sc := range scriptRanges {
		if r >= sc.lo && r <= sc.hi {
			return sc.lo + rune(int(r)%int(sc.hi-sc.lo+1))
		}
	}
	return r
}

func isASCIIAlpha(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isAnyLetter(r rune) bool {
	return unicode.IsLetter(r)
}

// EOF: "charset.go"
