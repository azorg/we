// File: "custom_overlay.go"

package tui

import (
	"sort"
	"strings"
	"sync"

	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/textwidth"
)

// OverlaySpec describes a custom component/overlay registered by an
// extension (REQ-TUI-018): anchor, width/height, margin, visibility and
// whether it blocks input behind it.
type OverlaySpec struct {
	// ID is the unique overlay identifier.
	ID string

	// Anchor is center, top-left, top-right, bottom-left, bottom-right,
	// top, bottom, left, right (default center).
	Anchor string

	// Width and Height are in terminal cells (0 = auto from content).
	Width  int
	Height int

	// Margin is the distance in cells from the anchored screen edge.
	Margin int

	// Visible controls whether the overlay is rendered.
	Visible bool

	// Blocked marks the overlay as blocking input/focus for layers below.
	Blocked bool

	// Content are the raw display lines (already sanitized by the host).
	Content []string
}

// OverlayRegistry stores extension overlays in z-order (last wins).
type OverlayRegistry struct {
	mu    sync.Mutex
	items map[string]OverlaySpec
	order []string
}

// NewOverlayRegistry returns an empty overlay registry.
func NewOverlayRegistry() *OverlayRegistry {
	return &OverlayRegistry{items: map[string]OverlaySpec{}}
}

// Set adds or replaces an overlay (moving it to the top of the z-order).
func (r *OverlayRegistry) Set(spec OverlaySpec) {
	if r == nil || strings.TrimSpace(spec.ID) == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.items == nil {
		r.items = map[string]OverlaySpec{}
	}
	if _, exists := r.items[spec.ID]; exists {
		for i, id := range r.order {
			if id == spec.ID {
				r.order = append(r.order[:i], r.order[i+1:]...)
				break
			}
		}
	}
	r.items[spec.ID] = spec
	r.order = append(r.order, spec.ID)
}

// Remove deletes one overlay by ID.
func (r *OverlayRegistry) Remove(id string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[id]; !ok {
		return
	}
	delete(r.items, id)
	for i, item := range r.order {
		if item == id {
			r.order = append(r.order[:i], r.order[i+1:]...)
			break
		}
	}
}

// Clear removes all overlays.
func (r *OverlayRegistry) Clear() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = map[string]OverlaySpec{}
	r.order = nil
}

// List returns overlays in z-order (oldest to newest).
func (r *OverlayRegistry) List() []OverlaySpec {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]OverlaySpec, 0, len(r.order))
	for _, id := range r.order {
		if spec, ok := r.items[id]; ok {
			out = append(out, spec)
		}
	}
	return out
}

// Active returns visible overlays in z-order.
func (r *OverlayRegistry) Active() []OverlaySpec {
	all := r.List()
	out := make([]OverlaySpec, 0, len(all))
	for _, spec := range all {
		if spec.Visible {
			out = append(out, spec)
		}
	}
	return out
}

// Blocking reports whether any visible overlay blocks input.
func (r *OverlayRegistry) Blocking() bool {
	for _, spec := range r.Active() {
		if spec.Blocked {
			return true
		}
	}
	return false
}

// ComputeOverlayRect computes the 1-based screen rectangle (x, y, w, h) for a
// spec on a cols x rows terminal. Coordinates are clamped to the screen.
func ComputeOverlayRect(spec OverlaySpec, cols, rows int) (x, y, w, h int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	contentW := 0
	for _, line := range spec.Content {
		if vw := markdown.VisibleWidth(line); vw > contentW {
			contentW = vw
		}
	}
	w = spec.Width
	if w <= 0 {
		w = contentW + 4 // borders + padding
	}
	h = spec.Height
	if h <= 0 {
		h = len(spec.Content) + 2
	}
	if w < 4 {
		w = 4
	}
	if h < 3 {
		h = 3
	}
	if w > cols {
		w = cols
	}
	if h > rows {
		h = rows
	}
	margin := spec.Margin
	if margin < 0 {
		margin = 0
	}
	anchor := strings.ToLower(strings.TrimSpace(spec.Anchor))
	if anchor == "" {
		anchor = "center"
	}
	leftAligned := anchor == "left" || strings.HasSuffix(anchor, "-left")
	rightAligned := anchor == "right" || strings.HasSuffix(anchor, "-right")
	topAligned := anchor == "top" || strings.HasPrefix(anchor, "top-")
	bottomAligned := anchor == "bottom" || strings.HasPrefix(anchor, "bottom-")
	switch anchor {
	case "left":
		topAligned, bottomAligned = false, false
	case "right":
		topAligned, bottomAligned = false, false
	}
	switch {
	case leftAligned:
		x = margin + 1
	case rightAligned:
		x = cols - w - margin + 1
	default:
		x = (cols-w)/2 + 1
	}
	switch {
	case topAligned:
		y = margin + 1
	case bottomAligned:
		y = rows - h - margin + 1
	default:
		y = (rows-h)/2 + 1
	}
	if x < 1 {
		x = 1
	}
	if y < 1 {
		y = 1
	}
	if x+w-1 > cols {
		x = cols - w + 1
	}
	if y+h-1 > rows {
		y = rows - h + 1
	}
	if x < 1 {
		x = 1
	}
	if y < 1 {
		y = 1
	}
	return x, y, w, h
}

// RenderOverlayBox draws a bordered overlay box sized w x h with content.
func RenderOverlayBox(spec OverlaySpec, cols, rows int, colors bool, borderColor string) ([]string, int, int) {
	x, y, w, h := ComputeOverlayRect(spec, cols, rows)
	lines := make([]string, 0, h)
	paint := func(s string) string {
		if !colors || borderColor == "" {
			return s
		}
		return Paint(s, borderColor, true)
	}
	top := "┌" + strings.Repeat("─", w-2) + "┐"
	lines = append(lines, paint(top))
	inner := h - 2
	for i := 0; i < inner; i++ {
		text := ""
		if i < len(spec.Content) {
			text = spec.Content[i]
		}
		text = sanitize(text)
		if markdown.VisibleWidth(text) > w-4 {
			text = markdown.Truncate(text, w-4)
		}
		pad := w - 4 - markdown.VisibleWidth(text)
		if pad < 0 {
			pad = 0
		}
		line := "│ " + text + strings.Repeat(" ", pad) + " │"
		lines = append(lines, line)
	}
	bottom := "└" + strings.Repeat("─", w-2) + "┘"
	lines = append(lines, paint(bottom))
	return lines, x, y
}

// OverlayIDs returns sorted overlay IDs (for deterministic diagnostics).
func (r *OverlayRegistry) OverlayIDs() []string {
	all := r.List()
	ids := make([]string, 0, len(all))
	for _, spec := range all {
		ids = append(ids, spec.ID)
	}
	sort.Strings(ids)
	return ids
}

// EOF: "custom_overlay.go"

// composeOverlayLine replaces columns [startCol, startCol+len(box)) of base
// with box content in visible cells, preserving the row width limit.
func composeOverlayLine(base, box string, startCol, cols int) string {
	// Inline image rows carry terminal graphics escapes, not text: compositing
	// an overlay onto them would corrupt the sequence (D-148).
	if isTerminalImageRow(base) {
		return base
	}
	if startCol < 0 {
		startCol = 0
	}
	if cols < 1 {
		cols = 1
	}
	// Clear either half of a wide glyph intersected by the overlay edge.
	base = string(visibleLineRunes(base))
	box = string(visibleLineRunes(box))
	startCol = min(startCol, cols)
	left := ""
	if startCol > 0 {
		left = textwidth.Truncate(base, startCol)
	}
	left += strings.Repeat(" ", startCol-textwidth.Width(left))
	end := startCol + textwidth.Width(box)
	col := 0
	for len(base) > 0 && col < end {
		n, w := textwidth.Next(base)
		base = base[n:]
		col += w
	}
	if col > end {
		base = strings.Repeat(" ", col-end) + base
	}
	return textwidth.Truncate(left+box+base, cols)
}
