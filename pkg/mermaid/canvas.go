// File: "canvas.go"

package mermaid

import "strings"

// CONT is the sentinel occupying the trailing column of a wide glyph.
const CONT = "\x00"

// Connection direction bits, combined into a box-drawing glyph by maskChar.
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

// Line styles tracked per cell.
const (
	// STY_DOT marks a dotted stroke.
	STY_DOT uint8 = 1

	// STY_THICK marks a thick stroke.
	STY_THICK uint8 = 2

	// STY_SOLID marks a solid stroke.
	STY_SOLID uint8 = 4
)

// Role is the semantic role of a run of cells.
type Role string

// Semantic roles assigned by the renderers.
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

// roleCode is the compact internal cell role.
type roleCode uint8

// Internal cell role codes.
const (
	rcNone roleCode = iota
	rcBorder
	rcText
	rcEdge
	rcEdgeLabel
	rcTitle
)

// toRole converts an internal role code to its public Role.
func (c roleCode) toRole() Role {
	switch c {
	case rcBorder:
		return RoleBorder
	case rcText:
		return RoleText
	case rcEdge:
		return RoleEdge
	case rcEdgeLabel:
		return RoleEdgeLabel
	case rcTitle:
		return RoleTitle
	default:
		return RoleNone
	}
}

// Span is a run of adjacent cells sharing one role and set of classes.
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

// Canvas is a grid of cells with accumulated edge direction bits.
type Canvas struct {
	// w and h are the canvas dimensions in cells.
	w int

	// h is the canvas height in cells.
	h int

	// ch holds the cell text (a cluster or CONT).
	ch []string

	// role holds each cell's semantic role.
	role []roleCode

	// tag holds each cell's space-joined author classes.
	tag []string

	// href holds each cell's link target.
	href []string

	// mask accumulates direction bits.
	mask []uint8

	// style accumulates line style bits.
	style []uint8

	// occupied marks cells claimed by a box.
	occupied []uint8

	// curStyle is the style stamped on painted cells.
	curStyle uint8

	// curTag and curHref are stamped on cells painted while set.
	curTag string

	// curHref is the current link target stamp.
	curHref string
}

// newCanvas allocates an empty canvas.
func newCanvas(w, h int) *Canvas {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	n := w * h
	c := &Canvas{
		w:        w,
		h:        h,
		ch:       make([]string, n),
		role:     make([]roleCode, n),
		tag:      make([]string, n),
		href:     make([]string, n),
		mask:     make([]uint8, n),
		style:    make([]uint8, n),
		occupied: make([]uint8, n),
		curStyle: STY_SOLID,
	}
	for i := range c.ch {
		c.ch[i] = " "
	}
	return c
}

// idx returns the cell index of (x, y).
func (c *Canvas) idx(x, y int) int {
	return y*c.w + x
}

// set paints c into the cell at (x, y).
func (c *Canvas) set(x, y int, text string, role roleCode) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	i := c.idx(x, y)
	if text == "\t" {
		text = " "
	}
	c.ch[i] = text
	c.role[i] = role
	if c.curTag != "" {
		c.tag[i] = c.curTag
	}
	if c.curHref != "" {
		c.href[i] = c.curHref
	}
}

// addBits accumulates direction bits on a free cell.
func (c *Canvas) addBits(x, y int, bits uint8, role roleCode) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	i := c.idx(x, y)
	if c.occupied[i] != 0 {
		return
	}
	c.mask[i] |= bits
	c.style[i] |= c.curStyle
	if c.role[i] != rcBorder {
		c.role[i] = role
	}
	if c.curTag != "" {
		c.tag[i] = c.curTag
	}
	if c.curHref != "" {
		c.href[i] = c.curHref
	}
}

// blit stamps a finished sub-canvas at an offset.
func (c *Canvas) blit(sub *Canvas, ox, oy int) {
	if sub == nil {
		return
	}
	for sy := 0; sy < sub.h; sy++ {
		for sx := 0; sx < sub.w; sx++ {
			x := ox + sx
			y := oy + sy
			if x < 0 || y < 0 || x >= c.w || y >= c.h {
				continue
			}
			si := sub.idx(sx, sy)
			di := c.idx(x, y)
			c.ch[di] = sub.ch[si]
			c.role[di] = sub.role[si]
			c.tag[di] = sub.tag[si]
			c.href[di] = sub.href[si]
			c.style[di] = sub.style[si]
			c.occupied[di] = 1
		}
	}
}

// junction adds direction bits even to an occupied cell.
func (c *Canvas) junction(x, y int, bits uint8) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	i := c.idx(x, y)
	c.mask[i] |= bits
	if c.role[i] != rcBorder {
		c.role[i] = rcEdge
	}
}

// segV adds a vertical segment between y0 and y1 inclusive.
func (c *Canvas) segV(x, y0, y1 int) {
	a, b := y0, y1
	if b < a {
		a, b = b, a
	}
	for y := a; y <= b; y++ {
		var bits uint8
		if y > a {
			bits |= U
		}
		if y < b {
			bits |= D
		}
		c.addBits(x, y, bits, rcEdge)
	}
}

// segH adds a horizontal segment between x0 and x1 inclusive.
func (c *Canvas) segH(y, x0, x1 int) {
	a, b := x0, x1
	if b < a {
		a, b = b, a
	}
	for x := a; x <= b; x++ {
		var bits uint8
		if x > a {
			bits |= L
		}
		if x < b {
			bits |= R
		}
		c.addBits(x, y, bits, rcEdge)
	}
}

// finalizeMask resolves accumulated direction bits into glyphs.
func (c *Canvas) finalizeMask() {
	for i := range c.ch {
		if c.mask[i] == 0 {
			continue
		}
		if c.ch[i] == " " {
			glyph := maskChar(c.mask[i])
			switch c.style[i] {
			case STY_DOT:
				glyph = dottedChar(glyph)
			case STY_THICK:
				glyph = thickChar(glyph)
			}
			c.ch[i] = glyph
		} else if c.ch[i] == "═" || c.ch[i] == "║" {
			c.ch[i] = doubleTee(c.ch[i], c.mask[i])
		}
	}
}

// flipVertical mirrors the canvas top-to-bottom for `BT`.
func (c *Canvas) flipVertical() {
	for y := 0; y < c.h/2; y++ {
		y2 := c.h - 1 - y
		for x := 0; x < c.w; x++ {
			i := c.idx(x, y)
			j := c.idx(x, y2)
			c.ch[i], c.ch[j] = c.ch[j], c.ch[i]
			c.role[i], c.role[j] = c.role[j], c.role[i]
			c.tag[i], c.tag[j] = c.tag[j], c.tag[i]
			c.href[i], c.href[j] = c.href[j], c.href[i]
		}
	}
	for i := range c.ch {
		if !textRole(c.role[i]) {
			c.ch[i] = flipGlyphV(c.ch[i])
		}
	}
}

// flipHorizontal mirrors the canvas left-to-right for `RL`.
func (c *Canvas) flipHorizontal() {
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w/2; x++ {
			x2 := c.w - 1 - x
			i := c.idx(x, y)
			j := c.idx(x2, y)
			c.ch[i], c.ch[j] = c.ch[j], c.ch[i]
			c.role[i], c.role[j] = c.role[j], c.role[i]
			c.tag[i], c.tag[j] = c.tag[j], c.tag[i]
			c.href[i], c.href[j] = c.href[j], c.href[i]
		}
	}
	for i := range c.ch {
		if !textRole(c.role[i]) {
			c.ch[i] = flipGlyphH(c.ch[i])
		}
	}
	for y := 0; y < c.h; y++ {
		x := 0
		for x < c.w {
			role := c.role[c.idx(x, y)]
			if role == rcText || role == rcEdgeLabel {
				start := c.idx(x, y)
				for x < c.w && c.role[c.idx(x, y)] == role {
					x++
				}
				end := c.idx(x-1, y) + 1
				reverseSlice(c.ch, start, end)
			} else {
				x++
			}
		}
	}
}

// reverseSlice reverses arr[start:end] in place.
func reverseSlice(arr []string, start, end int) {
	for i, j := start, end-1; i < j; i, j = i+1, j-1 {
		arr[i], arr[j] = arr[j], arr[i]
	}
}

// canvasLines is the trimmed plain/styled output of a canvas.
type canvasLines struct {
	// plain is the right-trimmed display rows.
	plain []string

	// styled is the styled spans per row.
	styled [][]Span

	// width is the widest row in display columns.
	width int
}

// toLines groups each row into spans of one role and tag, dropping
// continuation cells.
func (c *Canvas) toLines() canvasLines {
	var plain []string
	var styled [][]Span
	width := 0
	for y := 0; y < c.h; y++ {
		last := 0
		for x := c.w - 1; x >= 0; x-- {
			if c.ch[c.idx(x, y)] != " " {
				last = x + 1
				break
			}
		}
		if last > width {
			width = last
		}
		spans := []Span{}
		push := func(text string, r roleCode, tag, href string) {
			if text == "" {
				return
			}
			span := Span{Text: text, Role: r.toRole()}
			if tag != "" {
				span.Classes = strings.Split(tag, " ")
			}
			if href != "" {
				span.Href = href
			}
			spans = append(spans, span)
		}
		var plainRow strings.Builder
		var run strings.Builder
		runRole := rcNone
		runTag := ""
		runHref := ""
		for x := 0; x < last; x++ {
			i := c.idx(x, y)
			cell := c.ch[i]
			if cell == CONT {
				continue
			}
			plainRow.WriteString(cell)
			if (c.role[i] != runRole || c.tag[i] != runTag || c.href[i] != runHref) && run.Len() > 0 {
				push(run.String(), runRole, runTag, runHref)
				run.Reset()
			}
			runRole = c.role[i]
			runTag = c.tag[i]
			runHref = c.href[i]
			run.WriteString(cell)
		}
		push(run.String(), runRole, runTag, runHref)
		styled = append(styled, spans)
		plain = append(plain, strings.TrimRight(plainRow.String(), " "))
	}
	first := 0
	for first < len(plain) && plain[first] == "" {
		first++
	}
	end := len(plain)
	for end > first && plain[end-1] == "" {
		end--
	}
	return canvasLines{plain: plain[first:end], styled: styled[first:end], width: width}
}

// drawText paints text at (x, y), one cluster per cell.
func drawText(canvas *Canvas, text string, x, y int, role roleCode) {
	cur := x
	for _, cl := range measured(text) {
		if cl.width == 0 {
			continue
		}
		canvas.set(cur, y, cl.text, role)
		for k := 1; k < cl.width; k++ {
			canvas.set(cur+k, y, CONT, role)
		}
		cur += cl.width
	}
}

// drawTextOverEdges paints text at (x, y), clearing edge bits underneath.
func drawTextOverEdges(canvas *Canvas, text string, x, y int, role roleCode) {
	cur := x
	for _, cl := range measured(text) {
		if cl.width == 0 {
			continue
		}
		for k := 0; k < cl.width; k++ {
			cx := cur + k
			if cx >= 0 && y >= 0 && cx < canvas.w && y < canvas.h {
				canvas.mask[canvas.idx(cx, y)] = 0
			}
			if k == 0 {
				canvas.set(cx, y, cl.text, role)
			} else {
				canvas.set(cx, y, CONT, role)
			}
		}
		cur += cl.width
	}
}

// maskChar resolves direction bits into a box-drawing glyph.
func maskChar(mask uint8) string {
	switch mask {
	case 0:
		return " "
	case U, D, U | D:
		return "│"
	case L, R, L | R:
		return "─"
	case D | R:
		return "┌"
	case D | L:
		return "┐"
	case U | R:
		return "└"
	case U | L:
		return "┘"
	case U | D | R:
		return "├"
	case U | D | L:
		return "┤"
	case D | L | R:
		return "┬"
	case U | L | R:
		return "┴"
	default:
		return "┼"
	}
}

// doubleTee resolves an edge teeing into a double-line border.
func doubleTee(c string, mask uint8) string {
	if c == "═" {
		if mask&U != 0 && mask&D != 0 {
			return "╪"
		}
		if mask&D != 0 {
			return "╤"
		}
		if mask&U != 0 {
			return "╧"
		}
	} else {
		if mask&L != 0 && mask&R != 0 {
			return "╫"
		}
		if mask&R != 0 {
			return "╟"
		}
		if mask&L != 0 {
			return "╢"
		}
	}
	return c
}

// dottedGlyphs maps glyphs to their dotted variants.
var dottedGlyphs = map[string]string{"─": "╌", "│": "╎"}

// thickGlyphs maps glyphs to their thick variants.
var thickGlyphs = map[string]string{
	"─": "━", "│": "┃", "┌": "┏", "┐": "┓", "└": "┗", "┘": "┛",
	"├": "┣", "┤": "┫", "┬": "┳", "┴": "┻", "┼": "╋",
}

// flipVGlyphs maps box glyphs to their vertical mirror.
var flipVGlyphs = map[string]string{
	"╔": "╚", "╚": "╔", "╗": "╝", "╝": "╗", "╤": "╧", "╧": "╤",
	"┌": "└", "└": "┌", "┐": "┘", "┘": "┐", "┏": "┗", "┗": "┏",
	"┓": "┛", "┛": "┓", "╭": "╰", "╰": "╭", "╮": "╯", "╯": "╮",
	"┬": "┴", "┴": "┬", "┳": "┻", "┻": "┳", "▼": "▲", "▲": "▼",
	"▽": "△", "△": "▽",
}

// flipHGlyphs maps box glyphs to their horizontal mirror.
var flipHGlyphs = map[string]string{
	"╔": "╗", "╗": "╔", "╚": "╝", "╝": "╚", "╟": "╢", "╢": "╟",
	"┌": "┐", "┐": "┌", "└": "┘", "┘": "└", "┏": "┓", "┓": "┏",
	"┗": "┛", "┛": "┗", "╭": "╮", "╮": "╭", "╰": "╯", "╯": "╰",
	"├": "┤", "┤": "├", "┣": "┫", "┫": "┣", "▶": "◄", "◄": "▶",
	"▷": "◁", "◁": "▷",
}

// dottedChar returns the dotted variant of c when one exists.
func dottedChar(c string) string {
	if v, ok := dottedGlyphs[c]; ok {
		return v
	}
	return c
}

// thickChar returns the thick variant of c when one exists.
func thickChar(c string) string {
	if v, ok := thickGlyphs[c]; ok {
		return v
	}
	return c
}

// flipGlyphV mirrors a glyph vertically.
func flipGlyphV(c string) string {
	if v, ok := flipVGlyphs[c]; ok {
		return v
	}
	return c
}

// flipGlyphH mirrors a glyph horizontally.
func flipGlyphH(c string) string {
	if v, ok := flipHGlyphs[c]; ok {
		return v
	}
	return c
}

// textRole reports whether a role holds user-authored text.
func textRole(r roleCode) bool {
	return r == rcText || r == rcEdgeLabel || r == rcTitle
}

// EOF: "canvas.go"
