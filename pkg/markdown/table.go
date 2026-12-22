// File: "table.go"

package markdown

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/linewrap"
	"github.com/azorg/we/pkg/textwidth"
)

type column struct{ natural, word, unit int }

func (c *column) measure(s string) {
	total, word := 0, 0
	for len(s) > 0 {
		if n := textwidth.EscapeLen(s, 0); n > 0 {
			s = s[n:]
			continue
		}
		r, _ := utf8.DecodeRuneInString(s)
		n, w := textwidth.Next(s)
		c.unit = max(c.unit, w, 1)
		total += w
		if linewrap.Space(r) {
			word = 0
		} else {
			word += w
			c.word = max(c.word, word)
		}
		s = s[n:]
	}
	c.natural = max(1, c.natural, total)
	c.unit = max(c.unit, 1)
	c.word = max(c.word, c.unit)
}

// fitColumns caps the widest columns first. Protect whole words when
// feasible, and never squeeze a column below its widest indivisible unit.
func fitColumns(cols []column, budget int) []int {
	words, largest := 0, 0
	for _, c := range cols {
		words += c.word
		largest = max(largest, c.natural)
	}
	widths := make([]int, len(cols))
	allocate := func(limit int) int {
		left := budget
		for i, c := range cols {
			floor := c.unit
			if words <= budget {
				floor = c.word
			}
			widths[i] = max(floor, min(limit, c.natural))
			left -= widths[i]
		}
		return left
	}
	limit := sort.Search(largest+1, func(n int) bool { return allocate(n) < 0 }) - 1
	left := allocate(limit)
	for i, c := range cols {
		if left > 0 && widths[i] == limit && widths[i] < c.natural {
			widths[i]++
			left--
		}
	}
	return widths
}

func renderTable(header []string, rows [][]string, style Style) []string {
	data := append([][]string{header}, rows...)
	cols := make([]column, len(header))
	natural, minimum := 1, 1
	for i, row := range data {
		for j, text := range row {
			cell := inline(text, style)
			if i == 0 && style.Bold != "" {
				cell = wrapStyled(cell, style.Bold, style)
			}
			row[j] = cell
			cols[j].measure(cell)
		}
	}
	for _, c := range cols {
		natural += c.natural + 3
		minimum += c.unit + 3
	}
	width := style.Width
	if width <= 0 {
		width = natural
	}
	padding := " "
	if minimum > width {
		padding = ""
	}
	overhead := 1 + 2*len(padding)
	var out []string
	// If even a compact grid cannot fit, keep consecutive groups of columns
	// together, each with its own header. Never wrap an assembled border.
	for start := 0; start < len(cols); {
		end, remaining := start, width-1
		for end < len(cols) && remaining >= cols[end].unit+overhead {
			remaining -= cols[end].unit + overhead
			end++
		}
		if end == start {
			for _, row := range data {
				out = append(out, Wrap(row[start], width)...)
			}
			start++
			continue
		}
		widths := fitColumns(cols[start:end], width-1-(end-start)*overhead)
		border := func(left, mid, right string) string {
			var b strings.Builder
			b.WriteString(left)
			for j, w := range widths {
				if j > 0 {
					b.WriteString(mid)
				}
				b.WriteString(strings.Repeat("─", w+2*len(padding)))
			}
			b.WriteString(right)
			return wrapStyled(b.String(), style.Muted, style)
		}
		out = append(out, border("┌", "┬", "┐"))
		for i, row := range data {
			if i == 1 {
				out = append(out, border("├", "┼", "┤"))
			}
			cells := make([][]string, len(widths))
			height := 1
			for j, w := range widths {
				cells[j] = Wrap(row[start+j], w)
				height = max(height, len(cells[j]))
			}
			for k := 0; k < height; k++ {
				var b strings.Builder
				for j, w := range widths {
					part := ""
					if k < len(cells[j]) {
						part = cells[j][k]
					}
					b.WriteString("│" + padding)
					b.WriteString(part)
					b.WriteString(strings.Repeat(" ", w-VisibleWidth(part)))
					b.WriteString(padding)
				}
				b.WriteString("│")
				out = append(out, b.String())
			}
		}
		out = append(out, border("└", "┴", "┘"))
		start = end
	}
	return out
}

// EOF: "table.go"
