// File: "cycle.go"

package cliui

import "strings"

// CompletionCycle tracks one TAB/Shift+TAB cycle over candidate strings for a
// stable prefix. Candidate order is preserved; repeated TAB wraps around and
// never appends a space or closes the menu.
type CompletionCycle struct {
	prefix  string
	matches []string
	idx     int
}

// Reset clears the current cycle state.
func (c *CompletionCycle) Reset() {
	if c == nil {
		return
	}
	c.prefix = ""
	c.matches = nil
	c.idx = 0
}

// Next advances the cycle by delta (+1 for TAB, -1 for Shift+TAB) over
// candidates matching prefix. When prefix differs from the previous cycle the
// match list is rebuilt from items (case-insensitive prefix match, original
// order). It returns the accepted candidate, its 1-based position, total count
// and whether a candidate exists.
func (c *CompletionCycle) Next(prefix string, items []string, delta int) (string, int, int, bool) {
	if c == nil {
		return "", 0, 0, false
	}
	if delta == 0 {
		delta = 1
	}
	if prefix != c.prefix || len(c.matches) == 0 && c.prefix == "" {
		c.prefix = prefix
		c.matches = nil
		c.idx = 0
		low := strings.ToLower(prefix)
		for _, item := range items {
			if low == "" || strings.HasPrefix(strings.ToLower(item), low) {
				c.matches = append(c.matches, item)
			}
		}
		if len(c.matches) == 0 {
			return "", 0, 0, false
		}
		c.idx = 0
		if delta < 0 {
			c.idx = len(c.matches) - 1
		}
		return c.matches[c.idx], c.idx + 1, len(c.matches), true
	}
	if len(c.matches) == 0 {
		return "", 0, 0, false
	}
	c.idx = (c.idx + delta + len(c.matches)) % len(c.matches)
	return c.matches[c.idx], c.idx + 1, len(c.matches), true
}

// Position returns the current 1-based candidate index and total count.
func (c *CompletionCycle) Position() (int, int) {
	if c == nil || len(c.matches) == 0 {
		return 0, 0
	}
	return c.idx + 1, len(c.matches)
}

// EOF: "cycle.go"
