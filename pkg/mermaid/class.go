// File: "class.go"

package mermaid

import (
	"regexp"
	"strings"
	"unicode"
)

// classOp is one UML relation operator.
type classOp struct {
	// op is the operator text.
	op string

	// headFrom and headTo are the endpoint decorations.
	headFrom Head

	// headTo is the target decoration.
	headTo Head

	// line is the stroke style.
	line LineKind
}

// classOps are the class relation operators, longest-first.
var classOps = []classOp{
	{"<|--", HeadTriangle, HeadNone, LineSolid},
	{"--|>", HeadNone, HeadTriangle, LineSolid},
	{"<|..", HeadTriangle, HeadNone, LineDotted},
	{"..|>", HeadNone, HeadTriangle, LineDotted},
	{"*--", HeadDiamondFill, HeadNone, LineSolid},
	{"--*", HeadNone, HeadDiamondFill, LineSolid},
	{"o--", HeadDiamondOpen, HeadNone, LineSolid},
	{"--o", HeadNone, HeadDiamondOpen, LineSolid},
	{"<--", HeadArrow, HeadNone, LineSolid},
	{"-->", HeadNone, HeadArrow, LineSolid},
	{"<..", HeadArrow, HeadNone, LineDotted},
	{"..>", HeadNone, HeadArrow, LineDotted},
	{"--", HeadNone, HeadNone, LineSolid},
	{"..", HeadNone, HeadNone, LineDotted},
}

// classLabelRe matches `class ID["Label"]`.
var classLabelRe = regexp.MustCompile(`^(\S+?)\[(.+)](:::\S+)?$`)

// parseClass parses a classDiagram/classDiagram-v2 source.
func parseClass(src string) *Graph {
	statements := statementsOf(src)
	kind := headerKind(statements)
	if kind != "classdiagram" && kind != "classdiagram-v2" {
		return nil
	}
	graph := newGraph(DirDown)
	declare := func(token string) (int, bool) {
		tag := takeTags(token)
		idx, ok := graph.nodeIndex(tag.id, nil, ShapeRect)
		if ok {
			if graph.Nodes[idx].Sections == nil {
				graph.Nodes[idx].Sections = [][]string{{displayGenerics(tag.id)}, {}, {}}
			}
			for _, cls := range tag.classes {
				graph.addClass(idx, cls)
			}
		}
		return idx, ok
	}
	curClass := -1
	skipClass := false
	var classAssignments []classAssignment
	var hrefs []hrefTarget

	for _, st := range statements[1:] {
		if curClass != -1 || skipClass {
			if st == "}" {
				curClass = -1
				skipClass = false
			} else if !skipClass {
				pushMember(&graph.Nodes[curClass], st)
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
			continue
		case first == "classdef":
			if def := parseClassDef(st[len(firstWord(st)):]); def != nil {
				for _, name := range def.names {
					graph.ClassDefs[name] = def.props
				}
			}
			continue
		case first == "note" || first == "callback" || first == "style" || first == "namespace" || first == "}":
			continue
		case first == "link" || first == "click":
			if target := parseHref(st[len(firstWord(st)):]); target != nil {
				hrefs = append(hrefs, *target)
			}
			continue
		case first == "cssclass":
			body := strings.ReplaceAll(st[len(firstWord(st)):], `"`, "")
			if assign := parseClassAssign(body); assign != nil {
				classAssignments = append(classAssignments, *assign)
			} else {
				graph.drop(st)
			}
			continue
		case first == "class":
			rest := strings.TrimSpace(st[len("class"):])
			open := strings.HasSuffix(rest, "{")
			name := rest
			if open {
				name = strings.TrimSpace(rest[:len(rest)-1])
			}
			var label *string
			if m := classLabelRe.FindStringSubmatch(name); m != nil {
				name = m[1] + m[3]
				label = nonEmpty(cleanLabel(m[2]))
			}
			if !open && hasSpace(name) {
				if assign := parseClassAssign(name); assign != nil {
					classAssignments = append(classAssignments, *assign)
				} else {
					graph.drop(st)
				}
			} else if name == "" || hasSpace(name) {
				graph.drop(st)
				if open {
					skipClass = true
				}
			} else {
				idx, ok := declare(name)
				if ok && label != nil {
					node := &graph.Nodes[idx]
					node.Label = *label
					if len(node.Sections) > 0 && len(node.Sections[0]) > 0 {
						node.Sections[0][len(node.Sections[0])-1] = *label
					}
				}
				if open {
					if ok {
						curClass = idx
					} else {
						skipClass = true
					}
				}
			}
		case strings.HasPrefix(st, "<<"):
			split := splitOnce(st[2:], ">>")
			name := ""
			if split != nil {
				name = strings.TrimSpace(split[1])
			}
			if split == nil || name == "" || hasSpace(name) {
				graph.drop(st)
			} else {
				if idx, ok := declare(name); ok {
					setAnnotation(&graph.Nodes[idx], strings.TrimSpace(split[0]))
				}
			}
		default:
			if rel := parseClassRelation(st); rel != nil {
				f, okf := declare(rel.from)
				if okf {
					if t, okt := declare(rel.to); okt {
						graph.pushEdge(Edge{
							From: f, To: t, Label: rel.label,
							CardFrom: rel.cardFrom, CardTo: rel.cardTo,
							HeadTo: rel.headTo, HeadFrom: rel.headFrom, Line: rel.line,
						})
					}
				}
			} else {
				member := splitColon(st)
				id := ""
				text := ""
				if member != nil {
					id = strings.TrimSpace(member.head)
					text = strings.TrimSpace(member.tail)
				}
				if member == nil || id == "" || hasSpace(id) || text == "" {
					graph.drop(st)
				} else {
					if idx, ok := declare(id); ok {
						pushMember(&graph.Nodes[idx], text)
					}
				}
			}
		}
		if graph.Truncated != "" {
			graph.Warnings = append(graph.Warnings, "diagram truncated: "+graph.Truncated)
			break
		}
	}
	graph.applyClasses(classAssignments)
	graph.applyHrefs(hrefs)
	if len(graph.Nodes) == 0 {
		return nil
	}
	return graph
}

// setAnnotation rewrites the title compartment as `«annotation»` over name.
func setAnnotation(node *Node, annotation string) {
	if node.Sections == nil {
		node.Sections = [][]string{{}, {}, {}}
	}
	for len(node.Sections) < 3 {
		node.Sections = append(node.Sections, nil)
	}
	node.Sections[0] = []string{"«" + annotation + "»", displayGenerics(node.Label)}
}

// pushMember adds a member to the attribute or method compartment.
func pushMember(node *Node, raw string) {
	if node.Sections == nil {
		node.Sections = [][]string{{}, {}, {}}
	}
	for len(node.Sections) < 3 {
		node.Sections = append(node.Sections, nil)
	}
	sections := node.Sections
	if strings.HasPrefix(raw, "<<") {
		if split := splitOnce(raw[2:], ">>"); split != nil {
			setAnnotation(node, strings.TrimSpace(split[0]))
		}
		return
	}
	member := decodeHTMLEntities(displayGenerics(strings.TrimSpace(raw)))
	idx := 1
	if strings.Contains(member, "(") {
		idx = 2
	}
	list := &sections[idx]
	if len(*list) < MAX_MEMBERS {
		*list = append(*list, member)
	} else if len(*list) == MAX_MEMBERS {
		*list = append(*list, "…")
	}
}

// classRelation is a parsed UML relation statement.
type classRelation struct {
	// from and to are the endpoint class ids.
	from string

	// to is the target class id.
	to string

	// headFrom and headTo are the endpoint decorations.
	headFrom Head

	// headTo is the target decoration.
	headTo Head

	// line is the stroke style.
	line LineKind

	// label is the relation label, or "".
	label string

	// cardFrom and cardTo are the endpoint cardinalities, or "".
	cardFrom string

	// cardTo is the target cardinality.
	cardTo string
}

// parseClassRelation parses a relation statement.
func parseClassRelation(st string) *classRelation {
	chars := []rune(st)
	quoted := quoteMask(chars)
	pos := -1
	var found classOp
	opLen := 0
outer:
	for p := 0; p < len(chars); p++ {
		if quoted[p] {
			continue
		}
		for _, c := range classOps {
			if !runesHavePrefix(chars, p, c.op) {
				continue
			}
			if strings.HasPrefix(c.op, "o") && p > 0 && isIDChar(chars[p-1]) {
				continue
			}
			after := flowChar(chars, p+len([]rune(c.op)))
			if strings.HasSuffix(c.op, "o") && after != 0 && isIDChar(after) {
				continue
			}
			pos = p
			found = c
			opLen = len([]rune(c.op))
			break outer
		}
	}
	if pos == -1 {
		return nil
	}
	lhsRaw := strings.TrimSpace(string(chars[:pos]))
	rhsRaw := strings.TrimSpace(string(chars[pos+opLen:]))
	lhs, cardFrom := stripCardinalitySuffix(lhsRaw)
	rhs, cardTo := stripCardinalityPrefix(rhsRaw)
	split := splitColon(rhs)
	toID := rhs
	label := ""
	if split != nil {
		toID = strings.TrimSpace(split.head)
		if n := nonEmpty(decodeHTMLEntities(strings.TrimSpace(split.tail))); n != nil {
			label = *n
		}
	}
	if lhs == "" || toID == "" || hasSpace(lhs) || hasSpace(toID) {
		return nil
	}
	return &classRelation{
		from: lhs, to: toID, headFrom: found.headFrom, headTo: found.headTo,
		line: found.line, label: label, cardFrom: cardFrom, cardTo: cardTo,
	}
}

// stripCardinalitySuffix strips `"card"` trailing the left-hand name.
func stripCardinalitySuffix(s string) (string, string) {
	t := strings.TrimRightFunc(s, unicode.IsSpace)
	if strings.HasSuffix(t, `"`) {
		rest := t[:len(t)-1]
		if q := strings.LastIndex(rest, `"`); q != -1 {
			return strings.TrimRightFunc(rest[:q], unicode.IsSpace), rest[q+1:]
		}
	}
	return t, ""
}

// stripCardinalityPrefix strips `"card"` leading the right-hand name.
func stripCardinalityPrefix(s string) (string, string) {
	t := strings.TrimLeftFunc(s, unicode.IsSpace)
	if strings.HasPrefix(t, `"`) {
		rest := t[1:]
		if q := strings.Index(rest, `"`); q != -1 {
			return strings.TrimLeftFunc(rest[q+1:], unicode.IsSpace), rest[:q]
		}
	}
	return t, ""
}

// EOF: "class.go"
