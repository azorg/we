// File: "layout.go"

package latex

import (
	"strings"
	"unicode"
)

// nodeKind selects how a layout node is laid out.
type nodeKind int

const (
	// nodeLines is a block of pre-rendered lines (matrix and cases blocks).
	nodeLines nodeKind = iota

	// nodeFraction stacks a numerator over a denominator.
	nodeFraction

	// nodeOperator stacks limits above and below an operator.
	nodeOperator

	// nodeScript stacks a superscript over a subscript.
	nodeScript
)

// layoutNode is one deferred two-dimensional piece of a formula. Fractions,
// operator limits, stacked scripts and matrices are parsed into nodes and
// placed by renderLayout once the surrounding baseline is known.
type layoutNode struct {
	// kind selects the layout rules for the node.
	kind nodeKind

	// lines holds pre-rendered lines for nodeLines nodes.
	lines []string

	// baseline is the row index of the baseline for nodeLines nodes.
	baseline int

	// numerator and denominator are the fraction parts.
	numerator   string
	denominator string

	// operator is the operator symbol of a nodeOperator node.
	operator string

	// lower and upper are the optional limit or script parts.
	lower *string
	upper *string
}

// layout is the rendered result of a node or of one source line.
type layout struct {
	// lines are the rendered rows.
	lines []string

	// width is the display width of the widest row in cells.
	width int

	// baseline is the row index aligned with the surrounding baseline.
	baseline int
}

// padLayoutLine pads line with spaces to width, centering when requested.
func padLayoutLine(line string, width int, centered bool) string {
	padding := width - VisibleWidth(line)
	if padding < 0 {
		padding = 0
	}
	left := 0
	if centered {
		left = padding / 2
	}
	return strings.Repeat(" ", left) + line + strings.Repeat(" ", padding-left)
}

// joinLayouts places layouts side by side, aligned on their baselines.
func joinLayouts(layouts []layout) layout {
	if len(layouts) == 0 {
		return layout{lines: []string{""}}
	}
	baseline := 0
	below := 0
	for _, l := range layouts {
		if l.baseline > baseline {
			baseline = l.baseline
		}
		if b := len(l.lines) - l.baseline - 1; b > below {
			below = b
		}
	}
	lines := make([]string, 0, baseline+below+1)
	for row := 0; row <= baseline+below; row++ {
		var b strings.Builder
		for _, l := range layouts {
			sourceRow := row - baseline + l.baseline
			if sourceRow >= 0 && sourceRow < len(l.lines) {
				b.WriteString(padLayoutLine(l.lines[sourceRow], l.width, false))
			} else {
				b.WriteString(strings.Repeat(" ", l.width))
			}
		}
		lines = append(lines, strings.TrimRightFunc(b.String(), unicode.IsSpace))
	}
	width := 0
	for _, l := range layouts {
		width += l.width
	}
	return layout{lines: lines, width: width, baseline: baseline}
}

// layoutMarkers returns the layout node markers of one source line as
// [start, end, nodeIndex] rune offsets.
func layoutMarkers(line []rune) [][3]int {
	var out [][3]int
	for i := 0; i < len(line); i++ {
		if line[i] != 0xF0000 {
			continue
		}
		j := i + 1
		num := 0
		digits := 0
		for j < len(line) && line[j] >= '0' && line[j] <= '9' {
			if digits < 9 {
				num = num*10 + int(line[j]-'0')
			}
			digits++
			j++
		}
		if digits == 0 || j >= len(line) || line[j] != 0xF0001 {
			continue
		}
		out = append(out, [3]int{i, j + 1, num})
		i = j
	}
	return out
}

// trailingLayoutMarker returns the node index of a layout marker ending the
// string, if any.
func trailingLayoutMarker(s string) (int, bool) {
	runes := []rune(s)
	markers := layoutMarkers(runes)
	if len(markers) == 0 {
		return 0, false
	}
	last := markers[len(markers)-1]
	if last[1] != len(runes) {
		return 0, false
	}
	return last[2], true
}

// nodeLayout lays out one layout node.
func nodeLayout(node *layoutNode, nodes []layoutNode) layout {
	switch node.kind {
	case nodeFraction:
		numerator := renderLayout(node.numerator, nodes)
		denominator := renderLayout(node.denominator, nodes)
		contentWidth := numerator.width
		if denominator.width > contentWidth {
			contentWidth = denominator.width
		}
		if contentWidth < 1 {
			contentWidth = 1
		}
		width := contentWidth + 2
		lines := make([]string, 0, len(numerator.lines)+1+len(denominator.lines))
		for _, line := range numerator.lines {
			lines = append(lines, padLayoutLine(line, width, true))
		}
		lines = append(lines, " "+strings.Repeat("─", contentWidth)+" ")
		for _, line := range denominator.lines {
			lines = append(lines, padLayoutLine(line, width, true))
		}
		return layout{lines: lines, width: width, baseline: len(numerator.lines)}
	case nodeOperator:
		contentWidth := VisibleWidth(node.operator)
		if node.lower != nil {
			if w := VisibleWidth(*node.lower); w > contentWidth {
				contentWidth = w
			}
		}
		if node.upper != nil {
			if w := VisibleWidth(*node.upper); w > contentWidth {
				contentWidth = w
			}
		}
		var lines []string
		if node.upper != nil {
			lines = append(lines, padLayoutLine(*node.upper, contentWidth, true)+" ")
		}
		lines = append(lines, padLayoutLine(node.operator, contentWidth, true)+" ")
		if node.lower != nil {
			lines = append(lines, padLayoutLine(*node.lower, contentWidth, true)+" ")
		}
		baseline := 0
		if node.upper != nil {
			baseline = 1
		}
		return layout{lines: lines, width: contentWidth + 1, baseline: baseline}
	case nodeScript:
		var upper, lower *layout
		if node.upper != nil {
			l := renderLayout(*node.upper, nodes)
			upper = &l
		}
		if node.lower != nil {
			l := renderLayout(*node.lower, nodes)
			lower = &l
		}
		width := 0
		if upper != nil {
			width = upper.width
		}
		if lower != nil && lower.width > width {
			width = lower.width
		}
		var lines []string
		baseline := 0
		if upper != nil {
			for _, line := range upper.lines {
				lines = append(lines, padLayoutLine(line, width, false))
			}
			baseline = len(upper.lines)
		}
		lines = append(lines, strings.Repeat(" ", width))
		if lower != nil {
			for _, line := range lower.lines {
				lines = append(lines, padLayoutLine(line, width, false))
			}
		}
		return layout{lines: lines, width: width, baseline: baseline}
	default:
		width := 0
		for _, line := range node.lines {
			if w := VisibleWidth(line); w > width {
				width = w
			}
		}
		lines := make([]string, 0, len(node.lines))
		for _, line := range node.lines {
			lines = append(lines, padLayoutLine(line, width, false))
		}
		return layout{lines: lines, width: width, baseline: node.baseline}
	}
}

// startsWithSpace reports whether s begins with whitespace.
func startsWithSpace(s string) bool {
	for _, r := range s {
		return unicode.IsSpace(r)
	}
	return false
}

// endsWithSpace reports whether s ends with whitespace.
func endsWithSpace(s string) bool {
	return s != "" && unicode.IsSpace([]rune(s)[len([]rune(s))-1])
}

// renderLayout places the layout node markers of source and returns the
// resulting rows aligned on the first source line baseline.
func renderLayout(source string, nodes []layoutNode) layout {
	var renderedLines []string
	firstBaseline := 0
	for _, sourceLine := range strings.Split(source, "\n") {
		line := []rune(sourceLine)
		var layouts []layout
		position := 0
		previous := -1
		for _, m := range layoutMarkers(line) {
			index, end, nodeIndex := m[0], m[1], m[2]
			if nodeIndex < 0 || nodeIndex >= len(nodes) {
				continue
			}
			node := &nodes[nodeIndex]
			if index > position {
				sliced := string(line[position:index])
				trimmed := strings.TrimRightFunc(sliced, unicode.IsSpace)
				if previous >= 0 {
					trimmed = strings.TrimRightFunc(strings.TrimLeftFunc(sliced, unicode.IsSpace), unicode.IsSpace)
				}
				preserveLeading := previous >= 0 && nodes[previous].kind == nodeLines && startsWithSpace(sliced)
				preserveTrailing := node.kind == nodeLines && endsWithSpace(sliced)
				text := ""
				switch {
				case trimmed != "":
					if preserveLeading {
						text += " "
					}
					text += trimmed
					if preserveTrailing {
						text += " "
					}
				case preserveLeading || preserveTrailing:
					text = " "
				}
				layouts = append(layouts, layout{lines: []string{text}, width: VisibleWidth(text)})
			}
			layouts = append(layouts, nodeLayout(node, nodes))
			position = end
			previous = nodeIndex
		}
		if position < len(line) {
			sliced := string(line[position:])
			trimmed := sliced
			if previous >= 0 {
				trimmed = strings.TrimLeftFunc(sliced, unicode.IsSpace)
			}
			text := trimmed
			if previous >= 0 && nodes[previous].kind == nodeLines && startsWithSpace(sliced) {
				text = " " + trimmed
			}
			layouts = append(layouts, layout{lines: []string{text}, width: VisibleWidth(text)})
		}
		lineLayout := joinLayouts(layouts)
		if len(renderedLines) == 0 {
			firstBaseline = lineLayout.baseline
		}
		renderedLines = append(renderedLines, lineLayout.lines...)
	}
	width := 0
	for _, line := range renderedLines {
		if w := VisibleWidth(line); w > width {
			width = w
		}
	}
	return layout{lines: renderedLines, width: width, baseline: firstBaseline}
}

// EOF: "layout.go"
