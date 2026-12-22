// File: "layout.go"

package mermaid

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Layout spacing and size limits.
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

// sat is a saturating subtraction that never goes negative.
func sat(a, b int) int {
	if a-b < 0 {
		return 0
	}
	return a - b
}

// half returns floor(n/2), matching JavaScript Math.floor for negatives.
func half(n int) int {
	if n < 0 {
		return int(math.Floor(float64(n) / 2))
	}
	return n / 2
}

// jsRound rounds a float like JavaScript Math.round.
func jsRound(x float64) int {
	return int(math.Floor(x + 0.5))
}

// maxInt returns the larger of a and b.
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// minInt returns the smaller of a and b.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// absInt returns the absolute value of n.
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// placedNode is a node's placed box and centre.
type placedNode struct {
	// x, y are the top-left corner.
	x int

	// y is the top edge.
	y int

	// w, h are the box dimensions.
	w int

	// h is the box height.
	h int

	// cx, cy are the box centre coordinates.
	cx int

	// cy is the centre row.
	cy int

	// rank is the node's layout rank.
	rank int
}

// nodeSizes carries per-node dimensions into placement.
type nodeSizes struct {
	// boxW and boxH are the box dimensions.
	boxW []int

	// boxH is the box height per node.
	boxH []int

	// layW and layH are layout sizes including self-edge room.
	layW []int

	// layH is the layout height including self-edge loops.
	layH []int

	// extraH is extra rows below the box for self loops.
	extraH []int

	// selfLabelW is the width beside the box for a self-loop label.
	selfLabelW []int
}

// extraKind selects what a node box draws inside.
type extraKind int

// Node box content kinds.
const (
	// extraPlain draws plain wrapped label lines.
	extraPlain extraKind = iota

	// extraFrame draws a titled frame around a sub-canvas.
	extraFrame

	// extraCompartments draws class/ER compartment rows.
	extraCompartments
)

// nodeExtra is what to draw inside a node box.
type nodeExtra struct {
	// kind selects the content kind.
	kind extraKind

	// sub is the sub-canvas of a frame.
	sub *Canvas

	// sections are the compartment rows of a class/ER box.
	sections [][]string
}

// routePlan is the computed routing plan of a graph layout.
type routePlan struct {
	// canvasW and canvasH are the final canvas dimensions.
	canvasW int

	// canvasH is the canvas height.
	canvasH int

	// bandEnd is the coordinate past each rank's boxes.
	bandEnd []int

	// rankStart is where each rank's boxes begin.
	rankStart []int

	// edgeBus is the bus track offset per edge.
	edgeBus []int

	// laneBase is the coordinate of the first lane track.
	laneBase int

	// edgeLane is the lane track offset per edge.
	edgeLane []int

	// skipApproach is the reserved approach row above a rank, or -1.
	skipApproach []int

	// edgeEntryX is a skip edge's entry column, or -1.
	edgeEntryX []int

	// edgeStraight marks skip edges that drop straight through.
	edgeStraight []bool

	// fwdEntryX is the forward cluster entry column, or -1 for centre.
	fwdEntryX []int

	// edgeLabelLeft renders a label left of the arrowhead.
	edgeLabelLeft []bool
}

// trackSpan is a span competing for a route track.
type trackSpan struct {
	// start and end are the covered coordinate range.
	start int

	// end is the range end.
	end int

	// from and to are the edge endpoints.
	from int

	// to is the edge endpoint.
	to int

	// edge is the edge index.
	edge int

	// labeled marks a labelled lane span.
	labeled bool
}

// edgeText joins all edge text parts, or reports false when none exist.
func edgeText(e Edge) (string, bool) {
	parts := []string{}
	for _, p := range []string{e.CardFrom, e.Label, e.CardTo} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, " "), true
}

// computeRanks assigns ranks along the flow axis.
func computeRanks(graph *Graph) []int {
	n := len(graph.Nodes)
	children := make([][]int, n)
	indeg := make([]int, n)
	for _, e := range graph.Edges {
		if e.From != e.To {
			children[e.From] = append(children[e.From], e.To)
			indeg[e.To]++
		}
	}
	color := make([]uint8, n)
	dag := make([][]int, n)
	var order []int
	var roots []int
	for i := 0; i < n; i++ {
		if indeg[i] == 0 {
			roots = append(roots, i)
		}
	}
	for _, start := range roots {
		if color[start] == 0 {
			dfsDag(start, children, color, dag, &order)
		}
	}
	for start := 0; start < n; start++ {
		if color[start] == 0 {
			dfsDag(start, children, color, dag, &order)
		}
	}
	rank := make([]int, n)
	for i := len(order) - 1; i >= 0; i-- {
		u := order[i]
		for _, v := range dag[u] {
			if rank[u]+1 > rank[v] {
				rank[v] = rank[u] + 1
			}
		}
	}
	return rank
}

// dfsDag records postorder while skipping back edges.
func dfsDag(start int, children [][]int, color []uint8, dag [][]int, order *[]int) {
	type frame struct {
		u int
		i int
	}
	stack := []frame{{u: start, i: 0}}
	color[start] = 1
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		u := f.u
		if f.i < len(children[u]) {
			v := children[u][f.i]
			f.i++
			if color[v] == 1 {
				continue
			}
			dag[u] = append(dag[u], v)
			if color[v] == 0 {
				color[v] = 1
				stack = append(stack, frame{u: v, i: 0})
			}
		} else {
			color[u] = 2
			*order = append(*order, u)
			stack = stack[:len(stack)-1]
		}
	}
}

// orderRanks reorders nodes within each rank to minimise crossings.
func orderRanks(byRank [][]int, edges []Edge, ranks []int) {
	n := len(ranks)
	if len(byRank) < 2 || n < 3 {
		return
	}
	parents := make([][]int, n)
	children := make([][]int, n)
	for _, e := range edges {
		if e.From != e.To && ranks[e.To] > ranks[e.From] {
			parents[e.To] = append(parents[e.To], e.From)
			children[e.From] = append(children[e.From], e.To)
		}
	}
	pos := make([]int, n)
	reindex := func(row []int) {
		for i, v := range row {
			pos[v] = i
		}
	}
	for _, row := range byRank {
		reindex(row)
	}
	best := make([][]int, len(byRank))
	for i, row := range byRank {
		best[i] = append([]int(nil), row...)
	}
	bestCrossings := countCrossings(edges, ranks, pos)
	if bestCrossings == 0 {
		return
	}
	for it := 0; it < 8; it++ {
		var neigh [][]int
		if it%2 == 0 {
			neigh = parents
			for r := 1; r < len(byRank); r++ {
				sortByBarycenter(byRank[r], neigh, pos)
				reindex(byRank[r])
			}
		} else {
			neigh = children
			for r := len(byRank) - 2; r >= 0; r-- {
				sortByBarycenter(byRank[r], neigh, pos)
				reindex(byRank[r])
			}
		}
		crossings := countCrossings(edges, ranks, pos)
		if crossings < bestCrossings {
			bestCrossings = crossings
			for i, row := range byRank {
				best[i] = append([]int(nil), row...)
			}
		}
		if bestCrossings == 0 {
			break
		}
	}
	for i := range byRank {
		copy(byRank[i], best[i])
	}
}

// sortByBarycenter sorts one rank row by the mean neighbour position.
func sortByBarycenter(row []int, neigh [][]int, pos []int) {
	type keyedNode struct {
		key float64
		v   int
	}
	keyed := make([]keyedNode, len(row))
	for i, v := range row {
		key := float64(pos[v])
		if len(neigh[v]) > 0 {
			sum := 0
			for _, u := range neigh[v] {
				sum += pos[u]
			}
			key = float64(sum) / float64(len(neigh[v]))
		}
		keyed[i] = keyedNode{key: key, v: v}
	}
	sort.SliceStable(keyed, func(i, j int) bool { return keyed[i].key < keyed[j].key })
	for i := range keyed {
		row[i] = keyed[i].v
	}
}

// countCrossings counts adjacent-rank edge crossings.
func countCrossings(edges []Edge, ranks, pos []int) int {
	type adj struct {
		rank int
		a    int
		b    int
	}
	var adjacent []adj
	for _, e := range edges {
		if e.From != e.To && ranks[e.To] == ranks[e.From]+1 {
			adjacent = append(adjacent, adj{rank: ranks[e.From], a: pos[e.From], b: pos[e.To]})
		}
	}
	crossings := 0
	for i := 0; i < len(adjacent); i++ {
		a := adjacent[i]
		for j := i + 1; j < len(adjacent); j++ {
			b := adjacent[j]
			if a.rank == b.rank && ((a.a < b.a && a.b > b.b) || (a.a > b.a && a.b < b.b)) {
				crossings++
			}
		}
	}
	return crossings
}

// assignPositions assigns cross-axis centres to nodes.
func assignPositions(byRank [][]int, size []int, sep int, edges []Edge, ranks []int) []int {
	n := len(size)
	parents := make([][]int, n)
	children := make([][]int, n)
	for _, e := range edges {
		if e.From != e.To && ranks[e.To] > ranks[e.From] {
			parents[e.To] = append(parents[e.To], e.From)
			children[e.From] = append(children[e.From], e.To)
		}
	}
	pos := make([]float64, n)
	for _, row := range byRank {
		x := 0.0
		for _, v := range row {
			h := float64(size[v]) / 2
			x += h
			pos[v] = x
			x += h + float64(sep)
		}
	}
	for it := 0; it < 10; it++ {
		neigh := parents
		if it%2 == 1 {
			neigh = children
		}
		if it%2 == 0 {
			for _, row := range byRank {
				relaxRank(row, neigh, pos, size, sep)
			}
		} else {
			for r := len(byRank) - 1; r >= 0; r-- {
				relaxRank(byRank[r], neigh, pos, size, sep)
			}
		}
	}
	minLeft := math.Inf(1)
	for v := 0; v < n; v++ {
		if l := pos[v] - float64(size[v])/2; l < minLeft {
			minLeft = l
		}
	}
	if math.IsInf(minLeft, 0) {
		minLeft = 0
	}
	out := make([]int, n)
	for v := 0; v < n; v++ {
		val := pos[v] - minLeft
		if val < 0 {
			val = 0
		}
		out[v] = jsRound(val)
	}
	return out
}

// relaxRank relaxes one rank row toward neighbour centres.
func relaxRank(nodes []int, neigh [][]int, pos []float64, size []int, sep int) {
	n := len(nodes)
	if n == 0 {
		return
	}
	desired := make([]float64, n)
	for i, v := range nodes {
		if len(neigh[v]) == 0 {
			desired[i] = pos[v]
		} else {
			sum := 0.0
			for _, u := range neigh[v] {
				sum += pos[u]
			}
			desired[i] = sum / float64(len(neigh[v]))
		}
	}
	halfOf := func(i int) float64 { return float64(size[nodes[i]]) / 2 }
	left := make([]float64, n)
	for i := 0; i < n; i++ {
		if i == 0 {
			left[i] = desired[i]
		} else {
			v := desired[i]
			if m := left[i-1] + halfOf(i-1) + float64(sep) + halfOf(i); m > v {
				v = m
			}
			left[i] = v
		}
	}
	right := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		if i == n-1 {
			right[i] = desired[i]
		} else {
			v := desired[i]
			if m := right[i+1] - halfOf(i+1) - float64(sep) - halfOf(i); m < v {
				v = m
			}
			right[i] = v
		}
	}
	for i := 0; i < n; i++ {
		pos[nodes[i]] = (left[i] + right[i]) / 2
	}
	for i := 1; i < n; i++ {
		minP := pos[nodes[i-1]] + halfOf(i-1) + float64(sep) + halfOf(i)
		if pos[nodes[i]] < minP {
			pos[nodes[i]] = minP
		}
	}
}

// assignTracks packs spans into parallel tracks.
func assignTracks(spans []trackSpan, shortestFirst bool) ([][2]int, int) {
	sorted := append([]trackSpan(nil), spans...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if shortestFirst {
			if da, db := a.end-a.start, b.end-b.start; da != db {
				return da < db
			}
		}
		if a.start != b.start {
			return a.start < b.start
		}
		if a.end != b.end {
			return a.end < b.end
		}
		if a.from != b.from {
			return a.from < b.from
		}
		if a.to != b.to {
			return a.to < b.to
		}
		return a.edge < b.edge
	})
	var tracks [][]trackSpan
	var assigned [][2]int
	for _, span := range sorted {
		slot := -1
		for ti, members := range tracks {
			ok := true
			for _, m := range members {
				if !(m.end+2 <= span.start || span.end+2 <= m.start ||
					((m.from == span.from || m.to == span.to) && !m.labeled && !span.labeled)) {
					ok = false
					break
				}
			}
			if ok {
				slot = ti
				break
			}
		}
		if slot == -1 {
			tracks = append(tracks, nil)
			slot = len(tracks) - 1
		}
		tracks[slot] = append(tracks[slot], span)
		assigned = append(assigned, [2]int{span.edge, slot})
	}
	return assigned, len(tracks)
}

// isAdjacentBack reports whether e runs against the direction to the
// adjacent previous rank.
func isAdjacentBack(ranks []int, e Edge) bool {
	return e.From != e.To && ranks[e.From] == ranks[e.To]+1
}

// busSpans lists edges crossing rank band r that need a bus row.
func busSpans(graph *Graph, ranks, centers []int, r int, exact, withBack bool) []trackSpan {
	var out []trackSpan
	for i, e := range graph.Edges {
		var jogs bool
		if exact {
			jogs = centers[e.From] != centers[e.To]
		} else {
			jogs = absInt(centers[e.From]-centers[e.To]) > 1
		}
		lo := minInt(ranks[e.From], ranks[e.To])
		var adjacent bool
		if withBack {
			adjacent = absInt(ranks[e.From]-ranks[e.To]) == 1
		} else {
			adjacent = ranks[e.To] == ranks[e.From]+1
		}
		if e.From != e.To && adjacent && lo == r && jogs {
			out = append(out, trackSpan{
				start: minInt(centers[e.From], centers[e.To]),
				end:   maxInt(centers[e.From], centers[e.To]),
				from:  e.From,
				to:    e.To,
				edge:  i,
			})
		}
	}
	return out
}

// laneSpans lists skip and back edges that route through a lane.
func laneSpans(graph *Graph, ranks []int, placed []placedNode, vertical bool) []trackSpan {
	var out []trackSpan
	for i, e := range graph.Edges {
		if e.From == e.To || ranks[e.To] == ranks[e.From]+1 {
			continue
		}
		if vertical && isAdjacentBack(ranks, e) {
			continue
		}
		pf := placed[e.From]
		pt := placed[e.To]
		var a, b int
		if vertical {
			a, b = minInt(pf.cy, pt.cy), maxInt(pf.cy, pt.cy)
		} else {
			a, b = minInt(pf.cx, pt.cx), maxInt(pf.cx, pt.cx)
		}
		_, labeled := edgeText(e)
		out = append(out, trackSpan{start: a, end: b, from: e.From, to: e.To, edge: i, labeled: labeled})
	}
	return out
}

// placeTd places a top-down layout.
func placeTd(ranks []int, maxRank int, byRank [][]int, sizes nodeSizes, graph *Graph, placed []placedNode) routePlan {
	centers := assignPositions(byRank, sizes.layW, GAP_X, graph.Edges, ranks)

	boxL := func(j int) int { return sat(centers[j], half(sizes.boxW[j])) }
	boxR := func(j int) int { return boxL(j) + sizes.boxW[j] - 1 }
	isSkip := func(e Edge) bool { return e.From != e.To && ranks[e.To]-ranks[e.From] > 1 }

	edgeEntryX := make([]int, len(graph.Edges))
	edgeStraight := make([]bool, len(graph.Edges))
	fwdEntryX := make([]int, len(graph.Nodes))
	edgeLabelLeft := make([]bool, len(graph.Edges))
	for i := range edgeEntryX {
		edgeEntryX[i] = -1
	}
	for i := range fwdEntryX {
		fwdEntryX[i] = -1
	}
	labelW := func(e Edge) int {
		maxW := -1
		for _, p := range []string{e.Label, e.CardTo} {
			if p == "" {
				continue
			}
			if w := minInt(stringWidth(p), MAX_LABEL); w > maxW {
				maxW = w
			}
		}
		return maxW
	}
	skipsInto := make([][]int, len(graph.Nodes))
	fwdsInto := make([][]int, len(graph.Nodes))
	for i, e := range graph.Edges {
		if e.From == e.To {
			continue
		}
		if isSkip(e) {
			skipsInto[e.To] = append(skipsInto[e.To], i)
		} else if ranks[e.To] == ranks[e.From]+1 {
			fwdsInto[e.To] = append(fwdsInto[e.To], i)
		}
	}
	for t := range graph.Nodes {
		skips := skipsInto[t]
		if len(skips) == 0 {
			continue
		}
		fwds := fwdsInto[t]
		cx := centers[t]
		left := boxL(t)
		right := boxR(t)
		hasFwd := len(fwds) > 0
		aligned := false
		if hasFwd {
			for _, i := range fwds {
				if absInt(centers[graph.Edges[i].From]-cx) <= 1 {
					aligned = true
					break
				}
			}
		}
		spreadL := left
		if hasFwd && aligned {
			spreadL = cx
		}
		slots := len(skips)
		if hasFwd && !aligned {
			slots++
		}
		slot := func(i int) int {
			return spreadL + jsRound(float64(right-spreadL)*float64(i+1)/float64(slots+1))
		}
		type entry struct {
			slot int
			w    int
			skip int
		}
		var items []entry
		if hasFwd {
			w := -1
			for _, i := range fwds {
				if lw := labelW(graph.Edges[i]); lw > w {
					w = lw
				}
			}
			sl := slot(0)
			if aligned {
				sl = cx
			}
			items = append(items, entry{slot: sl, w: w, skip: -1})
		}
		for j, si := range skips {
			idx := j + 1
			if hasFwd && aligned {
				idx = j
			}
			if !hasFwd {
				idx = j
			}
			items = append(items, entry{slot: slot(idx), w: labelW(graph.Edges[si]), skip: si})
		}
		var cols []int
		var lefts []bool
		cursor := left
		fits := true
		for i, item := range items {
			x := maxInt(item.slot, cursor)
			if x > right-1 {
				fits = false
				break
			}
			next := int(^uint(0) >> 1)
			if i+1 < len(items) {
				next = items[i+1].slot
			}
			w := item.w
			if w >= 0 && x+w+2 > next && x-cursor >= w {
				lefts = append(lefts, true)
				cursor = x + 2
			} else {
				lefts = append(lefts, false)
				if w >= 0 {
					cursor = x + w + 2
				} else {
					cursor = x + 2
				}
			}
			cols = append(cols, x)
		}
		if fits {
			for i, item := range items {
				if item.skip == -1 {
					fwdEntryX[t] = cols[i]
					if lefts[i] {
						for _, fi := range fwds {
							edgeLabelLeft[fi] = true
						}
					}
				} else {
					edgeEntryX[item.skip] = cols[i]
					edgeLabelLeft[item.skip] = lefts[i]
				}
			}
			continue
		}
		reach := -1
		if hasFwd {
			reach = cx
			for _, fi := range fwds {
				if v := cx + 1 + labelW(graph.Edges[fi]); v > reach {
					reach = v
				}
			}
		}
		for _, si := range skips {
			clear := cx + 2
			if reach != -1 {
				clear = reach + 2
			}
			capped := minInt(clear, right-1)
			if capped > maxInt(cx, reach) {
				edgeEntryX[si] = capped
			} else {
				edgeEntryX[si] = maxInt(left+1, cx-2)
				edgeLabelLeft[si] = true
			}
		}
	}
	for i, e := range graph.Edges {
		if !isSkip(e) {
			continue
		}
		entryX := edgeEntryX[i]
		straight := true
		for j := range graph.Nodes {
			if ranks[j] <= ranks[e.From] || ranks[j] >= ranks[e.To] ||
				entryX < boxL(j) || entryX > boxR(j) {
				continue
			}
			straight = false
			break
		}
		edgeStraight[i] = straight
	}

	edgeBus := make([]int, len(graph.Edges))
	busTracks := make([]int, maxRank+1)
	for r := 0; r < maxRank; r++ {
		spans := busSpans(graph, ranks, centers, r, false, true)
		for i, e := range graph.Edges {
			if !isSkip(e) || ranks[e.From] != r {
				continue
			}
			endX := 1 << 29
			if edgeStraight[i] {
				endX = edgeEntryX[i]
			}
			spans = append(spans, trackSpan{
				start: minInt(centers[e.From], endX),
				end:   maxInt(centers[e.From], endX),
				from:  e.From,
				to:    e.To,
				edge:  i,
			})
		}
		if len(spans) == 0 {
			continue
		}
		var back, fwd []trackSpan
		for _, s := range spans {
			if isAdjacentBack(ranks, graph.Edges[s.edge]) {
				back = append(back, s)
			} else {
				fwd = append(fwd, s)
			}
		}
		base := 0
		for _, e := range graph.Edges {
			if isAdjacentBack(ranks, e) && ranks[e.To] == r {
				base = 1
				break
			}
		}
		bAssigned, bCount := assignTracks(back, false)
		for _, p := range bAssigned {
			edgeBus[p[0]] = base + p[1]
		}
		fAssigned, fCount := assignTracks(fwd, false)
		for _, p := range fAssigned {
			edgeBus[p[0]] = base + bCount + p[1]
		}
		busTracks[r] = base + bCount + fCount
	}
	entersInto := make([]bool, maxRank+1)
	for i, e := range graph.Edges {
		if isSkip(e) && !edgeStraight[i] {
			entersInto[ranks[e.To]] = true
		}
	}
	for r := 0; r < maxRank; r++ {
		if entersInto[r+1] {
			busTracks[r]++
		}
	}

	rankH := make([]int, len(byRank))
	for r, row := range byRank {
		if len(row) == 0 {
			rankH[r] = 3
			continue
		}
		m := 0
		for _, i := range row {
			if v := sizes.boxH[i] + sizes.extraH[i]; v > m {
				m = v
			}
		}
		rankH[r] = m
	}
	hasCards := false
	for _, e := range graph.Edges {
		if e.CardFrom != "" || e.CardTo != "" {
			hasCards = true
			break
		}
	}
	gapY := GAP_Y
	if hasCards {
		gapY = maxInt(GAP_Y, 3)
	}
	rankY := make([]int, maxRank+1)
	for r := 1; r <= maxRank; r++ {
		gap := maxInt(gapY, busTracks[r-1]+1)
		rankY[r] = rankY[r-1] + rankH[r-1] + gap
	}
	canvasH := rankY[maxRank] + rankH[maxRank]
	bandEnd := make([]int, maxRank+1)
	for r := 0; r <= maxRank; r++ {
		bandEnd[r] = rankY[r] + rankH[r]
	}
	rankStart := append([]int(nil), rankY...)

	skipApproach := make([]int, maxRank+1)
	for i := range skipApproach {
		skipApproach[i] = -1
	}
	for r := 0; r < maxRank; r++ {
		if entersInto[r+1] {
			skipApproach[r+1] = rankY[r+1] - 2
		}
	}

	diagramW := 1
	for r, row := range byRank {
		for _, idx := range row {
			w := sizes.boxW[idx]
			h := sizes.boxH[idx]
			cx := centers[idx]
			x := sat(cx, half(w))
			y := rankY[r] + half(rankH[r]-h-sizes.extraH[idx])
			placed[idx] = placedNode{x: x, y: y, w: w, h: h, cx: cx, cy: y + half(h), rank: r}
			if x+w > diagramW {
				diagramW = x + w
			}
			if sizes.extraH[idx] > 0 && sizes.selfLabelW[idx] > 0 {
				if v := x + w + 2 + sizes.selfLabelW[idx]; v > diagramW {
					diagramW = v
				}
			}
		}
	}

	contentW := diagramW
	for _, e := range graph.Edges {
		if e.From == e.To {
			continue
		}
		if ranks[e.To] == ranks[e.From]+1 {
			for _, part := range []string{e.Label, e.CardTo} {
				if part == "" {
					continue
				}
				lw := minInt(stringWidth(part), MAX_LABEL)
				if v := placed[e.To].cx + 2 + lw; v > contentW {
					contentW = v
				}
			}
			if e.CardFrom != "" {
				if v := placed[e.From].cx + 2 + stringWidth(e.CardFrom); v > contentW {
					contentW = v
				}
			}
		} else if isAdjacentBack(ranks, e) {
			if text, ok := edgeText(e); ok {
				if v := placed[e.To].cx + 2 + minInt(stringWidth(text), MAX_LABEL); v > contentW {
					contentW = v
				}
			}
		} else {
			if text, ok := edgeText(e); ok {
				if v := diagramW + minInt(stringWidth(text), MAX_LABEL) + 1; v > contentW {
					contentW = v
				}
			}
		}
	}

	edgeLane := make([]int, len(graph.Edges))
	var lanes []trackSpan
	for _, s := range laneSpans(graph, ranks, placed, true) {
		if !edgeStraight[s.edge] {
			lanes = append(lanes, s)
		}
	}
	canvasW := contentW
	laneBase := 0
	if len(lanes) > 0 {
		assigned, count := assignTracks(lanes, true)
		for _, p := range assigned {
			edgeLane[p[0]] = p[1]
		}
		canvasW = contentW + 1 + count
		laneBase = contentW + 1
	}

	return routePlan{
		canvasW: canvasW, canvasH: canvasH, bandEnd: bandEnd, rankStart: rankStart,
		edgeBus: edgeBus, laneBase: laneBase, edgeLane: edgeLane,
		skipApproach: skipApproach, edgeEntryX: edgeEntryX, edgeStraight: edgeStraight,
		fwdEntryX: fwdEntryX, edgeLabelLeft: edgeLabelLeft,
	}
}

// placeLr places a left-to-right layout.
func placeLr(ranks []int, maxRank int, byRank [][]int, sizes nodeSizes, graph *Graph, placed []placedNode) routePlan {
	colW := make([]int, len(byRank))
	for r, row := range byRank {
		m := 0
		for _, i := range row {
			if sizes.boxW[i] > m {
				m = sizes.boxW[i]
			}
		}
		colW[r] = m
	}

	centers := assignPositions(byRank, sizes.layH, 1, graph.Edges, ranks)

	isSkip := func(e Edge) bool { return e.From != e.To && ranks[e.To]-ranks[e.From] > 1 }
	stubRows := map[int]bool{}
	for _, e := range graph.Edges {
		if e.From == e.To || ranks[e.To] >= ranks[e.From] {
			continue
		}
		t := e.To
		stubRows[sat(centers[t], half(sizes.boxH[t]+sizes.extraH[t]))+sizes.boxH[t]] = true
	}
	edgeStraight := make([]bool, len(graph.Edges))
	for i, e := range graph.Edges {
		if !isSkip(e) {
			continue
		}
		row := centers[e.To]
		straight := !stubRows[row]
		if straight {
			for j := range graph.Nodes {
				if ranks[j] <= ranks[e.From] || ranks[j] >= ranks[e.To] {
					continue
				}
				if absInt(centers[j]-row) > half(sizes.boxH[j]+sizes.extraH[j]) {
					continue
				}
				straight = false
				break
			}
		}
		edgeStraight[i] = straight
	}

	bandLabel := make([]int, maxRank+1)
	for i, e := range graph.Edges {
		if e.From == e.To {
			continue
		}
		if ranks[e.To] != ranks[e.From]+1 && !edgeStraight[i] {
			continue
		}
		verb := 0
		if e.Label != "" {
			verb = minInt(stringWidth(e.Label), MAX_LABEL)
		}
		cards := 0
		for _, c := range []string{e.CardFrom, e.CardTo} {
			if c != "" {
				cards += stringWidth(c) + 1
			}
		}
		if v := verb + cards; v > bandLabel[ranks[e.From]] {
			bandLabel[ranks[e.From]] = v
		}
	}

	edgeBus := make([]int, len(graph.Edges))
	busTracks := make([]int, maxRank+1)
	for r := 0; r < maxRank; r++ {
		spans := busSpans(graph, ranks, centers, r, true, false)
		for i, e := range graph.Edges {
			if !isSkip(e) || !edgeStraight[i] || ranks[e.From] != r {
				continue
			}
			spans = append(spans, trackSpan{
				start: minInt(centers[e.From], centers[e.To]),
				end:   maxInt(centers[e.From], centers[e.To]),
				from:  e.From,
				to:    e.To,
				edge:  i,
			})
		}
		if len(spans) == 0 {
			continue
		}
		assigned, count := assignTracks(spans, false)
		for _, p := range assigned {
			edgeBus[p[0]] = p[1]
		}
		busTracks[r] = count
	}

	rankX := make([]int, maxRank+1)
	for r := 1; r <= maxRank; r++ {
		gap := maxInt(GAP_X+1, bandLabel[r-1]+3)
		gap = maxInt(gap, busTracks[r-1]+1)
		rankX[r] = rankX[r-1] + colW[r-1] + gap
	}
	lastRow := byRank[maxRank]
	maxTail := 0
	hasTail := false
	for _, i := range lastRow {
		if sizes.extraH[i] > 0 && sizes.selfLabelW[i] > 0 {
			hasTail = true
			if v := 2 + sizes.selfLabelW[i]; v > maxTail {
				maxTail = v
			}
		}
	}
	canvasW := rankX[maxRank] + colW[maxRank]
	if hasTail {
		canvasW += maxTail
	}
	bandEnd := make([]int, maxRank+1)
	for r := 0; r <= maxRank; r++ {
		bandEnd[r] = rankX[r] + colW[r]
	}
	rankStart := append([]int(nil), rankX...)

	diagramH := 1
	for r, row := range byRank {
		x := rankX[r]
		for _, idx := range row {
			w := sizes.boxW[idx]
			h := sizes.boxH[idx]
			cy := centers[idx]
			y := sat(cy, half(h+sizes.extraH[idx]))
			placed[idx] = placedNode{x: x, y: y, w: w, h: h, cx: x + half(w), cy: y + half(h), rank: r}
			if v := y + h + sizes.extraH[idx]; v > diagramH {
				diagramH = v
			}
		}
	}

	edgeLane := make([]int, len(graph.Edges))
	var lanes []trackSpan
	for _, s := range laneSpans(graph, ranks, placed, false) {
		if !edgeStraight[s.edge] {
			lanes = append(lanes, s)
		}
	}
	canvasH := diagramH
	laneBase := 0
	if len(lanes) > 0 {
		assigned, count := assignTracks(lanes, true)
		for _, p := range assigned {
			edgeLane[p[0]] = p[1]
		}
		canvasH = diagramH + 1 + count
		laneBase = diagramH + 1
	}

	skipApproach := make([]int, maxRank+1)
	edgeEntryX := make([]int, len(graph.Edges))
	fwdEntryX := make([]int, len(graph.Nodes))
	edgeLabelLeft := make([]bool, len(graph.Edges))
	for i := range skipApproach {
		skipApproach[i] = -1
	}
	for i := range edgeEntryX {
		edgeEntryX[i] = -1
	}
	for i := range fwdEntryX {
		fwdEntryX[i] = -1
	}
	return routePlan{
		canvasW: canvasW, canvasH: canvasH, bandEnd: bandEnd, rankStart: rankStart,
		edgeBus: edgeBus, laneBase: laneBase, edgeLane: edgeLane,
		skipApproach: skipApproach, edgeEntryX: edgeEntryX, edgeStraight: edgeStraight,
		fwdEntryX: fwdEntryX, edgeLabelLeft: edgeLabelLeft,
	}
}

// layoutCanvas ranks, places, draws and routes a graph onto a fresh canvas.
func layoutCanvas(graph *Graph, extras []nodeExtra) *Canvas {
	n := len(graph.Nodes)
	if n == 0 {
		return nil
	}

	firstOf := map[string]int{}
	for i := range graph.Edges {
		e := &graph.Edges[i]
		if e.From == e.To {
			continue
		}
		key := fmt.Sprintf("%d>%d", e.From, e.To)
		if first, ok := firstOf[key]; ok {
			if e.Label != "" {
				head := graph.Edges[first].Label
				if head == "" {
					graph.Edges[first].Label = e.Label
				} else {
					graph.Edges[first].Label = head + " / " + e.Label
				}
				e.Label = ""
			}
			continue
		}
		firstOf[key] = i
	}

	ranks := computeRanks(graph)
	maxRank := 0
	for _, r := range ranks {
		if r > maxRank {
			maxRank = r
		}
	}
	byRank := make([][]int, maxRank+1)
	for idx, r := range ranks {
		byRank[r] = append(byRank[r], idx)
	}
	orderRanks(byRank, graph.Edges, ranks)

	vertical := graph.Dir == DirDown || graph.Dir == DirUp
	inLane := make([]bool, len(graph.Nodes))
	for _, e := range graph.Edges {
		if vertical && isAdjacentBack(ranks, e) {
			continue
		}
		if e.From != e.To && ranks[e.To] != ranks[e.From]+1 {
			inLane[e.From] = true
			inLane[e.To] = true
		}
	}
	for _, row := range byRank {
		sort.SliceStable(row, func(i, j int) bool {
			return !inLane[row[i]] && inLane[row[j]]
		})
	}

	wrapped := make([][]string, len(graph.Nodes))
	for i, node := range graph.Nodes {
		wrapped[i] = wrapLabel(node.Label, WRAP_WIDTH, MAX_LINES)
	}
	widest := func(lines []string) int {
		if len(lines) == 0 {
			return 1
		}
		m := 1
		for _, l := range lines {
			if w := stringWidth(l); w > m {
				m = w
			}
		}
		return m
	}
	boxW := make([]int, len(extras))
	boxH := make([]int, len(extras))
	for i, extra := range extras {
		switch extra.kind {
		case extraFrame:
			boxW[i] = maxInt(extra.sub.w+2, stringWidth(fitLabel(graph.Nodes[i].Label, WRAP_WIDTH))+4)
			boxH[i] = extra.sub.h + 2
		case extraCompartments:
			var flat []string
			filled := 0
			for _, sec := range extra.sections {
				flat = append(flat, sec...)
				if len(sec) > 0 {
					filled++
				}
			}
			boxW[i] = widest(flat) + 2*PAD + 2
			sum := 0
			for _, sec := range extra.sections {
				sum += len(sec)
			}
			boxH[i] = sum + sat(filled, 1) + 2
		default:
			boxW[i] = widest(wrapped[i]) + 2*PAD + 2
			boxH[i] = len(wrapped[i]) + 2
		}
	}

	extraH := make([]int, n)
	selfLabelW := make([]int, n)
	for _, e := range graph.Edges {
		if e.From != e.To {
			continue
		}
		extraH[e.From] = 2
		if text, ok := edgeText(e); ok {
			selfLabelW[e.From] = maxInt(selfLabelW[e.From], minInt(stringWidth(text), MAX_LABEL))
		}
	}
	for i := 0; i < n; i++ {
		if extraH[i] > 0 {
			boxW[i] = maxInt(boxW[i], 7)
		}
	}

	sizes := nodeSizes{boxW: boxW, boxH: boxH, extraH: extraH, selfLabelW: selfLabelW}
	sizes.layW = make([]int, n)
	sizes.layH = make([]int, n)
	for i := 0; i < n; i++ {
		sizes.layW[i] = boxW[i]
		if selfLabelW[i] > 0 {
			sizes.layW[i] += 2 * (selfLabelW[i] + 3)
		}
		sizes.layH[i] = boxH[i] + extraH[i]
	}

	placed := make([]placedNode, n)
	var plan routePlan
	if vertical {
		plan = placeTd(ranks, maxRank, byRank, sizes, graph, placed)
	} else {
		plan = placeLr(ranks, maxRank, byRank, sizes, graph, placed)
	}
	if plan.canvasW*plan.canvasH > MAX_CANVAS_CELLS {
		return nil
	}

	canvas := newCanvas(plan.canvasW, plan.canvasH)
	for idx := 0; idx < n; idx++ {
		extra := extras[idx]
		canvas.curTag = strings.Join(graph.Nodes[idx].Classes, " ")
		canvas.curHref = graph.Nodes[idx].Href
		mirrored := graph.Dir == DirUp
		switch extra.kind {
		case extraFrame:
			drawFrame(canvas, placed[idx], graph.Nodes[idx].Label, extra.sub, mirrored)
		case extraCompartments:
			drawClassBox(canvas, placed[idx], extra.sections, mirrored)
		default:
			drawBox(canvas, placed[idx], wrapped[idx], graph.Nodes[idx].Shape, mirrored)
		}
	}
	canvas.curTag = ""
	canvas.curHref = ""

	var laneLabels []laneLabel
	for i, edge := range graph.Edges {
		switch edge.Line {
		case LineDotted:
			canvas.curStyle = STY_DOT
		case LineThick:
			canvas.curStyle = STY_THICK
		default:
			canvas.curStyle = STY_SOLID
		}
		if edge.From == edge.To {
			routeSelf(canvas, placed[edge.From], edge)
			continue
		}
		from := placed[edge.From]
		to := placed[edge.To]
		adjacent := to.rank == from.rank+1
		adjacentBack := from.rank == to.rank+1
		busRank := from.rank
		if adjacentBack {
			busRank = to.rank
		}
		bus := plan.bandEnd[busRank] + plan.edgeBus[i]
		lane := plan.laneBase + plan.edgeLane[i]
		if vertical {
			switch {
			case adjacent:
				routeForward(canvas, from, to, edge, bus, plan.fwdEntryX[edge.To], plan.edgeLabelLeft[i])
			case adjacentBack:
				routeBackAdjacent(canvas, from, to, edge, bus)
			case to.rank > from.rank:
				routeSkip(canvas, from, to, edge, skipRoute{
					laneX: lane, entryX: plan.edgeEntryX[i], busY: bus,
					approachY: plan.skipApproach[to.rank], straight: plan.edgeStraight[i],
					labelLeft: plan.edgeLabelLeft[i],
				})
			default:
				routeBack(canvas, from, to, edge, lane)
			}
		} else if adjacent {
			routeForwardLr(canvas, from, to, edge, bus)
		} else if to.rank > from.rank && plan.edgeStraight[i] {
			routeSkipLr(canvas, from, to, edge, bus)
		} else {
			routeBackLr(canvas, from, to, edge, lane, &laneLabels)
		}
	}
	placeLaneLabels(canvas, laneLabels)

	canvas.finalizeMask()
	return canvas
}

// orient flips a finished canvas for `BT` / `RL`.
func orient(canvas *Canvas, graph *Graph) *Canvas {
	if graph.Dir == DirUp {
		canvas.flipVertical()
	} else if graph.Dir == DirLeft {
		canvas.flipHorizontal()
	}
	return canvas
}

// layoutFlowchart lays out a flowchart or state diagram.
func layoutFlowchart(graph *Graph) *Canvas {
	extras := make([]nodeExtra, len(graph.Nodes))
	for i := range extras {
		extras[i] = nodeExtra{kind: extraPlain}
	}
	canvas := layoutCanvas(graph, extras)
	if canvas == nil {
		return nil
	}
	return orient(canvas, graph)
}

// layoutClass lays out a class or ER diagram with compartments.
func layoutClass(graph *Graph) *Canvas {
	extras := make([]nodeExtra, len(graph.Nodes))
	for i, node := range graph.Nodes {
		sections := node.Sections
		if sections == nil {
			sections = [][]string{{node.Label}}
		}
		extras[i] = nodeExtra{kind: extraCompartments, sections: sections}
	}
	canvas := layoutCanvas(graph, extras)
	if canvas == nil {
		return nil
	}
	return orient(canvas, graph)
}

// scopeItem is an endpoint inside a flowchart scope.
type scopeItem struct {
	// group marks a (proxied) subgraph.
	group bool

	// i is the node or group index.
	i int
}

// scopeEdge is one edge assigned to a scope.
type scopeEdge struct {
	// from and to are the scoped endpoints.
	from scopeItem

	// to is the scoped target.
	to scopeItem

	// edge is the original edge index.
	edge int
}

// layoutGrouped lays out a flowchart with subgraphs.
func layoutGrouped(graph *Graph) *Canvas {
	proxy := map[int]int{}
	for gi, g := range graph.Groups {
		if ni, ok := graph.Index[g.ID]; ok {
			proxy[ni] = gi
		}
	}
	groupChain := func(g int) []int {
		var chain []int
		cur := g
		for cur != -1 {
			chain = append(chain, cur)
			cur = graph.Groups[cur].Parent
		}
		for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
			chain[i], chain[j] = chain[j], chain[i]
		}
		return chain
	}
	type endpoint struct {
		item  scopeItem
		chain []int
	}
	endpointOf := func(n int) endpoint {
		if gi, ok := proxy[n]; ok {
			return endpoint{item: scopeItem{group: true, i: gi}, chain: groupChain(graph.Groups[gi].Parent)}
		}
		return endpoint{item: scopeItem{group: false, i: n}, chain: groupChain(graph.NodeGroup[n])}
	}

	scopeEdges := map[int][]scopeEdge{}
	referenced := make([]bool, len(graph.Groups))
	for ei, e := range graph.Edges {
		f := endpointOf(e.From)
		t := endpointOf(e.To)
		k := 0
		for k < len(f.chain) && k < len(t.chain) && f.chain[k] == t.chain[k] {
			k++
		}
		scope := -1
		if k > 0 {
			scope = f.chain[k-1]
		}
		fItem := f.item
		if len(f.chain) > k {
			fItem = scopeItem{group: true, i: f.chain[k]}
		}
		tItem := t.item
		if len(t.chain) > k {
			tItem = scopeItem{group: true, i: t.chain[k]}
		}
		for _, item := range []scopeItem{fItem, tItem} {
			if item.group {
				referenced[item.i] = true
			}
		}
		scopeEdges[scope] = append(scopeEdges[scope], scopeEdge{from: fItem, to: tItem, edge: ei})
	}

	directNodes := map[int][]int{}
	for ni, g := range graph.NodeGroup {
		if _, isProxy := proxy[ni]; isProxy {
			continue
		}
		directNodes[g] = append(directNodes[g], ni)
	}

	childGroups := make([][]int, len(graph.Groups))
	for gi, g := range graph.Groups {
		if g.Parent != -1 {
			childGroups[g.Parent] = append(childGroups[g.Parent], gi)
		}
	}
	keep := make([]bool, len(graph.Groups))
	var visit func(gi int) bool
	visit = func(gi int) bool {
		kept := referenced[gi] || len(directNodes[gi]) > 0
		for _, c := range childGroups[gi] {
			if visit(c) {
				kept = true
			}
		}
		keep[gi] = kept
		return kept
	}
	for gi, g := range graph.Groups {
		if g.Parent == -1 {
			visit(gi)
		}
	}

	canvas := buildScope(graph, -1, scopeEdges, directNodes, keep)
	if canvas == nil {
		return nil
	}
	return orient(canvas, graph)
}

// buildScope lays out one scope of a grouped flowchart.
func buildScope(graph *Graph, scope int, scopeEdges map[int][]scopeEdge, directNodes map[int][]int, keep []bool) *Canvas {
	var items []scopeItem
	for _, i := range directNodes[scope] {
		items = append(items, scopeItem{group: false, i: i})
	}
	for gi, g := range graph.Groups {
		if g.Parent == scope && keep[gi] {
			items = append(items, scopeItem{group: true, i: gi})
		}
	}
	if len(items) == 0 {
		return newCanvas(1, 1)
	}
	nodeAt := map[int]int{}
	groupAt := map[int]int{}
	var nodes []Node
	var extras []nodeExtra
	for _, item := range items {
		if item.group {
			groupAt[item.i] = len(nodes)
			sub := buildScope(graph, item.i, scopeEdges, directNodes, keep)
			if sub == nil {
				return nil
			}
			nodes = append(nodes, Node{Label: graph.Groups[item.i].Label, Shape: ShapeRect})
			extras = append(extras, nodeExtra{kind: extraFrame, sub: sub})
		} else {
			nodeAt[item.i] = len(nodes)
			n := graph.Nodes[item.i]
			nodes = append(nodes, Node{Label: n.Label, Shape: n.Shape, Classes: n.Classes, Href: n.Href})
			extras = append(extras, nodeExtra{kind: extraPlain})
		}
	}
	var edges []Edge
	for _, se := range scopeEdges[scope] {
		var fi, ti int
		var ok bool
		if se.from.group {
			fi, ok = groupAt[se.from.i]
		} else {
			fi, ok = nodeAt[se.from.i]
		}
		if !ok {
			continue
		}
		var tok bool
		if se.to.group {
			ti, tok = groupAt[se.to.i]
		} else {
			ti, tok = nodeAt[se.to.i]
		}
		if !tok {
			continue
		}
		e := graph.Edges[se.edge]
		edges = append(edges, Edge{
			From: fi, To: ti, Label: e.Label,
			HeadTo: e.HeadTo, HeadFrom: e.HeadFrom, Line: e.Line,
		})
	}
	synth := newGraph(graph.Dir)
	synth.Nodes = nodes
	synth.Edges = edges
	return layoutCanvas(synth, extras)
}

// drawBox draws a node box with its label lines.
func drawBox(canvas *Canvas, p placedNode, lines []string, shape Shape, mirrored bool) {
	x, y, w, h := p.x, p.y, p.w, p.h
	right := x + w - 1
	bottom := y + h - 1
	var tl, tr, bl, br string
	switch shape {
	case ShapeDiamond:
		tl, tr, bl, br = "╔", "╗", "╚", "╝"
	case ShapeRound:
		tl, tr, bl, br = "╭", "╮", "╰", "╯"
	default:
		tl, tr, bl, br = "┌", "┐", "└", "┘"
	}
	canvas.set(x, y, tl, rcBorder)
	canvas.set(right, y, tr, rcBorder)
	canvas.set(x, bottom, bl, rcBorder)
	canvas.set(right, bottom, br, rcBorder)
	if shape == ShapeDiamond {
		for cx := x + 1; cx < right; cx++ {
			canvas.set(cx, y, "═", rcBorder)
			canvas.set(cx, bottom, "═", rcBorder)
		}
		for cy := y + 1; cy < bottom; cy++ {
			canvas.set(x, cy, "║", rcBorder)
			canvas.set(right, cy, "║", rcBorder)
		}
	} else {
		for cx := x + 1; cx < right; cx++ {
			canvas.addBits(cx, y, L|R, rcBorder)
			canvas.addBits(cx, bottom, L|R, rcBorder)
		}
		for cy := y + 1; cy < bottom; cy++ {
			canvas.addBits(x, cy, U|D, rcBorder)
			canvas.addBits(right, cy, U|D, rcBorder)
		}
	}
	for cy := y; cy <= bottom; cy++ {
		for cx := x; cx <= right; cx++ {
			i := canvas.idx(cx, cy)
			canvas.occupied[i] = 1
			if canvas.curTag != "" {
				canvas.tag[i] = canvas.curTag
			}
			if canvas.curHref != "" {
				canvas.href[i] = canvas.curHref
			}
		}
	}
	inner := maxInt(1, sat(w, 2*PAD+2))
	ordered := lines
	if mirrored {
		ordered = append([]string(nil), lines...)
		for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
			ordered[i], ordered[j] = ordered[j], ordered[i]
		}
	}
	for li, line := range ordered {
		text := fitLabel(line, inner)
		textX := x + 1 + PAD + half(sat(inner, stringWidth(text)))
		drawText(canvas, text, textX, y+1+li, rcText)
	}
}

// drawClassBox draws a class or ER box with compartments.
func drawClassBox(canvas *Canvas, p placedNode, sections [][]string, mirrored bool) {
	drawBox(canvas, p, nil, ShapeRect, mirrored)
	inner := maxInt(1, sat(p.w, 2*PAD+2))
	type compRow struct {
		sep    bool
		text   string
		center bool
	}
	var rows []compRow
	for si, section := range sections {
		if len(section) == 0 {
			continue
		}
		if len(rows) > 0 {
			rows = append(rows, compRow{sep: true})
		}
		for _, line := range section {
			rows = append(rows, compRow{text: fitLabel(line, inner), center: si == 0})
		}
	}
	if mirrored {
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
	}
	for ri, r := range rows {
		row := p.y + 1 + ri
		if r.sep {
			canvas.set(p.x, row, "├", rcBorder)
			for x := p.x + 1; x < p.x+p.w-1; x++ {
				canvas.set(x, row, "─", rcBorder)
			}
			canvas.set(p.x+p.w-1, row, "┤", rcBorder)
		} else {
			tx := p.x + 1 + PAD
			if r.center {
				tx = p.x + 1 + PAD + half(sat(inner, stringWidth(r.text)))
			}
			drawTextOverEdges(canvas, r.text, tx, row, rcText)
		}
	}
}

// drawFrame draws a subgraph frame with a sub-canvas centred inside.
func drawFrame(canvas *Canvas, p placedNode, title string, sub *Canvas, mirrored bool) {
	drawBox(canvas, p, nil, ShapeRect, mirrored)
	if title != "" {
		t := fitLabel(title, sat(p.w, 4))
		row := p.y
		if mirrored {
			row = p.y + p.h - 1
		}
		drawTextOverEdges(canvas, " "+t+" ", p.x+1, row, rcText)
	}
	canvas.blit(sub, p.x+1+half(p.w-2-sub.w), p.y+1+half(p.h-2-sub.h))
}

// headGlyph maps a head decoration to its glyph.
func headGlyph(head Head, arrow string) string {
	switch head {
	case HeadCircle:
		return "o"
	case HeadCross:
		return "×"
	case HeadDiamondFill:
		return "◆"
	case HeadDiamondOpen:
		return "◇"
	case HeadTriangle:
		switch arrow {
		case "▼":
			return "▽"
		case "▲":
			return "△"
		case "◄":
			return "◁"
		case "▶":
			return "▷"
		}
		return arrow
	default:
		return arrow
	}
}

// routeForward routes an edge to the adjacent next rank.
func routeForward(canvas *Canvas, from, to placedNode, edge Edge, bus, entryX int, labelLeft bool) {
	tx := to.cx
	if entryX != -1 {
		tx = entryX
	}
	bx := from.cx
	if absInt(from.cx-tx) <= 1 {
		bx = tx
	}
	by := from.y + from.h - 1
	headRow := to.y - 1
	canvas.junction(bx, by, D)
	canvas.segV(bx, by, bus)
	if bx == tx {
		canvas.segV(bx, bus, headRow)
	} else {
		canvas.segH(bus, bx, tx)
		canvas.segV(tx, bus, headRow)
	}
	if edge.HeadTo == HeadNone {
		canvas.addBits(tx, headRow, U, rcEdge)
	} else {
		canvas.set(tx, headRow, headGlyph(edge.HeadTo, "▼"), rcEdge)
	}
	if edge.HeadFrom != HeadNone {
		canvas.set(bx, by, headGlyph(edge.HeadFrom, "▲"), rcEdge)
	}
	if edge.CardFrom == "" && edge.CardTo == "" {
		if edge.Label != "" {
			start := tx + 1
			if labelLeft {
				start = sat(tx, minInt(stringWidth(edge.Label), MAX_LABEL))
			}
			placeLabel(canvas, edge.Label, headRow, start)
		}
		return
	}
	srcRow := by + 1
	if edge.CardFrom != "" {
		placeLabel(canvas, edge.CardFrom, srcRow, bx+1)
	}
	if edge.CardTo != "" {
		placeLabel(canvas, edge.CardTo, headRow, tx+1)
	}
	if edge.Label != "" {
		midRow := headRow - 1
		if midRow > srcRow {
			lineX := bx
			if midRow > bus {
				lineX = tx
			}
			placeLabel(canvas, edge.Label, midRow, lineX+1)
		} else {
			extra := 0
			if edge.CardTo != "" {
				extra = stringWidth(edge.CardTo) + 1
			}
			placeLabel(canvas, edge.Label, headRow, tx+1+extra)
		}
	}
}

// routeBackAdjacent routes an edge against the direction to the adjacent
// previous rank.
func routeBackAdjacent(canvas *Canvas, from, to placedNode, edge Edge, bus int) {
	tx := minInt(to.x+to.w-2, to.cx+2)
	bx0 := minInt(from.x+from.w-2, from.cx+2)
	bx := bx0
	if absInt(bx0-tx) <= 1 {
		bx = tx
	}
	fy := from.y
	headRow := to.y + to.h
	canvas.junction(bx, fy, U)
	if bx == tx {
		canvas.segV(bx, headRow, fy)
	} else {
		canvas.segV(bx, bus, fy)
		canvas.segH(bus, bx, tx)
		canvas.segV(tx, headRow, bus)
	}
	if edge.HeadTo == HeadNone {
		canvas.addBits(tx, headRow, D, rcEdge)
	} else {
		canvas.set(tx, headRow, headGlyph(edge.HeadTo, "▲"), rcEdge)
	}
	if edge.HeadFrom != HeadNone {
		canvas.set(bx, fy, headGlyph(edge.HeadFrom, "▼"), rcEdge)
	}
	if text, ok := edgeText(edge); ok {
		placeLabel(canvas, text, headRow, tx+1)
	}
}

// routeSelf routes a self-edge loop below the box.
func routeSelf(canvas *Canvas, p placedNode, edge Edge) {
	bottom := p.y + p.h - 1
	exitX := p.cx + 1
	retX := p.x + p.w - 2
	if retX <= exitX || bottom+2 >= canvas.h {
		return
	}
	v, h, bl, br := "│", "─", "╰", "╯"
	if edge.Line == LineDotted {
		v, h, bl, br = "╎", "╌", "╰", "╯"
	} else if edge.Line == LineThick {
		v, h, bl, br = "┃", "━", "┗", "┛"
	}
	canvas.junction(exitX, bottom, D)
	canvas.set(exitX, bottom+1, v, rcEdge)
	canvas.set(exitX, bottom+2, bl, rcEdge)
	for x := exitX + 1; x < retX; x++ {
		canvas.set(x, bottom+2, h, rcEdge)
	}
	canvas.set(retX, bottom+2, br, rcEdge)
	canvas.set(retX, bottom+1, headGlyph(edge.HeadTo, "▲"), rcEdge)
	if text, ok := edgeText(edge); ok {
		placeLabel(canvas, text, bottom+1, p.x+p.w+1)
	}
}

// skipRoute carries the route parameters of a forward skip edge.
type skipRoute struct {
	// laneX is the lane column.
	laneX int

	// entryX is the target entry column.
	entryX int

	// busY is the bus row.
	busY int

	// approachY is the approach row above the target rank.
	approachY int

	// straight marks a straight drop.
	straight bool

	// labelLeft renders the label left of the arrowhead.
	labelLeft bool
}

// routeSkip routes a forward skip edge.
func routeSkip(canvas *Canvas, from, to placedNode, edge Edge, at skipRoute) {
	bx := from.cx
	bottom := from.y + from.h - 1
	canvas.junction(bx, bottom, D)
	canvas.segV(bx, bottom, at.busY)
	if at.straight {
		canvas.segH(at.busY, bx, at.entryX)
		canvas.segV(at.entryX, at.busY, to.y-1)
	} else {
		canvas.segH(at.busY, bx, at.laneX)
		canvas.segV(at.laneX, at.busY, at.approachY)
		canvas.segH(at.approachY, at.entryX, at.laneX)
		canvas.segV(at.entryX, at.approachY, to.y-1)
	}
	if edge.HeadTo == HeadNone {
		canvas.addBits(at.entryX, to.y-1, D, rcEdge)
	} else {
		canvas.set(at.entryX, to.y-1, headGlyph(edge.HeadTo, "▼"), rcEdge)
	}
	if edge.HeadFrom != HeadNone {
		canvas.set(bx, bottom, headGlyph(edge.HeadFrom, "▲"), rcEdge)
	}
	if text, ok := edgeText(edge); ok {
		start := at.entryX + 1
		if at.labelLeft {
			start = sat(at.entryX, minInt(stringWidth(text), MAX_LABEL))
		}
		placeLabel(canvas, text, to.y-1, start)
	}
}

// routeBack routes a multi-rank back edge through a side lane.
func routeBack(canvas *Canvas, from, to placedNode, edge Edge, laneX int) {
	sx := from.x + from.w - 1
	sy := from.cy
	text, hasText := edgeText(edge)
	canvas.junction(sx, sy, R)
	canvas.segH(sy, sx, laneX)
	if edge.HeadFrom != HeadNone {
		canvas.set(sx, sy, headGlyph(edge.HeadFrom, "◄"), rcEdge)
	}
	tx := to.x + to.w - 1
	tyc := to.cy
	canvas.segV(laneX, sy, tyc)
	canvas.segH(tyc, tx+1, laneX)
	if edge.HeadTo == HeadNone {
		canvas.addBits(tx+1, tyc, R, rcEdge)
	} else {
		canvas.set(tx+1, tyc, headGlyph(edge.HeadTo, "◄"), rcEdge)
	}
	if hasText {
		placeLabel(canvas, text, sat(tyc, 1), sat(laneX, stringWidth(text)+1))
	}
}

// routeForwardLr routes an edge to the adjacent next rank left-to-right.
func routeForwardLr(canvas *Canvas, from, to placedNode, edge Edge, bus int) {
	rx := from.x + from.w - 1
	ry := from.cy
	ly := to.cy
	headCol := to.x - 1
	canvas.junction(rx, ry, R)
	canvas.segH(ry, rx, bus)
	if ry == ly {
		canvas.segH(ry, bus, headCol)
	} else {
		canvas.segV(bus, ry, ly)
		canvas.segH(ly, bus, headCol)
	}
	if edge.HeadTo == HeadNone {
		canvas.addBits(headCol, ly, R, rcEdge)
	} else {
		canvas.set(headCol, ly, headGlyph(edge.HeadTo, "▶"), rcEdge)
	}
	if edge.HeadFrom != HeadNone {
		canvas.set(rx, ry, headGlyph(edge.HeadFrom, "◄"), rcEdge)
	}
	if edge.Label != "" {
		placeLabel(canvas, edge.Label, sat(ly, 1), bus+1)
	}
	if edge.CardFrom != "" {
		placeLabel(canvas, edge.CardFrom, sat(ry, 1), rx+1)
	}
	if edge.CardTo != "" {
		placeLabel(canvas, edge.CardTo, sat(ly, 1), sat(headCol, stringWidth(edge.CardTo)))
	}
}

// routeSkipLr routes a straight forward skip edge left-to-right.
func routeSkipLr(canvas *Canvas, from, to placedNode, edge Edge, bus int) {
	ry := from.cy
	ty := to.cy
	rx := from.x + from.w - 1
	headCol := to.x - 1
	canvas.junction(rx, ry, R)
	canvas.segH(ry, rx, bus)
	if ry != ty {
		canvas.segV(bus, ry, ty)
	}
	canvas.segH(ty, bus, headCol)
	if edge.HeadTo == HeadNone {
		canvas.addBits(headCol, ty, R, rcEdge)
	} else {
		canvas.set(headCol, ty, headGlyph(edge.HeadTo, "▶"), rcEdge)
	}
	if edge.HeadFrom != HeadNone {
		canvas.set(rx, ry, headGlyph(edge.HeadFrom, "◄"), rcEdge)
	}
	if text, ok := edgeText(edge); ok {
		placeLabel(canvas, text, sat(ty, 1), bus+1)
	}
}

// laneLabel is a lane label deferred until all routes land.
type laneLabel struct {
	// text is the padded label text.
	text string

	// y, lo, hi are the row and span of the label.
	y int

	// lo is the leftmost allowed start.
	lo int

	// hi is the rightmost allowed end.
	hi int
}

// routeBackLr routes a skip or back edge left-to-right through a lane.
func routeBackLr(canvas *Canvas, from, to placedNode, edge Edge, laneY int, laneLabels *[]laneLabel) {
	sx := from.cx
	sy := from.y + from.h - 1
	tx := to.cx
	ty := to.y + to.h - 1
	canvas.junction(sx, sy, D)
	canvas.segV(sx, sy, laneY)
	canvas.segH(laneY, sx, tx)
	canvas.segV(tx, laneY, ty+1)
	if edge.HeadTo == HeadNone {
		canvas.addBits(tx, ty+1, D, rcEdge)
	} else {
		canvas.set(tx, ty+1, headGlyph(edge.HeadTo, "▲"), rcEdge)
	}
	if edge.HeadFrom != HeadNone {
		canvas.set(sx, sy, headGlyph(edge.HeadFrom, "▲"), rcEdge)
	}
	if text, ok := edgeText(edge); ok {
		*laneLabels = append(*laneLabels, laneLabel{
			text: " " + fitLabel(text, MAX_LABEL) + " ",
			y:    laneY,
			lo:   minInt(sx, tx),
			hi:   maxInt(sx, tx),
		})
	}
}

// placeLaneLabels writes each lane label at the nearest free stretch.
func placeLaneLabels(canvas *Canvas, labels []laneLabel) {
	for _, lab := range labels {
		tw := stringWidth(lab.text)
		lastStart := lab.hi - 1 - tw
		if lastStart < lab.lo+1 || lab.y >= canvas.h {
			continue
		}
		clear := func(start int) bool {
			for x := start; x < start+tw; x++ {
				if x < 0 || x >= canvas.w || lab.y < 0 {
					return false
				}
				i := canvas.idx(x, lab.y)
				if canvas.occupied[i] == 1 {
					return false
				}
				if canvas.mask[i]&(U|D) != 0 {
					return false
				}
				if canvas.ch[i] != " " {
					return false
				}
			}
			return true
		}
		mid := minInt(maxInt(half(lab.lo+lab.hi)-half(tw), lab.lo+1), lastStart)
		at := mid
		for d := 0; ; d++ {
			left := mid - d
			right := mid + d
			if left < lab.lo+1 && right > lastStart {
				break
			}
			if left >= lab.lo+1 && clear(left) {
				at = left
				break
			}
			if right <= lastStart && clear(right) {
				at = right
				break
			}
		}
		drawTextOverEdges(canvas, lab.text, at, lab.y, rcEdgeLabel)
	}
}

// placeLabel writes an edge label stopping at the first occupied cell.
func placeLabel(canvas *Canvas, label string, row, startX int) {
	if row < 0 || row >= canvas.h {
		return
	}
	text := fitLabel(label, MAX_LABEL)
	x := startX
	for _, cl := range measured(text) {
		if cl.width == 0 {
			continue
		}
		if x+cl.width > canvas.w {
			break
		}
		blocked := false
		for k := 0; k < cl.width; k++ {
			if x+k < 0 {
				blocked = true
				break
			}
			i := canvas.idx(x+k, row)
			if canvas.ch[i] != " " || canvas.mask[i] != 0 || canvas.occupied[i] != 0 {
				blocked = true
			}
		}
		if blocked {
			break
		}
		canvas.set(x, row, cl.text, rcEdgeLabel)
		for k := 1; k < cl.width; k++ {
			canvas.set(x+k, row, CONT, rcEdgeLabel)
		}
		x += cl.width
	}
}

// EOF: "layout.go"
