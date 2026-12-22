// File: "layoutseq.go"

package mermaid

// SEQ_GAP is the minimum columns between adjacent lifelines.
const SEQ_GAP = 5

// noteAnchor is where a sequence note box sits.
type noteAnchor struct {
	// kind is anchorOver, anchorLeft or anchorRight.
	kind int

	// from and to are the participant range for `over`.
	from int

	// to is the range end for `over`.
	to int

	// at is the participant for `left of`/`right of`.
	at int
}

// Note anchor kinds.
const (
	// anchorOver centres a note between participants.
	anchorOver = iota

	// anchorLeft places a note left of a lifeline.
	anchorLeft

	// anchorRight places a note right of a lifeline.
	anchorRight
)

// seqItemKind selects the sequence item type.
type seqItemKind int

// Sequence item kinds.
const (
	// itemMessage is a message arrow.
	itemMessage seqItemKind = iota

	// itemNote is a note box.
	itemNote

	// itemDivider is a full-width block divider.
	itemDivider
)

// seqHead is a message arrowhead kind.
type seqHead int

// Message arrowhead kinds.
const (
	// seqArrow is a normal arrowhead.
	seqArrow seqHead = iota

	// seqCross is a cross arrowhead.
	seqCross
)

// seqItem is one ordered sequence item.
type seqItem struct {
	// kind is the item kind.
	kind seqItemKind

	// from and to are participant indices for messages.
	from int

	// to is the target participant.
	to int

	// text is the message/note/divider text, nil when absent.
	text *string

	// dashed marks a dashed message arrow.
	dashed bool

	// head is the message arrowhead kind.
	head seqHead

	// anchor is the note anchor for notes.
	anchor noteAnchor
}

// activation is a hot span of one lifeline.
type activation struct {
	// at is the participant index.
	at int

	// from is the activating item index.
	from int

	// to is the deactivating item index, or -1 while open.
	to int
}

// Sequence is the parsed sequence diagram model.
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

// newSequence returns an empty sequence model.
func newSequence() *Sequence {
	return &Sequence{Index: map[string]int{}}
}

// participant returns the index of id, creating it when new.
func (s *Sequence) participant(id string, label *string) (int, bool) {
	if existing, ok := s.Index[id]; ok {
		if label != nil {
			s.Labels[existing] = *label
		}
		return existing, true
	}
	if len(s.Labels) >= MAX_NODES {
		if s.Truncated == "" {
			s.Truncated = "participant cap (128) reached"
		}
		return -1, false
	}
	s.Index[id] = len(s.Labels)
	if label != nil {
		s.Labels = append(s.Labels, *label)
	} else {
		s.Labels = append(s.Labels, id)
	}
	return len(s.Labels) - 1, true
}

// pushItem appends an item unless the item cap is reached.
func (s *Sequence) pushItem(item seqItem) {
	if len(s.Items) >= MAX_EDGES {
		if s.Truncated == "" {
			s.Truncated = "item cap (512) reached"
		}
		return
	}
	s.Items = append(s.Items, item)
}

// drop records an unreadable statement unless truncated.
func (s *Sequence) drop(st string) {
	if s.Truncated == "" {
		s.Warnings = append(s.Warnings, `dropped, unreadable statement: "`+st+`"`)
	}
}

// activate opens an activation at item from.
func (s *Sequence) activate(at, from int) {
	s.Activations = append(s.Activations, activation{at: at, from: from, to: -1})
}

// deactivate closes the innermost open activation of at at item to.
func (s *Sequence) deactivate(at, to int) {
	for i := len(s.Activations) - 1; i >= 0; i-- {
		a := &s.Activations[i]
		if a.at == at && a.to == -1 {
			a.to = to
			return
		}
	}
}

// noteGeometry computes a note box position and width.
func noteGeometry(xs []int, anchor noteAnchor, textW int) (int, int) {
	if anchor.kind == anchorOver {
		center := half(xs[anchor.from] + xs[anchor.to])
		w := maxInt(xs[anchor.to]-xs[anchor.from]+5, textW+2*PAD+2)
		return sat(center, half(w)), w
	}
	w := textW + 2*PAD + 2
	if anchor.kind == anchorLeft {
		return sat(xs[anchor.at], 2+w-1), w
	}
	return xs[anchor.at] + 2, w
}

// itemTextW returns the text width of an optional item text.
func itemTextW(text *string) int {
	if text == nil {
		return 0
	}
	return stringWidth(*text)
}

// rowHeight returns the vertical rows an item occupies.
func rowHeight(item seqItem) int {
	switch item.kind {
	case itemNote:
		return 4
	case itemDivider:
		return 2
	}
	if item.from == item.to {
		return 4
	}
	if item.text != nil {
		return 3
	}
	return 2
}

// layoutSequence lays out a parsed sequence diagram.
func layoutSequence(seq *Sequence) *Canvas {
	n := len(seq.Labels)
	labels := make([]string, n)
	for i, l := range seq.Labels {
		labels[i] = fitLabel(l, WRAP_WIDTH)
	}
	boxW := make([]int, n)
	for i, l := range labels {
		boxW[i] = maxInt(1, stringWidth(l)) + 2*PAD + 2
	}
	const boxH = 3
	gaps := make([]int, maxInt(n-1, 0))
	for i := range gaps {
		gaps[i] = maxInt(SEQ_GAP, ceilHalf(boxW[i])+ceilHalf(boxW[i+1])+1)
	}

	var reqs []seqReq
	for _, item := range seq.Items {
		switch item.kind {
		case itemMessage:
			tw := itemTextW(item.text)
			if item.from != item.to {
				reqs = append(reqs, seqReq{minInt(item.from, item.to), maxInt(item.from, item.to), maxInt(tw+2, 4)})
			} else if item.from+1 < n {
				reqs = append(reqs, seqReq{item.from, item.from + 1, 5 + tw + 2})
			}
		case itemNote:
			tw := stringWidth(textValue(item.text))
			a := item.anchor
			if a.kind == anchorOver && a.from < a.to {
				reqs = append(reqs, seqReq{a.from, a.to, sat(tw, 1)})
			} else if a.kind == anchorOver {
				need := ceilHalf(tw+4) + 2
				if a.from > 0 {
					reqs = append(reqs, seqReq{a.from - 1, a.from, need})
				}
				if a.from+1 < n {
					reqs = append(reqs, seqReq{a.from, a.from + 1, need})
				}
			} else if a.kind == anchorLeft && a.at > 0 {
				reqs = append(reqs, seqReq{a.at - 1, a.at, tw + 7})
			} else if a.kind == anchorRight && a.at+1 < n {
				reqs = append(reqs, seqReq{a.at, a.at + 1, tw + 7})
			}
		}
	}
	// Narrowest spans first, so a wide requirement absorbs what they gave.
	sortReqBySpan(reqs)
	for _, rq := range reqs {
		cur := 0
		for i := rq.l; i < rq.r; i++ {
			cur += gaps[i]
		}
		if cur < rq.need {
			gaps[rq.r-1] += rq.need - cur
		}
	}

	xs := make([]int, n)
	xs[0] = half(boxW[0])
	for i := 1; i < n; i++ {
		xs[i] = xs[i-1] + gaps[i-1]
	}

	leftPad := 0
	for _, item := range seq.Items {
		if item.kind == itemNote && item.anchor.kind == anchorLeft && item.anchor.at == 0 {
			w := stringWidth(textValue(item.text)) + 2*PAD + 2
			leftPad = maxInt(leftPad, sat(w+1, xs[0]))
		}
	}
	if leftPad > 0 {
		for i := 0; i < n; i++ {
			xs[i] += leftPad
		}
	}

	canvasW := xs[n-1] + ceilHalf(boxW[n-1]) + 1
	for _, item := range seq.Items {
		switch item.kind {
		case itemMessage:
			if item.from == item.to {
				canvasW = maxInt(canvasW, xs[item.from]+5+itemTextW(item.text)+1)
			}
		case itemNote:
			gx, gw := noteGeometry(xs, item.anchor, stringWidth(textValue(item.text)))
			canvasW = maxInt(canvasW, gx+gw+1)
		case itemDivider:
			canvasW = maxInt(canvasW, stringWidth(textValue(item.text))+4)
		}
	}

	rows := make([]int, len(seq.Items))
	y := boxH + 1
	for i, item := range seq.Items {
		rows[i] = y
		y += rowHeight(item)
	}
	bottomTop := y
	canvasH := bottomTop + boxH
	if canvasW*canvasH > MAX_CANVAS_CELLS {
		return nil
	}
	canvas := newCanvas(canvasW, canvasH)

	for i := 0; i < n; i++ {
		for _, by := range []int{0, bottomTop} {
			drawBox(canvas, placedNode{x: sat(xs[i], half(boxW[i])), y: by, w: boxW[i], h: boxH}, []string{labels[i]}, ShapeRect, false)
		}
	}
	for k, item := range seq.Items {
		if item.kind != itemNote {
			continue
		}
		gx, gw := noteGeometry(xs, item.anchor, stringWidth(textValue(item.text)))
		drawBox(canvas, placedNode{x: gx, y: rows[k], w: gw, h: 3}, []string{textValue(item.text)}, ShapeRect, false)
	}
	for _, x := range xs {
		canvas.junction(x, boxH-1, D)
		canvas.segV(x, boxH, bottomTop-1)
		canvas.junction(x, bottomTop, U)
	}
	for k, item := range seq.Items {
		r := rows[k]
		switch item.kind {
		case itemMessage:
			drawSeqMessage(canvas, item, xs, r)
		case itemDivider:
			drawDivider(canvas, textValue(item.text), r, canvasW)
		}
	}

	startRow := func(k int) int {
		item := seq.Items[k]
		labeled := item.kind == itemMessage && item.from != item.to && item.text != nil
		if labeled {
			return rows[k] + 1
		}
		return rows[k]
	}
	endRow := func(k int) int {
		item := seq.Items[k]
		if item.kind == itemMessage && item.from == item.to {
			return rows[k] + 2
		}
		return startRow(k)
	}
	for _, a := range seq.Activations {
		y1 := bottomTop - 1
		if a.to != -1 {
			y1 = endRow(a.to)
		}
		for y := startRow(a.from); y <= y1; y++ {
			i := canvas.idx(xs[a.at], y)
			if canvas.mask[i] != 0 {
				canvas.ch[i] = "║"
			}
		}
	}
	canvas.finalizeMask()
	return canvas
}

// ceilHalf computes ceil(n/2).
func ceilHalf(n int) int {
	return (n + 1) / 2
}

// textValue returns the string behind an optional text pointer.
func textValue(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// seqReq is one "columns l..r together need at least need cells" requirement.
type seqReq struct {
	// l and r are the endpoint participant indices.
	l int

	// r is the right participant index.
	r int

	// need is the minimum cell span.
	need int
}

// sortReqBySpan orders requirements by ascending span width, stable.
func sortReqBySpan(reqs []seqReq) {
	// Insertion sort keeps the stable narrowest-first order; requirement
	// lists stay small (bounded by the edge cap).
	for i := 1; i < len(reqs); i++ {
		for j := i; j > 0 && reqs[j].r-reqs[j].l < reqs[j-1].r-reqs[j-1].l; j-- {
			reqs[j], reqs[j-1] = reqs[j-1], reqs[j]
		}
	}
}

// drawSeqMessage draws one message arrow or self-message stub.
func drawSeqMessage(canvas *Canvas, item seqItem, xs []int, r int) {
	lineCh := "─"
	if item.dashed {
		lineCh = "╌"
	}
	if item.from == item.to {
		x := xs[item.from]
		canvas.junction(x, r, R)
		canvas.set(x+1, r, lineCh, rcEdge)
		canvas.set(x+2, r, lineCh, rcEdge)
		canvas.set(x+3, r, "╮", rcEdge)
		canvas.set(x+3, r+1, "│", rcEdge)
		headCh := "◄"
		if item.head == seqCross {
			headCh = "×"
		}
		canvas.set(x+1, r+2, headCh, rcEdge)
		canvas.set(x+2, r+2, lineCh, rcEdge)
		canvas.set(x+3, r+2, "╯", rcEdge)
		if item.text != nil {
			drawTextOverEdges(canvas, *item.text, x+5, r+1, rcText)
		}
		return
	}
	x0 := xs[item.from]
	x1 := xs[item.to]
	rightward := x1 > x0
	arrowRow := r
	if item.text != nil {
		arrowRow = r + 1
	}
	lo := minInt(x0, x1)
	hi := maxInt(x0, x1)
	if rightward {
		canvas.junction(x0, arrowRow, R)
	} else {
		canvas.junction(x0, arrowRow, L)
	}
	for x := lo + 1; x < hi; x++ {
		canvas.set(x, arrowRow, lineCh, rcEdge)
	}
	headCh := "◄"
	if item.head == seqCross {
		headCh = "×"
	} else if rightward {
		headCh = "▶"
	}
	if rightward {
		canvas.set(x1-1, arrowRow, headCh, rcEdge)
	} else {
		canvas.set(x1+1, arrowRow, headCh, rcEdge)
	}
	if item.text != nil {
		span := hi - lo - 1
		t := fitLabel(*item.text, maxInt(1, span))
		drawTextOverEdges(canvas, t, lo+1+half(sat(span, stringWidth(t))), r, rcText)
	}
}

// drawDivider draws a full-width block divider rule.
func drawDivider(canvas *Canvas, text string, r, canvasW int) {
	for x := 0; x < canvasW; x++ {
		canvas.set(x, r, "─", rcEdge)
	}
	drawTextOverEdges(canvas, " "+fitLabel(text, sat(canvasW, 4))+" ", 2, r, rcEdgeLabel)
}

// EOF: "layoutseq.go"
