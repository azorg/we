// File: "table.go"

package luadoc

import (
	"regexp"
	"strings"

	"github.com/azorg/we/pkg/markdown"
)

const textWidth = 80

var separatorCell = regexp.MustCompile(`^:?-{3,}:?$`)

// textTables replaces only pipe tables outside fenced examples. Other lines
// retain their original Markdown for the surrounding renderer.
func textTables(src string) string {
	lines := strings.Split(src, "\n")
	var out []string
	var fence string
	for i := 0; i < len(lines); {
		line := lines[i]
		trim := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trim, fence) && strings.Trim(trim, fence[:1]) == "" {
				fence = ""
			}
		case strings.HasPrefix(trim, "```"), strings.HasPrefix(trim, "~~~"):
			fence = trim[:len(trim)-len(strings.TrimLeft(trim, trim[:1]))]
		case i+1 < len(lines) && strings.Contains(line, "|") && strings.Contains(lines[i+1], "---"):
			header := cells(line)
			if isSeparator(lines[i+1], len(header)) {
				rows := [][]string{header}
				i += 2
				for i < len(lines) && strings.Contains(lines[i], "|") {
					row := cells(lines[i])
					if len(row) > len(header) {
						break
					}
					for len(row) < len(header) {
						row = append(row, "")
					}
					rows = append(rows, row)
					i++
				}
				out = append(out, renderGrid(rows))
				continue
			}
		}
		out = append(out, line)
		i++
	}
	return strings.Join(out, "\n")
}

func cells(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(line), "|")
	if !strings.HasSuffix(line, `\|`) {
		line = strings.TrimSuffix(line, "|")
	}
	var parts []string
	var cell strings.Builder
	code := false
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '`':
			code = !code
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			cell.WriteByte('|')
			i++
		case line[i] == '|' && !code:
			parts = append(parts, strings.TrimSpace(cell.String()))
			cell.Reset()
		default:
			cell.WriteByte(line[i])
		}
	}
	return append(parts, strings.TrimSpace(cell.String()))
}

func isSeparator(line string, n int) bool {
	if !strings.Contains(line, "|") {
		return false
	}
	parts := cells(line)
	if len(parts) != n {
		return false
	}
	for _, s := range parts {
		if !separatorCell.MatchString(s) {
			return false
		}
	}
	return true
}

// Reserve the longest word in each column when possible, then distribute
// remaining space evenly until each column reaches its natural width.
func columnWidths(rows [][]string, start, end int) []int {
	n := end - start
	budget := textWidth - 1 - 3*n // leading border, two spaces and a border per column
	widths, natural := make([]int, n), make([]int, n)
	for _, row := range rows {
		for j, s := range row[start:end] {
			natural[j] = max(1, natural[j], markdown.VisibleWidth(s))
			for _, word := range strings.Fields(s) {
				widths[j] = max(widths[j], markdown.VisibleWidth(word))
			}
		}
	}
	used := 0
	for j, w := range widths {
		widths[j] = max(1, w)
		used += widths[j]
	}
	if used > budget {
		used = 0
		for j, w := range natural {
			widths[j] = min(2, w)
			used += widths[j]
		}
	}
	for used < budget {
		before := used
		for j, w := range widths {
			if w < natural[j] && used < budget {
				widths[j]++
				used++
			}
		}
		if before == used {
			break
		}
	}
	return widths
}

func renderGrid(rows [][]string) string {
	var b strings.Builder
	// Split unusually wide schemas into panels so even double-width runes fit.
	const panelSize = (textWidth - 1) / 5
	for start := 0; start < len(rows[0]); start += panelSize {
		end := min(start+panelSize, len(rows[0]))
		widths := columnWidths(rows, start, end)
		var border strings.Builder
		border.WriteByte('+')
		for _, w := range widths {
			border.WriteString(strings.Repeat("-", w+2))
			border.WriteByte('+')
		}
		if start > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(border.String())
		for r, row := range rows {
			wrapped := make([][]string, len(widths))
			height := 1
			for j, w := range widths {
				wrapped[j] = markdown.Wrap(strings.Join(strings.Fields(row[start+j]), " "), w)
				height = max(height, len(wrapped[j]))
			}
			for k := 0; k < height; k++ {
				b.WriteString("\n|")
				for j, w := range widths {
					part := ""
					if k < len(wrapped[j]) {
						part = wrapped[j][k]
					}
					b.WriteByte(' ')
					b.WriteString(part)
					b.WriteString(strings.Repeat(" ", w-markdown.VisibleWidth(part)+1))
					b.WriteByte('|')
				}
			}
			if r == 0 || r == len(rows)-1 {
				b.WriteByte('\n')
				b.WriteString(border.String())
			}
		}
	}
	return b.String()
}

// EOF: "table.go"
