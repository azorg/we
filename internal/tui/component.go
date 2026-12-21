// File: "component.go"

package tui

import (
	"sync"

	"github.com/azorg/we/pkg/markdown"
)

// Component is the TUI renderable contract (REQ-TUI-011): render one
// immutable slice of display lines for the given terminal width in columns.
type Component interface {
	// Render returns display lines fitted to width (ANSI/grapheme-aware).
	Render(width int) []string

	// Invalidate discards cached output after state changes.
	Invalidate()
}

// CachedComponent wraps a render callback with width-keyed output caching and
// explicit invalidation. Render always returns a copy so callers cannot mutate
// cached lines.
type CachedComponent struct {
	mu     sync.Mutex
	width  int
	lines  []string
	valid  bool
	render func(width int) []string
}

// NewCachedComponent creates a component backed by render.
func NewCachedComponent(render func(width int) []string) *CachedComponent {
	return &CachedComponent{render: render}
}

// Render returns cached lines for width, fitting each line to width with
// ANSI-aware truncation when needed.
func (c *CachedComponent) Render(width int) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if width < 0 {
		width = 0
	}
	if c.valid && c.width == width {
		return append([]string(nil), c.lines...)
	}
	var lines []string
	if c.render != nil {
		lines = c.render(width)
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if width > 0 && markdown.VisibleWidth(line) > width {
			line = markdown.Truncate(line, width)
		}
		out = append(out, line)
	}
	c.width = width
	c.lines = out
	c.valid = true
	return append([]string(nil), out...)
}

// Invalidate drops the cached render output.
func (c *CachedComponent) Invalidate() {
	c.mu.Lock()
	c.valid = false
	c.lines = nil
	c.mu.Unlock()
}

// EOF: "component.go"
