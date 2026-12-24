// File: "split.go"

// Package linewrap chooses terminal line breaks without changing source text.
package linewrap

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/internal/cellwidth"
	"github.com/clipperhouse/displaywidth"
	"github.com/clipperhouse/uax14"
)

// Space reports a removable word separator, excluding non-breaking spaces.
func Space(r rune) bool {
	return r != '\u00a0' && r != '\u202f' && r != '\u2007' && unicode.IsSpace(r)
}

// Next returns the byte length and cell count of the first plain grapheme.
func Next(s string) (int, int) {
	if len(s) == 0 {
		return 0, 0
	}
	if s[0] == '\t' {
		return 1, 4
	}
	g := displaywidth.StringGraphemes(s)
	g.Next()
	return len(g.Value()), cellwidth.GraphemeWidth(g.Value(), g.Width())
}

// Split returns contiguous slices of one logical line. A nil escape scanner
// selects lossless editor mode; display mode can trim a separator at the margin.
// All offsets are absolute: even a forced break inside a long token retains
// the next Unicode break and the end of the current plain span.
func Split(s string, width int, escape func(string, int) int) []string {
	if width <= 0 || s == "" {
		return []string{s}
	}
	var rows []string
	type position struct{ offset, cells int }
	var start, word, soft position
	total := 0
	stop, bound := 0, 0
	for i := 0; i < len(s); {
		if i >= stop {
			stop = len(s)
			if escape != nil {
				if n := escape(s, i); n > 0 {
					stop = i + n
					i = stop
					continue
				}
				if j := strings.IndexByte(s[i:], 27); j >= 0 {
					stop = i + max(j, 1)
				}
			}
			bound = i
		}
		if bound <= i {
			advance, _ := uax14.NextBreak(s[i:stop])
			bound = i + advance
		}
		r, _ := utf8.DecodeRuneInString(s[i:stop])
		n, w := Next(s[i:stop])
		space := Space(r)
		// Breaks retain absolute columns so a move back to a word boundary
		// never requires rescanning its continuation.
		if escape != nil && space && total+w-start.cells > width {
			i += n
			total += w
			rows = append(rows, s[start.offset:i])
			start = position{i, total}
			continue
		}
		for total > start.cells && total+w-start.cells > width {
			cut := position{i, total}
			if word.offset > start.offset {
				cut = word
			} else if soft.offset > start.offset {
				cut = soft
			}
			rows = append(rows, s[start.offset:cut.offset])
			start = cut
		}
		i += n
		total += w
		if space {
			word = position{i, total}
		} else if i == bound && i < stop {
			soft = position{i, total}
		}
	}
	if start.offset < len(s) {
		rows = append(rows, s[start.offset:])
	}
	return rows
}

// EOF: "split.go"
