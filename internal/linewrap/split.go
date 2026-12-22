// File: "split.go"

// Package linewrap chooses terminal line breaks without changing source text.
package linewrap

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Space reports a removable word separator, excluding non-breaking spaces.
func Space(r rune) bool {
	return r != '\u00a0' && r != '\u202f' && r != '\u2007' && unicode.IsSpace(r)
}

func cjk(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo)
}

func softBreak(a, b rune) bool {
	if strings.ContainsRune("\u2060\u00a0\u202f\u2007", a) || strings.ContainsRune("\u2060\u00a0\u202f\u2007", b) {
		return false
	}
	if unicode.Is(unicode.Ps, a) || unicode.In(b, unicode.Pe, unicode.Pf) || strings.ContainsRune("。，、！？：；.,!?;:", b) {
		return false
	}
	return a == '-' || a == '‐' || a == '\u200b' || cjk(a) || cjk(b)
}

func regional(r rune) bool { return r >= 0x1f1e6 && r <= 0x1f1ff }

// Next returns the end offset and cell count of one indivisible unit.
// It groups common marks, emoji modifiers, ZWJ sequences and flag pairs.
func Next(s string, cells func(rune) int) (int, int) {
	first, n := utf8.DecodeRuneInString(s)
	w := cells(first)
	prev := first
	pair := regional(first)
	for n < len(s) {
		r, size := utf8.DecodeRuneInString(s[n:])
		if !unicode.IsMark(r) && !(r >= 0x1f3fb && r <= 0x1f3ff) && r != '\u200d' && prev != '\u200d' && !(pair && regional(r)) {
			break
		}
		w += cells(r)
		n += size
		prev = r
		pair = false
	}
	return n, w
}

// Split returns contiguous slices of one logical line. A nil escape scanner
// selects lossless editor mode; display mode may consume a boundary space
// beyond the margin, which the caller trims before painting.
func Split(s string, width int, cells func(rune) int, escape func(string, int) int) []string {
	var rows []string
	for len(s) > 0 {
		i, used, word, soft := 0, 0, 0, 0
		var prev rune
		for i < len(s) {
			if escape != nil {
				if n := escape(s, i); n > 0 {
					i += n
					continue
				}
			}
			r, _ := utf8.DecodeRuneInString(s[i:])
			n, w := Next(s[i:], cells)
			if i > 0 && softBreak(prev, r) {
				soft = i
			}
			if used > 0 && used+w > width {
				switch {
				case escape != nil && Space(r):
					i += n
				case word > 0:
					i = word
				case soft > 0:
					i = soft
				}
				break
			}
			used += w
			i += n
			prev = r
			if Space(r) {
				word = i
			}
		}
		rows = append(rows, s[:i])
		s = s[i:]
	}
	return rows
}

// EOF: "split.go"
