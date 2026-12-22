// File: "er.go"

package mermaid

import "strings"

// erOp is a parsed crow's-foot operator.
type erOp struct {
	// cardL and cardR are the endpoint cardinality labels.
	cardL string

	// cardR is the target cardinality label.
	cardR string

	// line is the stroke style.
	line LineKind
}

// parseEr parses an erDiagram source.
func parseEr(src string) *Graph {
	statements := statementsOf(src)
	if headerKind(statements) != "erdiagram" {
		return nil
	}
	graph := newGraph(DirDown)
	curEntity := -1
	skipEntity := false
	for _, st := range statements[1:] {
		if curEntity != -1 || skipEntity {
			if st == "}" {
				curEntity = -1
				skipEntity = false
			} else if !skipEntity {
				pushErAttribute(&graph.Nodes[curEntity], st)
			}
			continue
		}
		rel, hasRel := splitErRelationship(st)
		if hasRel {
			tokens := erTokens(rel.rel)
			var op *erOp
			if len(tokens) == 3 {
				op = parseErOp(tokens[1])
			}
			var f, t int
			okf, okt := false, false
			if op != nil {
				f, okf = erEntity(graph, tokens[0])
				if okf {
					t, okt = erEntity(graph, tokens[2])
				}
			}
			if op == nil || !okf || !okt {
				graph.drop(st)
			} else {
				label := ""
				if rel.label != nil {
					label = cleanLabel(*rel.label)
				}
				lbl := ""
				if n := nonEmpty(label); n != nil {
					lbl = *n
				}
				graph.pushEdge(Edge{
					From: f, To: t, Label: lbl,
					CardFrom: op.cardL, CardTo: op.cardR,
					HeadTo: HeadNone, HeadFrom: HeadNone, Line: op.line,
				})
			}
		} else {
			open := strings.HasSuffix(st, "{")
			decl := st
			if open {
				decl = strings.TrimSpace(st[:len(st)-1])
			}
			if decl == "" || len(erTokens(decl)) != 1 {
				graph.drop(st)
				if open {
					skipEntity = true
				}
			} else {
				idx, ok := erEntity(graph, decl)
				if open {
					if ok {
						curEntity = idx
					} else {
						skipEntity = true
					}
				}
			}
		}
		if graph.Truncated != "" {
			graph.Warnings = append(graph.Warnings, "diagram truncated: "+graph.Truncated)
			break
		}
	}
	if len(graph.Nodes) == 0 {
		return nil
	}
	return graph
}

// erEntity resolves an entity token, keeping its title row fresh.
func erEntity(graph *Graph, token string) (int, bool) {
	open := -1
	if !strings.HasPrefix(token, `"`) {
		open = strings.Index(token, "[")
	}
	var idx int
	var ok bool
	if open != -1 {
		id := token[:open]
		if !strings.HasSuffix(token, "]") {
			graph.Warnings = append(graph.Warnings, `entity "`+id+`": alias is missing its closing `+"`"+`]`+"`")
		}
		raw := strings.TrimRight(token[open+1:], "]")
		label := cleanLabel(raw)
		if id == "" || label == "" {
			return -1, false
		}
		idx, ok = graph.nodeLabel(id, label)
	} else if strings.HasPrefix(token, `"`) {
		label := cleanLabel(token)
		if label == "" {
			return -1, false
		}
		idx, ok = graph.nodeIndex(token, &label, ShapeRect)
	} else {
		idx, ok = graph.nodeIndex(token, nil, ShapeRect)
	}
	if !ok {
		return -1, false
	}
	node := &graph.Nodes[idx]
	if len(node.Sections) < 2 {
		for len(node.Sections) < 2 {
			node.Sections = append(node.Sections, nil)
		}
	}
	node.Sections[0] = []string{displayGenerics(node.Label)}
	return idx, true
}

// erTokens splits whitespace-delimited tokens keeping quoted spans whole.
func erTokens(s string) []string {
	var out []string
	var cur strings.Builder
	inQuotes := false
	for _, c := range s {
		if c == '"' {
			inQuotes = !inQuotes
			cur.WriteRune(c)
		} else if !inQuotes && (c == ' ' || c == '\t' || c == '\n' || c == '\r') {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		} else {
			cur.WriteRune(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// erRelationship is the split relationship clause.
type erRelationship struct {
	// rel is the relation text before any label colon.
	rel string

	// label is the label text, nil when no colon was present.
	label *string
}

// splitErRelationship splits `A ||--o{ B : label` when it contains an operator.
func splitErRelationship(st string) (erRelationship, bool) {
	split := splitOnce(st, ":")
	rel := st
	var label *string
	if split != nil {
		rel = split[0]
		l := strings.TrimSpace(split[1])
		label = &l
	}
	for _, t := range erTokens(rel) {
		if parseErOp(t) != nil {
			return erRelationship{rel: rel, label: label}, true
		}
	}
	return erRelationship{}, false
}

// isASCII reports whether s is pure ASCII.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > 0x7f {
			return false
		}
	}
	return true
}

// parseErOp parses a crow's-foot operator.
func parseErOp(tok string) *erOp {
	if len(tok) != 6 || !isASCII(tok) {
		return nil
	}
	mid := tok[2:4]
	var line LineKind
	switch mid {
	case "--":
		line = LineSolid
	case "..":
		line = LineDotted
	default:
		return nil
	}
	cardL, ok := erCard(tok[0:2])
	if !ok {
		return nil
	}
	cardR, ok := erCard(tok[4:6])
	if !ok {
		return nil
	}
	return &erOp{cardL: cardL, cardR: cardR, line: line}
}

// erCard maps a two-character cardinality glyph to its label.
func erCard(tok string) (string, bool) {
	switch tok {
	case "|o", "o|":
		return "0..1", true
	case "||":
		return "1", true
	case "}o", "o{":
		return "*", true
	case "}|", "|{":
		return "1..*", true
	default:
		return "", false
	}
}

// pushErAttribute adds an attribute row to an entity box.
func pushErAttribute(node *Node, raw string) {
	if len(node.Sections) < 2 {
		for len(node.Sections) < 2 {
			node.Sections = append(node.Sections, nil)
		}
	}
	attrs := &node.Sections[1]
	var parts []string
	for _, tok := range words(raw) {
		if strings.HasPrefix(tok, `"`) {
			break
		}
		parts = append(parts, tok)
	}
	if len(parts) == 0 {
		return
	}
	line := decodeHTMLEntities(strings.Join(parts, " "))
	if len(*attrs) < MAX_MEMBERS {
		*attrs = append(*attrs, line)
	} else if len(*attrs) == MAX_MEMBERS {
		*attrs = append(*attrs, "…")
	}
}

// EOF: "er.go"
