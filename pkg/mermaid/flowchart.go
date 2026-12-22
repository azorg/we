// File: "flowchart.go"

package mermaid

import (
	"fmt"
	"strings"
)

// atShapeNames maps flowchart v2 shape names to the terminal silhouettes.
var atShapeNames = map[string]Shape{
	"rounded": ShapeRound, "stadium": ShapeRound, "pill": ShapeRound,
	"terminal": ShapeRound, "cyl": ShapeRound, "cylinder": ShapeRound,
	"database": ShapeRound, "db": ShapeRound, "circle": ShapeRound,
	"circ": ShapeRound, "sm-circ": ShapeRound, "small-circle": ShapeRound,
	"dbl-circ": ShapeRound, "double-circle": ShapeRound, "fr-circ": ShapeRound,
	"framed-circle": ShapeRound, "start": ShapeRound, "stop": ShapeRound,
	"event": ShapeRound, "delay": ShapeRound, "cloud": ShapeRound,
	"bang": ShapeRound, "diam": ShapeDiamond, "diamond": ShapeDiamond,
	"decision": ShapeDiamond, "question": ShapeDiamond, "hex": ShapeDiamond,
	"hexagon": ShapeDiamond, "prepare": ShapeDiamond,
}

// parseFlowchart parses a flowchart/graph source into a graph.
func parseFlowchart(src string) *Graph {
	statements := statementsOf(src)
	kind := headerKind(statements)
	if kind != "graph" && kind != "flowchart" {
		return nil
	}
	dirToken := "TB"
	if first := words(statements[0]); len(first) > 1 {
		dirToken = first[1]
	}
	graph := newGraph(parseDir(dirToken))
	var stack []int
	var classAssignments []classAssignment
	var hrefs []hrefTarget

	for _, st := range statements[1:] {
		switch asciiLower(firstWord(st)) {
		case "subgraph":
			if len(graph.Groups) >= MAX_GROUPS || len(stack) >= MAX_GROUP_DEPTH {
				if graph.Truncated == "" {
					graph.Truncated = fmt.Sprintf("subgraph cap (%d groups, depth %d) reached", MAX_GROUPS, MAX_GROUP_DEPTH)
				}
				break
			}
			rest := strings.TrimSpace(st[len("subgraph"):])
			id, label := parseSubgraphDecl(rest)
			parent := -1
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			graph.Groups = append(graph.Groups, Group{ID: id, Label: label, Parent: parent})
			stack = append(stack, len(graph.Groups)-1)
			graph.CurGroup = stack[len(stack)-1]
			continue
		case "end":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if len(stack) > 0 {
				graph.CurGroup = stack[len(stack)-1]
			} else {
				graph.CurGroup = -1
			}
			continue
		case "classdef":
			if def := parseClassDef(st[len(firstWord(st)):]); def != nil {
				for _, name := range def.names {
					graph.ClassDefs[name] = def.props
				}
			}
			continue
		case "class":
			if assign := parseClassAssign(st[len(firstWord(st)):]); assign != nil {
				classAssignments = append(classAssignments, *assign)
			}
			continue
		case "click":
			if target := parseHref(st[len(firstWord(st)):]); target != nil {
				hrefs = append(hrefs, *target)
			}
			continue
		case "style", "linkstyle", "direction":
			continue
		}
		if graph.Truncated == "" {
			parseFlowStatement(st, graph)
		}
		if graph.Truncated != "" {
			break
		}
	}
	graph.applyClasses(classAssignments)
	graph.applyHrefs(hrefs)
	if graph.Truncated != "" {
		graph.Warnings = append(graph.Warnings, "diagram truncated: "+graph.Truncated)
	}
	if len(graph.Nodes) == 0 {
		return nil
	}
	return graph
}

// parseSubgraphDecl parses `id[Title]`, `"Title"` or a bare title.
func parseSubgraphDecl(rest string) (string, string) {
	if strings.HasPrefix(rest, `"`) {
		close := strings.Index(rest[1:], `"`)
		if close != -1 {
			label := rest[1 : 1+close]
			return label, decodeHTMLEntities(label)
		}
	}
	if open := strings.Index(rest, "["); open != -1 {
		id := strings.TrimSpace(rest[:open])
		raw := rest[open+1:]
		raw = strings.TrimRight(raw, "]")
		label := cleanLabel(strings.TrimSpace(raw))
		if id != "" && label != "" {
			return id, label
		}
	}
	return rest, rest
}

// flowChar returns the rune at i, or 0 when out of range.
func flowChar(chars []rune, i int) rune {
	if i < 0 || i >= len(chars) {
		return 0
	}
	return chars[i]
}

// parseFlowStatement parses one flowchart statement.
func parseFlowStatement(st string, graph *Graph) {
	chars := []rune(st)
	i := 0
	head, ok := parseFlowNodeGroup(chars, i, graph)
	if !ok {
		if graph.Truncated == "" {
			graph.Warnings = append(graph.Warnings, `dropped, does not start with a node: "`+st+`"`)
		}
		return
	}
	prev := head.group
	i = head.next
	for {
		i = flowSkipSpaces(chars, i)
		if i >= len(chars) {
			break
		}
		link := parseFlowLink(chars, i)
		if link == nil {
			if graph.Truncated == "" {
				graph.Warnings = append(graph.Warnings, `dropped, expected a link: "`+string(chars[i:])+`"`)
			}
			break
		}
		i = flowSkipSpaces(chars, link.next)
		target, ok := parseFlowNodeGroup(chars, i, graph)
		if !ok {
			if graph.Truncated == "" {
				graph.Warnings = append(graph.Warnings, `dropped, link has no target: "`+st+`"`)
			}
			break
		}
		i = target.next
		for _, f := range prev {
			for _, t := range target.group {
				reversed := link.left == HeadArrow && link.right != HeadArrow
				var from, to int
				var headTo, headFrom Head
				if reversed {
					from, to = t, f
					headTo, headFrom = HeadArrow, link.right
				} else {
					from, to = f, t
					headTo, headFrom = link.right, link.left
				}
				if !graph.pushEdge(Edge{From: from, To: to, Label: link.label, HeadTo: headTo, HeadFrom: headFrom, Line: link.line}) {
					return
				}
			}
		}
		prev = target.group
	}
}

// flowGroup is a parsed node group and the cursor past it.
type flowGroup struct {
	// group are the node indices in the group.
	group []int

	// next is the cursor past the group.
	next int
}

// parseFlowNodeGroup parses nodes joined by `&`.
func parseFlowNodeGroup(chars []rune, start int, graph *Graph) (flowGroup, bool) {
	first, ok := parseFlowNode(chars, start, graph)
	if !ok {
		return flowGroup{}, false
	}
	group := []int{first.index}
	i := first.next
	for {
		j := flowSkipSpaces(chars, i)
		if flowChar(chars, j) != '&' {
			break
		}
		next, ok := parseFlowNode(chars, j+1, graph)
		if !ok {
			return flowGroup{}, false
		}
		group = append(group, next.index)
		i = next.next
	}
	return flowGroup{group: group, next: i}, true
}

// flowSkipSpaces skips spaces and tabs.
func flowSkipSpaces(chars []rune, i int) int {
	for i < len(chars) && (chars[i] == ' ' || chars[i] == '\t') {
		i++
	}
	return i
}

// flowNodeRef is a parsed node and the cursor past it.
type flowNodeRef struct {
	// index is the node index, or -1 when the cap was hit.
	index int

	// next is the cursor past the node.
	next int
}

// parseFlowNode parses one node with its id, shape and tags.
func parseFlowNode(chars []rune, start int, graph *Graph) (flowNodeRef, bool) {
	i := flowSkipSpaces(chars, start)
	idStart := i
	for i < len(chars) && (isIDChar(chars[i]) || (chars[i] == '-' && i+1 < len(chars) && isIDChar(chars[i+1]))) {
		i++
	}
	if i == idStart {
		return flowNodeRef{}, false
	}
	id := string(chars[idStart:i])
	var shaped shapedNode
	if flowChar(chars, i) == '@' && flowChar(chars, i+1) == '{' {
		shaped = readAtShape(chars, i+2)
	} else {
		shaped = readShapeAt(chars, i)
	}
	if shaped.unclosed != "" {
		graph.Warnings = append(graph.Warnings, `node "`+id+`": label is missing its closing `+"`"+shaped.unclosed+"`")
	}
	index, ok := graph.nodeIndex(id, shaped.label, shaped.shape)
	if !ok {
		return flowNodeRef{}, false
	}
	next := shaped.after
	if flowChar(chars, next) == ':' && flowChar(chars, next+1) == ':' && flowChar(chars, next+2) == ':' {
		k := next + 3
		for k < len(chars) && (isIDChar(chars[k]) || chars[k] == '-') {
			k++
		}
		for k > next+3 && chars[k-1] == '-' {
			k--
		}
		if k > next+3 {
			graph.addClass(index, string(chars[next+3:k]))
			next = k
		}
	}
	return flowNodeRef{index: index, next: next}, true
}

// shapedNode is the result of a node shape bracket.
type shapedNode struct {
	// shape is the box silhouette.
	shape Shape

	// label is the cleaned label, nil when no bracket was given.
	label *string

	// after is the cursor past the bracket.
	after int

	// unclosed is the expected closer that was never found.
	unclosed string
}

// readShapeAt dispatches on the bracket following an id.
func readShapeAt(chars []rune, i int) shapedNode {
	c := flowChar(chars, i)
	n := flowChar(chars, i+1)
	switch c {
	case '[':
		if n == '[' {
			return readShape(chars, i+2, "]]", ShapeRect)
		}
		if n == '(' {
			return readShape(chars, i+2, ")]", ShapeRound)
		}
		return readShape(chars, i+1, "]", ShapeRect)
	case '(':
		if n == '(' {
			return readShape(chars, i+2, "))", ShapeRound)
		}
		if n == '[' {
			return readShape(chars, i+2, "])", ShapeRound)
		}
		return readShape(chars, i+1, ")", ShapeRound)
	case '{':
		if n == '{' {
			return readShape(chars, i+2, "}}", ShapeDiamond)
		}
		return readShape(chars, i+1, "}", ShapeDiamond)
	case '>':
		return readShape(chars, i+1, "]", ShapeRect)
	}
	return shapedNode{shape: ShapeRect, after: i}
}

// runesHavePrefix reports whether chars[i:] starts with s.
func runesHavePrefix(chars []rune, i int, s string) bool {
	rs := []rune(s)
	if i < 0 || i+len(rs) > len(chars) {
		return false
	}
	for k, r := range rs {
		if chars[i+k] != r {
			return false
		}
	}
	return true
}

// readShape reads label text up to closer.
func readShape(chars []rune, start int, closer string, shape Shape) shapedNode {
	j := start
	for j < len(chars) && (chars[j] == ' ' || chars[j] == '\t') {
		j++
	}
	quoted := flowChar(chars, j) == '"'
	i := start
	var text strings.Builder
	inQuotes := false
	for i < len(chars) {
		c := chars[i]
		if quoted && c == '"' {
			inQuotes = !inQuotes
			text.WriteRune(c)
			i++
			continue
		}
		if !inQuotes && runesHavePrefix(chars, i, closer) {
			lbl := cleanLabel(text.String())
			return shapedNode{shape: shape, label: &lbl, after: i + len([]rune(closer))}
		}
		text.WriteRune(c)
		i++
	}
	lbl := cleanLabel(text.String())
	return shapedNode{shape: shape, label: &lbl, after: len(chars), unclosed: closer}
}

// readAtShape reads the v2 `@{shape: ..., label: ...}` body.
func readAtShape(chars []rune, start int) shapedNode {
	i := start
	depth := 0
	inQuotes := false
	for ; i < len(chars); i++ {
		c := chars[i]
		if inQuotes {
			if c == '"' {
				inQuotes = false
			}
		} else if c == '"' {
			inQuotes = true
		} else if c == '{' {
			depth++
		} else if c == '}' {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	body := string(chars[start:i])
	closed := i < len(chars) && chars[i] == '}'
	shape := ShapeRect
	var label *string
	for _, pair := range splitTop(body, isComma) {
		kv := splitOnce(pair, ":")
		if kv == nil {
			continue
		}
		key := asciiLower(strings.TrimSpace(kv[0]))
		switch key {
		case "shape":
			if s, ok := atShapeNames[asciiLower(strings.TrimSpace(kv[1]))]; ok {
				shape = s
			} else {
				shape = ShapeRect
			}
		case "label":
			label = nonEmpty(cleanLabel(kv[1]))
		}
	}
	if closed {
		return shapedNode{shape: shape, label: label, after: i + 1}
	}
	return shapedNode{shape: shape, label: label, after: len(chars), unclosed: "}"}
}

// isLinkChar reports whether r may appear in a flowchart link operator.
func isLinkChar(r rune) bool {
	return r == '-' || r == '.' || r == '=' || r == '<' || r == '>'
}

// flowLink is a parsed link operator.
type flowLink struct {
	// left and right are the head decorations.
	left Head

	// right is the destination head.
	right Head

	// line is the stroke style.
	line LineKind

	// label is the link label, or "".
	label string

	// next is the cursor past the link.
	next int
}

// lineKind infers the stroke style from an operator string.
func lineKind(op string) LineKind {
	if strings.Contains(op, "=") {
		return LineThick
	}
	if strings.Contains(op, ".") {
		return LineDotted
	}
	return LineSolid
}

// trailingHead reads a trailing o/x head when followed by a boundary.
func trailingHead(chars []rune, i int) (Head, int, bool) {
	var head Head
	switch flowChar(chars, i) {
	case 'o':
		head = HeadCircle
	case 'x':
		head = HeadCross
	default:
		return HeadNone, i, false
	}
	after := flowChar(chars, i+1)
	boundary := i+1 >= len(chars) || after == ' ' || after == '\t' || after == '|' || after == '&' || after == ';'
	if !boundary {
		return HeadNone, i, false
	}
	return head, i + 1, true
}

// parseFlowLink parses a link operator and its label.
func parseFlowLink(chars []rune, start int) *flowLink {
	i := flowSkipSpaces(chars, start)
	left := HeadNone
	if (flowChar(chars, i) == 'o' || flowChar(chars, i) == 'x') &&
		(flowChar(chars, i+1) == '-' || flowChar(chars, i+1) == '.' || flowChar(chars, i+1) == '=') {
		if chars[i] == 'o' {
			left = HeadCircle
		} else {
			left = HeadCross
		}
		i++
	}
	opStart := i
	for i < len(chars) && isLinkChar(chars[i]) {
		i++
	}
	if i == opStart {
		return nil
	}
	op1 := string(chars[opStart:i])
	if left == HeadNone && strings.HasPrefix(op1, "<") {
		left = HeadArrow
	}
	line := lineKind(op1)
	right := HeadNone
	if strings.Contains(op1, ">") {
		right = HeadArrow
	}
	if right == HeadNone {
		if h, next, ok := trailingHead(chars, i); ok {
			right = h
			i = next
		}
	}
	if flowChar(chars, i) == '|' {
		i++
		lStart := i
		inQuotes := false
		for i < len(chars) && (inQuotes || chars[i] != '|') {
			if chars[i] == '"' {
				inQuotes = !inQuotes
			}
			i++
		}
		label := cleanLabel(string(chars[lStart:i]))
		if flowChar(chars, i) == '|' {
			i++
		}
		lbl := ""
		if n := nonEmpty(label); n != nil {
			lbl = *n
		}
		return &flowLink{left: left, right: right, line: line, label: lbl, next: i}
	}
	if right == HeadNone {
		textStart := flowSkipSpaces(chars, i)
		j := textStart
		for j < len(chars) {
			if chars[j] == '"' {
				j++
				for j < len(chars) && chars[j] != '"' {
					j++
				}
				if j < len(chars) {
					j++
				}
			} else if j+1 < len(chars) && isLinkChar(chars[j]) && isLinkChar(chars[j+1]) {
				break
			} else {
				j++
			}
		}
		if j < len(chars) && j > textStart && chars[j] != '<' {
			text := string(chars[textStart:j])
			op2Start := j
			for j < len(chars) && isLinkChar(chars[j]) {
				j++
			}
			op2 := string(chars[op2Start:j])
			if strings.Contains(op2, ">") {
				right = HeadArrow
			} else if h, next, ok := trailingHead(chars, j); ok {
				right = h
				j = next
			}
			if line == LineSolid {
				line = lineKind(op2)
			}
			lbl := ""
			if n := nonEmpty(cleanLabel(text)); n != nil {
				lbl = *n
			}
			return &flowLink{left: left, right: right, line: line, label: lbl, next: j}
		}
	}
	return &flowLink{left: left, right: right, line: line, next: i}
}

// EOF: "flowchart.go"
