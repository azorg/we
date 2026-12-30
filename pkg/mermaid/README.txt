package mermaid // import "github.com/azorg/we/pkg/mermaid"

Package mermaid renders Mermaid diagram source as terminal-friendly Unicode
box-drawing art.

The package is a Go port of lovely-mermaid 1.10.0 (the TypeScript renderer
shipped with pi 1.10.0, Apache License 2.0). It supports nine diagram families —
flowchart/graph (including subgraphs), sequence, class, state, ER, pie, mindmap,
timeline and gitGraph — plus the shared statement layer, canvas, labels,
source box, class styles and ANSI theme. Cell geometry uses the shared textwidth
package.

Render is best-effort in every grammar: an unreadable statement is dropped and
recorded in Art.Warnings, and a diagram over a size cap renders its prefix.
Unsupported or empty input, oversized input and over-wide output report ok=false
so callers fall back to the raw source; a horizontal graph-family diagram (LR/RL
flowchart/graph, state, class, ER) that exceeds Options.Width is first re-laid
out vertically (TD) and only falls back when the vertical art still does not
fit.

Provenance and license attribution: lovely-mermaid 1.10.0 (0.3.3), Apache
License 2.0, Copyright 2023-2026 SpaceXAI, Copyright 2026 Alexey Zaytsev (see
the upstream LICENSE); the port keeps the upstream module layout, parsing rules,
layout geometry and output text, and adds Go idioms and bounded input/output
limits.

CONSTANTS

const (
	// U is the up direction bit.
	U uint8 = 1

	// D is the down direction bit.
	D uint8 = 2

	// L is the left direction bit.
	L uint8 = 4

	// R is the right direction bit.
	R uint8 = 8
)
    Connection direction bits, combined into a box-drawing glyph by maskChar.

const (
	// STY_DOT marks a dotted stroke.
	STY_DOT uint8 = 1

	// STY_THICK marks a thick stroke.
	STY_THICK uint8 = 2

	// STY_SOLID marks a solid stroke.
	STY_SOLID uint8 = 4
)
    Line styles tracked per cell.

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
    Layout caps that keep a diagram bounded.

const (
	// WRAP_WIDTH is the maximum display columns of a node label line.
	WRAP_WIDTH = 24

	// MAX_LINES is the maximum number of lines a node label wraps to.
	MAX_LINES = 4

	// MAX_LABEL is the maximum display columns of an edge label.
	MAX_LABEL = 28
)
    Label wrapping and truncation limits shared by every diagram family.

const (
	// PAD is the padding between a box border and its text.
	PAD = 1

	// GAP_X is the minimum horizontal gap between boxes.
	GAP_X = 3

	// GAP_Y is the minimum vertical gap between boxes.
	GAP_Y = 2

	// MAX_CANVAS_CELLS refuses allocation above this many cells.
	MAX_CANVAS_CELLS = 1 << 21
)
    Layout spacing and size limits.

const BAR_W = 20
    BAR_W is the full-scale bar width in columns.

const CONT = "\x00"
    CONT is the sentinel occupying the trailing column of a wide glyph.

const MAX_SEQ_OP = 4
    MAX_SEQ_OP is the longest sequence operator length.

const SEQ_GAP = 5
    SEQ_GAP is the minimum columns between adjacent lifelines.


VARIABLES

var DEFAULT_THEME = AnsiTheme{
	RoleBorder:    "2",
	RoleEdge:      "36",
	RoleEdgeLabel: "2;36",
	RoleTitle:     "1",
}
    DEFAULT_THEME is the dim-frame, plain-label, cyan-connector theme.


FUNCTIONS

func DiagramKind(src string) (string, bool)
    DiagramKind returns the diagram kind declared by src's header.

func ToAnsi(art Art, theme AnsiTheme) []string
    ToAnsi renders art to ANSI-colored lines using the given role theme and the
    art's class definitions.


TYPES

type AnsiTheme map[Role]string
    AnsiTheme maps roles to SGR parameter strings; a missing role is unstyled.

type Art struct {
	// Plain holds the display rows right-trimmed of trailing spaces.
	Plain []string

	// Styled holds the role spans of each row parallel to Plain.
	Styled [][]Span

	// Width is the display columns the widest row needs.
	Width int

	// Kind is the diagram family name, e.g. "flowchart" (empty for SourceBox).
	Kind string

	// Warnings lists dropped statements and cap truncations.
	Warnings []string

	// ClassDefs holds parsed `classDef` declarations per class name.
	ClassDefs map[string]map[string]string
}
    Art is one rendered diagram.

func Render(src string, opts Options) (Art, bool)
    Render converts Mermaid diagram source into Unicode art. It returns ok=false
    for empty input, an unsupported diagram type, a source in which nothing
    parsed, input or output over the package bounds, or (with Options.Width
    > 0) an art wider than Width after an automatic vertical re-layout of an
    over-wide horizontal graph-family diagram.

func SourceBox(src string, maxWidth int) Art
    SourceBox frames src in a titled box, hard-wrapping to maxWidth columns
    (maxWidth <= 0 leaves lines unwrapped). The result may still exceed maxWidth
    due to the title; check Art.Width.

type Canvas struct {
	// Has unexported fields.
}
    Canvas is a grid of cells with accumulated edge direction bits.

type ClassStyle struct {
	// Fill is the box background color as #rrggbb.
	Fill string

	// Stroke is the border color as #rrggbb.
	Stroke string

	// Color is the text color as #rrggbb.
	Color string

	// Bold requests bold text.
	Bold bool
}
    ClassStyle is the terminal-expressible subset of a classDef.

type Dir string
    Dir is a diagram flow direction.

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
    Flow directions.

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
    Edge is one diagram edge.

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
    Graph is the shared diagram model for flowchart, state, class and ER.

type Group struct {
	// ID is the group identifier.
	ID string

	// Label is the group title.
	Label string

	// Parent is the parent group index, or -1 for top level.
	Parent int
}
    Group is a subgraph or composite state region.

type Head string
    Head is a decoration at one end of an edge.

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
    Edge head decorations.

type LineKind string
    LineKind is an edge stroke style.

const (
	// LineSolid is a solid line.
	LineSolid LineKind = "solid"

	// LineDotted is a dotted line.
	LineDotted LineKind = "dotted"

	// LineThick is a thick line.
	LineThick LineKind = "thick"
)
    Edge stroke styles.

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
    Node is one diagram node.

type Options struct {
	// Width, when positive, is the available display width in cells: a
	// rendered diagram wider than Width first retries horizontal graph-family
	// layouts (LR/RL) in a vertical (TD) layout; if the result still does not
	// fit, it reports ok=false so callers fall back to the raw source. Zero
	// disables the width check.
	Width int
}
    Options configures one Render call.

type Role string
    Role is the semantic role of a run of cells.

const (
	// RoleBorder is a box outline or frame rule.
	RoleBorder Role = "border"

	// RoleText is a node or label run.
	RoleText Role = "text"

	// RoleEdge is connector lines and arrowheads.
	RoleEdge Role = "edge"

	// RoleEdgeLabel is text sitting on an edge.
	RoleEdgeLabel Role = "edgeLabel"

	// RoleTitle is a diagram title or source-box header.
	RoleTitle Role = "title"

	// RoleNone is blank filler.
	RoleNone Role = "none"
)
    Semantic roles assigned by the renderers.

type Sequence struct {
	// Labels are participant names in declaration order.
	Labels []string

	// Index maps participant ids to indices.
	Index map[string]int

	// Items are the messages, notes and dividers in order.
	Items []seqItem

	// Activations are the lifeline hot spans.
	Activations []activation

	// Truncated names the cap that stopped parsing, or "".
	Truncated string

	// Warnings lists dropped statements and truncations.
	Warnings []string
}
    Sequence is the parsed sequence diagram model.

type Shape string
    Shape is a node box silhouette.

const (
	// ShapeRect is a rectangular box.
	ShapeRect Shape = "rect"

	// ShapeRound is a rounded box.
	ShapeRound Shape = "round"

	// ShapeDiamond is a double-line box.
	ShapeDiamond Shape = "diamond"
)
    Node box shapes.

type Span struct {
	// Text is the span text.
	Text string

	// Role is the semantic role of the cells.
	Role Role

	// Classes are author-assigned class names of the node, if any.
	Classes []string

	// Href is the node's link target, if any.
	Href string
}
    Span is a run of adjacent cells sharing one role and set of classes.

