// File: "graph.go"

package mermaid

import (
	"fmt"
	"strings"
)

// Layout caps that keep a diagram bounded.
const (
	// MAX_NODES is the node cap per diagram.
	MAX_NODES = 128

	// MAX_EDGES is the edge/event/item cap per diagram.
	MAX_EDGES = 512

	// MAX_GROUPS is the subgraph/composite group cap.
	MAX_GROUPS = 24

	// MAX_GROUP_DEPTH is the maximum group nesting depth.
	MAX_GROUP_DEPTH = 6

	// MAX_MEMBERS is the class/ER member cap per compartment.
	MAX_MEMBERS = 8
)

// Shape is a node box silhouette.
type Shape string

// Node box shapes.
const (
	// ShapeRect is a rectangular box.
	ShapeRect Shape = "rect"

	// ShapeRound is a rounded box.
	ShapeRound Shape = "round"

	// ShapeDiamond is a double-line box.
	ShapeDiamond Shape = "diamond"
)

// Head is a decoration at one end of an edge.
type Head string

// Edge head decorations.
const (
	// HeadNone is a plain line end.
	HeadNone Head = "none"

	// HeadArrow is an arrowhead.
	HeadArrow Head = "arrow"

	// HeadCircle is a circle.
	HeadCircle Head = "circle"

	// HeadCross is a cross.
	HeadCross Head = "cross"

	// HeadTriangle is an hollow triangle.
	HeadTriangle Head = "triangle"

	// HeadDiamondFill is a filled diamond.
	HeadDiamondFill Head = "diamondFill"

	// HeadDiamondOpen is an open diamond.
	HeadDiamondOpen Head = "diamondOpen"
)

// LineKind is an edge stroke style.
type LineKind string

// Edge stroke styles.
const (
	// LineSolid is a solid line.
	LineSolid LineKind = "solid"

	// LineDotted is a dotted line.
	LineDotted LineKind = "dotted"

	// LineThick is a thick line.
	LineThick LineKind = "thick"
)

// Dir is a diagram flow direction.
type Dir string

// Flow directions.
const (
	// DirDown is top-to-bottom.
	DirDown Dir = "down"

	// DirUp is bottom-to-top.
	DirUp Dir = "up"

	// DirRight is left-to-right.
	DirRight Dir = "right"

	// DirLeft is right-to-left.
	DirLeft Dir = "left"
)

// Node is one diagram node.
type Node struct {
	// Label is the node text.
	Label string

	// Shape is the box silhouette.
	Shape Shape

	// Sections are pre-formatted compartment rows for class and ER boxes.
	Sections [][]string

	// Classes are author-assigned class names.
	Classes []string

	// Href is the click/link target URL.
	Href string
}

// Edge is one diagram edge.
type Edge struct {
	// From is the source node index.
	From int

	// To is the target node index.
	To int

	// Label is the edge label ("" means none).
	Label string

	// CardFrom is the source-end cardinality text.
	CardFrom string

	// CardTo is the target-end cardinality text.
	CardTo string

	// HeadTo is the decoration at the target end.
	HeadTo Head

	// HeadFrom is the decoration at the source end.
	HeadFrom Head

	// Line is the stroke style.
	Line LineKind
}

// Group is a subgraph or composite state region.
type Group struct {
	// ID is the group identifier.
	ID string

	// Label is the group title.
	Label string

	// Parent is the parent group index, or -1 for top level.
	Parent int
}

// Graph is the shared diagram model for flowchart, state, class and ER.
type Graph struct {
	// Nodes are the nodes in creation order.
	Nodes []Node

	// Edges are the edges in creation order.
	Edges []Edge

	// Index maps node ids to node indices.
	Index map[string]int

	// Groups are subgraphs/composite regions in creation order.
	Groups []Group

	// NodeGroup is the innermost group of each node, or -1.
	NodeGroup []int

	// CurGroup is the currently open group index, or -1.
	CurGroup int

	// Truncated names the cap that stopped the parse, or "".
	Truncated string

	// Warnings lists dropped source statements and truncations.
	Warnings []string

	// ClassDefs are parsed classDef declarations.
	ClassDefs map[string]map[string]string

	// Dir is the flow direction.
	Dir Dir
}

// newGraph returns an empty graph with the given flow direction.
func newGraph(dir Dir) *Graph {
	return &Graph{
		Index:     map[string]int{},
		CurGroup:  -1,
		ClassDefs: map[string]map[string]string{},
		Dir:       dir,
	}
}

// parseDir parses `LR`/`RL`/`BT`/`TB`; anything else is down.
func parseDir(token string) Dir {
	switch asciiUpper(token) {
	case "LR":
		return DirRight
	case "RL":
		return DirLeft
	case "BT":
		return DirUp
	default:
		return DirDown
	}
}

// nodeIndex returns the index of id, creating it when new. A later
// declaration carrying a label overwrites the placeholder label.
func (g *Graph) nodeIndex(id string, label *string, shape Shape) (int, bool) {
	if existing, ok := g.Index[id]; ok {
		if label != nil {
			g.Nodes[existing].Label = *label
			g.Nodes[existing].Shape = shape
		}
		return existing, true
	}
	if len(g.Nodes) >= MAX_NODES {
		if g.Truncated == "" {
			g.Truncated = fmt.Sprintf("node cap (%d) reached", MAX_NODES)
		}
		return -1, false
	}
	lbl := id
	if label != nil {
		lbl = *label
	}
	g.Index[id] = len(g.Nodes)
	g.Nodes = append(g.Nodes, Node{Label: lbl, Shape: shape})
	g.NodeGroup = append(g.NodeGroup, g.CurGroup)
	return len(g.Nodes) - 1, true
}

// nodeLabel sets a node's label without disturbing its shape, creating a
// rounded node when new.
func (g *Graph) nodeLabel(id, label string) (int, bool) {
	if existing, ok := g.Index[id]; ok {
		g.Nodes[existing].Label = label
		return existing, true
	}
	return g.nodeIndex(id, &label, ShapeRound)
}

// addClass attaches an author class name to a node, ignoring repeats.
func (g *Graph) addClass(idx int, name string) {
	if idx < 0 || idx >= len(g.Nodes) {
		return
	}
	for _, c := range g.Nodes[idx].Classes {
		if c == name {
			return
		}
	}
	g.Nodes[idx].Classes = append(g.Nodes[idx].Classes, name)
}

// applyClasses applies deferred class assignments; unknown ids are ignored.
func (g *Graph) applyClasses(assignments []classAssignment) {
	for _, a := range assignments {
		for _, id := range a.ids {
			idx, ok := g.Index[strings.TrimSpace(id)]
			if !ok {
				continue
			}
			for _, name := range a.names {
				if t := strings.TrimSpace(name); t != "" {
					g.addClass(idx, t)
				}
			}
		}
	}
}

// applyHrefs applies deferred link targets; the last one per id wins.
func (g *Graph) applyHrefs(hrefs []hrefTarget) {
	for _, h := range hrefs {
		if idx, ok := g.Index[strings.TrimSpace(h.id)]; ok {
			g.Nodes[idx].Href = h.url
		}
	}
}

// drop records an unreadable statement unless the parse was truncated.
func (g *Graph) drop(st string) {
	if g.Truncated == "" {
		g.Warnings = append(g.Warnings, fmt.Sprintf("dropped, unreadable statement: %q", st))
	}
}

// pushEdge appends an edge, or flags truncation at the edge cap.
func (g *Graph) pushEdge(e Edge) bool {
	if len(g.Edges) >= MAX_EDGES {
		if g.Truncated == "" {
			g.Truncated = fmt.Sprintf("edge cap (%d) reached", MAX_EDGES)
		}
		return false
	}
	g.Edges = append(g.Edges, e)
	return true
}

// EOF: "graph.go"
