// File: "mindmap.go"

package mermaid

import (
	"fmt"
	"strings"
	"unicode"
)

// mindNode is one node of a mindmap tree.
type mindNode struct {
	// text is the fitted node text.
	text string

	// children are the child nodes in order.
	children []*mindNode
}

// mindShapes are the bracket pairs wrapping a mindmap node text.
var mindShapes = [][2]string{
	{"((", "))"},
	{"))", "(("},
	{"(-", "-)"},
	{"{{", "}}"},
	{"[", "]"},
	{"(", ")"},
}

// nodeText extracts the text of a mindmap node line.
func nodeText(body string) string {
	for _, pair := range mindShapes {
		open, close := pair[0], pair[1]
		at := strings.Index(body, open)
		if at != -1 && strings.HasSuffix(body, close) &&
			len([]rune(body)) > len([]rune(body[:at]))+len([]rune(open))+len([]rune(close))-1 {
			start := at + len(open)
			end := len(body) - len(close)
			if start <= end {
				return cleanLabel(body[start:end])
			}
		}
	}
	return cleanLabel(body)
}

// parseMindmap parses an indentation-tree mindmap.
func parseMindmap(src string) ([]*mindNode, []string, bool) {
	lines := srcLines(src)
	fe := frontmatterEnd(lines)
	if fe > len(lines) {
		fe = len(lines)
	}
	lines = lines[fe:]
	headerAt := -1
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			headerAt = i
			break
		}
	}
	if headerAt == -1 || strings.ToLower(strings.TrimSpace(lines[headerAt])) != "mindmap" {
		return nil, nil, false
	}
	var roots []*mindNode
	var warnings []string
	type stackEntry struct {
		indent int
		node   *mindNode
	}
	var stack []stackEntry
	count := 0
	truncated := false
	for _, raw := range lines[headerAt+1:] {
		noComment := raw
		if i := strings.Index(noComment, "%%"); i != -1 {
			noComment = noComment[:i]
		}
		if strings.TrimSpace(noComment) == "" {
			continue
		}
		trimmedLeft := strings.TrimLeftFunc(noComment, unicode.IsSpace)
		indent := len([]rune(noComment)) - len([]rune(trimmedLeft))
		body := strings.TrimSpace(noComment)
		if strings.HasPrefix(body, "::icon") || strings.HasPrefix(body, ":::") {
			continue
		}
		text := nodeText(body)
		if text == "" {
			warnings = append(warnings, `dropped, unreadable statement: "`+body+`"`)
			continue
		}
		if count >= MAX_NODES {
			truncated = true
			break
		}
		count++
		node := &mindNode{text: fitLabel(text, WRAP_WIDTH)}
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, node)
		} else {
			parent := stack[len(stack)-1].node
			parent.children = append(parent.children, node)
		}
		stack = append(stack, stackEntry{indent: indent, node: node})
	}
	if truncated {
		warnings = append(warnings, fmt.Sprintf("diagram truncated: node cap (%d) reached", MAX_NODES))
	}
	if len(roots) == 0 {
		return nil, nil, false
	}
	return roots, warnings, true
}

// layoutMindmap renders a mindmap as an indentation tree.
func layoutMindmap(src string) (*Canvas, []string, bool) {
	roots, warnings, ok := parseMindmap(src)
	if !ok {
		return nil, nil, false
	}
	var rows [][2]string
	var walk func(node *mindNode, prefix, childPrefix string)
	walk = func(node *mindNode, prefix, childPrefix string) {
		rows = append(rows, [2]string{prefix, node.text})
		for i, child := range node.children {
			last := i == len(node.children)-1
			branch := "├── "
			next := "│   "
			if last {
				branch = "└── "
				next = "    "
			}
			walk(child, childPrefix+branch, childPrefix+next)
		}
	}
	for _, root := range roots {
		walk(root, "", "")
	}
	width := 0
	for _, row := range rows {
		if w := stringWidth(row[0]) + stringWidth(row[1]); w > width {
			width = w
		}
	}
	canvas := newCanvas(width, len(rows))
	for y, row := range rows {
		drawText(canvas, row[0], 0, y, rcEdge)
		drawText(canvas, row[1], stringWidth(row[0]), y, rcText)
	}
	return canvas, warnings, true
}

// EOF: "mindmap.go"
