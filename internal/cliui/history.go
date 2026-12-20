// File: "history.go"

package cliui

import "strings"

// History is a bounded line-input history with draft preservation.
type History struct {
	entries  []string
	limit    int
	idx      int
	draft    string
	browsing bool
}

// NewHistory returns a history bounded to limit entries (default 100).
func NewHistory(limit int) *History {
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	return &History{limit: limit}
}

// Add appends line to the history, skipping empty/duplicate consecutive lines.
func (h *History) Add(line string) {
	if h == nil {
		return
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(line) == "" {
		return
	}
	if n := len(h.entries); n > 0 && h.entries[n-1] == line {
		h.Reset()
		return
	}
	h.entries = append(h.entries, line)
	if len(h.entries) > h.limit {
		h.entries = h.entries[len(h.entries)-h.limit:]
	}
	h.Reset()
}

// Prev moves to the previous history entry, preserving current as the draft
// when starting navigation.
func (h *History) Prev(current string) (string, bool) {
	if h == nil || len(h.entries) == 0 {
		return "", false
	}
	if !h.browsing {
		h.draft = current
		h.idx = len(h.entries)
		h.browsing = true
	}
	if h.idx <= 0 {
		return h.entries[0], false
	}
	h.idx--
	return h.entries[h.idx], true
}

// Next moves forward in history; past the newest entry it restores the draft.
func (h *History) Next() (string, bool) {
	if h == nil || !h.browsing {
		return "", false
	}
	h.idx++
	if h.idx >= len(h.entries) {
		draft := h.draft
		h.Reset()
		return draft, true
	}
	return h.entries[h.idx], true
}

// Reset leaves history browsing and clears the draft.
func (h *History) Reset() {
	if h == nil {
		return
	}
	h.idx = len(h.entries)
	h.draft = ""
	h.browsing = false
}

// Entries returns a copy of stored history entries (oldest first).
func (h *History) Entries() []string {
	if h == nil {
		return nil
	}
	return append([]string(nil), h.entries...)
}

// EOF: "history.go"
