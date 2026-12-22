// File: "state.go"

package mermaid

import (
	"fmt"
	"strings"
	"unicode"
)

// hasSpace reports whether s contains any whitespace rune.
func hasSpace(s string) bool {
	return strings.ContainsFunc(s, unicode.IsSpace)
}

// compositeDecl is the id and label of a composite state declaration.
type compositeDecl struct {
	// id is the composite identifier.
	id string

	// label is the composite title.
	label string
}

// parseState parses a stateDiagram/stateDiagram-v2 source.
func parseState(src string) *Graph {
	statements := statementsOf(src)
	kind := headerKind(statements)
	if kind != "statediagram" && kind != "statediagram-v2" {
		return nil
	}
	graph := newGraph(DirDown)
	inNote := false
	var classAssignments []classAssignment
	type scopeFrame struct {
		base   int
		region int
	}
	var stack []scopeFrame

	newGroup := func(id, label string) int {
		if len(graph.Groups) >= MAX_GROUPS || len(stack) >= MAX_GROUP_DEPTH {
			if graph.Truncated == "" {
				graph.Truncated = fmt.Sprintf("subgraph cap (%d groups, depth %d) reached", MAX_GROUPS, MAX_GROUP_DEPTH)
			}
			return -1
		}
		graph.Groups = append(graph.Groups, Group{ID: id, Label: label, Parent: graph.CurGroup})
		return len(graph.Groups) - 1
	}
	scopeOf := func() int {
		if len(stack) == 0 {
			return -1
		}
		top := stack[len(stack)-1]
		if top.region != -1 {
			return top.region
		}
		return top.base
	}

	for _, st := range statements[1:] {
		if inNote {
			if asciiLower(st) == "end note" {
				inNote = false
			}
			continue
		}
		first := asciiLower(firstWord(st))
		switch {
		case first == "direction":
			dirToken := ""
			if w := words(st); len(w) > 1 {
				dirToken = w[1]
			}
			graph.Dir = parseDir(dirToken)
		case first == "note":
			if !strings.Contains(st, ":") {
				inNote = true
			}
		case first == "state":
			rest := strings.TrimSpace(st[len(firstWord(st)):])
			open := strings.HasSuffix(rest, "{")
			body := rest
			if open {
				body = strings.TrimSpace(rest[:len(rest)-1])
			}
			if !open {
				if !parseStateDecl(body, graph) {
					graph.drop(st)
				}
			} else {
				named := compositeName(body)
				if named == nil {
					graph.drop(st)
				}
				id := fmt.Sprintf("anon %d", len(graph.Groups))
				label := ""
				if named != nil {
					id = named.id
					label = named.label
				}
				gi := newGroup(id, label)
				if gi != -1 {
					stack = append(stack, scopeFrame{base: gi, region: -1})
					graph.CurGroup = gi
				}
			}
		case first == "}":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			graph.CurGroup = scopeOf()
		case first == "--":
			if len(stack) > 0 {
				top := &stack[len(stack)-1]
				if top.region == -1 {
					r1 := newGroup(fmt.Sprintf("region %d", len(graph.Groups)), "")
					if r1 != -1 {
						for i, g := range graph.NodeGroup {
							if g == top.base {
								graph.NodeGroup[i] = r1
							}
						}
						for i := range graph.Groups {
							if i != r1 && graph.Groups[i].Parent == top.base {
								graph.Groups[i].Parent = r1
							}
						}
					}
				}
				graph.CurGroup = top.base
				next := newGroup(fmt.Sprintf("region %d", len(graph.Groups)), "")
				top.region = next
				if next != -1 {
					graph.CurGroup = next
				} else {
					graph.CurGroup = top.base
				}
			}
		case first == "classdef":
			if def := parseClassDef(st[len(firstWord(st)):]); def != nil {
				for _, name := range def.names {
					graph.ClassDefs[name] = def.props
				}
			}
		case first == "class":
			if assign := parseClassAssign(st[len(firstWord(st)):]); assign != nil {
				classAssignments = append(classAssignments, *assign)
			}
		case first == "hide" || first == "scale":
			// Styling directives carry no layout meaning.
		case strings.Contains(st, "-->"):
			if !parseTransition(st, graph) {
				graph.drop(st)
			}
		default:
			if !parseStateDesc(st, graph) {
				graph.drop(st)
			}
		}
		if graph.Truncated != "" {
			graph.Warnings = append(graph.Warnings, "diagram truncated: "+graph.Truncated)
			break
		}
	}
	graph.applyClasses(classAssignments)
	if len(graph.Nodes) == 0 {
		return nil
	}
	return graph
}

// compositeName extracts the id and label of a composite declaration.
func compositeName(body string) *compositeDecl {
	if strings.HasPrefix(body, `"`) {
		close := strings.Index(body[1:], `"`)
		if close == -1 {
			return nil
		}
		close++
		label := decodeHTMLEntities(body[1:close])
		after := strings.TrimSpace(body[close+1:])
		if strings.HasPrefix(after, "as") {
			after = strings.TrimSpace(after[2:])
		} else {
			after = label
		}
		id := takeTags(after).id
		if id == "" {
			return nil
		}
		return &compositeDecl{id: id, label: label}
	}
	head := body
	if pos := strings.Index(body, "<<"); pos != -1 {
		head = body[:pos]
	}
	id := takeTags(strings.TrimSpace(head)).id
	if id == "" || hasSpace(id) {
		return nil
	}
	return &compositeDecl{id: id, label: id}
}

// parseStateDecl parses the non-composite `state` declarations.
func parseStateDecl(rest string, graph *Graph) bool {
	if rest == "" {
		return true
	}
	if strings.HasPrefix(rest, `"`) {
		close := strings.Index(rest[1:], `"`)
		if close == -1 {
			return false
		}
		close++
		label := rest[1:close]
		after := strings.TrimSpace(rest[close+1:])
		if strings.HasPrefix(after, "as") {
			after = strings.TrimSpace(after[2:])
		} else {
			after = label
		}
		tag := takeTags(after)
		idx, ok := graph.nodeLabel(tag.id, decodeHTMLEntities(label))
		if !ok {
			return false
		}
		for _, cls := range tag.classes {
			graph.addClass(idx, cls)
		}
		return true
	}
	shape := ShapeRound
	token := rest
	stereotyped := false
	if pos := strings.Index(rest, "<<"); pos != -1 {
		stereo := strings.TrimSuffix(rest[pos+2:], ">>")
		stereo = strings.TrimSpace(stereo)
		if stereo == "choice" {
			shape = ShapeDiamond
		}
		token = strings.TrimSpace(rest[:pos])
		stereotyped = true
	}
	tag := takeTags(token)
	if tag.id == "" || hasSpace(tag.id) {
		return false
	}
	var label *string
	if stereotyped {
		id := tag.id
		label = &id
	}
	idx, ok := graph.nodeIndex(tag.id, label, shape)
	if !ok {
		return false
	}
	for _, cls := range tag.classes {
		graph.addClass(idx, cls)
	}
	return true
}

// trimDashes trims trailing '-' runes from s.
func trimDashes(s string) string {
	return strings.TrimRight(s, "-")
}

// parseTransition parses `A --> B: label` chains.
func parseTransition(st string, graph *Graph) bool {
	rest := st
	prev := -1
	for {
		split := splitOnce(rest, "-->")
		if split == nil {
			break
		}
		lhs, rhs := split[0], split[1]
		fromTok := takeTags(strings.TrimSpace(trimDashes(strings.TrimRightFunc(lhs, unicode.IsSpace))))
		var from int
		if prev != -1 {
			if fromTok.id != "" {
				return false
			}
			from = prev
		} else {
			if fromTok.id == "" {
				return false
			}
			f, ok := stateEndpoint(graph, fromTok.id, true)
			if !ok {
				return false
			}
			for _, cls := range fromTok.classes {
				graph.addClass(f, cls)
			}
			from = f
		}
		nextArrow := strings.Index(rhs, "-->")
		colon := splitColon(rhs)
		labelFirst := colon != nil && (nextArrow == -1 || len(colon.head) < nextArrow)
		var toPart string
		switch {
		case labelFirst:
			toPart = colon.head
		case nextArrow == -1:
			toPart = rhs
		default:
			toPart = rhs[:nextArrow]
		}
		var label string
		if labelFirst {
			label = strings.TrimSpace(colon.tail)
		}
		tail := ""
		if !labelFirst && nextArrow != -1 {
			tail = rhs[nextArrow:]
		}
		cleaned := strings.TrimLeftFunc(toPart, unicode.IsSpace)
		cleaned = strings.TrimLeft(cleaned, ">")
		cleaned = strings.TrimRightFunc(cleaned, unicode.IsSpace)
		cleaned = trimDashes(cleaned)
		cleaned = strings.TrimSpace(cleaned)
		toTok := takeTags(cleaned)
		if toTok.id == "" {
			return false
		}
		to, ok := stateEndpoint(graph, toTok.id, false)
		if !ok {
			return false
		}
		for _, cls := range toTok.classes {
			graph.addClass(to, cls)
		}
		lbl := ""
		if labelFirst {
			if n := nonEmpty(decodeHTMLEntities(label)); n != nil {
				lbl = *n
			}
		}
		if !graph.pushEdge(Edge{From: from, To: to, Label: lbl, HeadTo: HeadArrow, HeadFrom: HeadNone, Line: LineSolid}) {
			return true
		}
		prev = to
		rest = tail
	}
	return true
}

// stateEndpoint resolves `[*]` per scope or a normal state id.
func stateEndpoint(graph *Graph, id string, isSource bool) (int, bool) {
	if id == "[*]" {
		scope := ""
		if graph.CurGroup != -1 {
			scope = fmt.Sprintf(" g%d", graph.CurGroup)
		}
		suffix := "end"
		if isSource {
			suffix = "start"
		}
		dot := "●"
		return graph.nodeIndex("[*]"+suffix+scope, &dot, ShapeRound)
	}
	return graph.nodeIndex(id, nil, ShapeRound)
}

// parseStateDesc parses `id: description` or a bare state name.
func parseStateDesc(st string, graph *Graph) bool {
	split := splitColon(st)
	base := st
	if split != nil {
		base = split.head
	}
	tag := takeTags(strings.TrimSpace(base))
	var idx int
	var ok bool
	if split != nil {
		desc := strings.TrimSpace(split.tail)
		if tag.id == "" || hasSpace(tag.id) || desc == "" {
			return false
		}
		prev, exists := graph.Index[tag.id]
		before := ""
		if exists {
			before = graph.Nodes[prev].Label
		}
		text := decodeHTMLEntities(desc)
		if exists && before != tag.id {
			text = before + " " + text
		}
		idx, ok = graph.nodeLabel(tag.id, text)
	} else {
		if tag.id == "" || hasSpace(tag.id) {
			return false
		}
		idx, ok = graph.nodeIndex(tag.id, nil, ShapeRound)
	}
	if !ok {
		return false
	}
	for _, cls := range tag.classes {
		graph.addClass(idx, cls)
	}
	return true
}

// EOF: "state.go"
