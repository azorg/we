// File: "history.go"

package cliui

import "strings"

// LineHistory is the input history contract used by the interactive line
// editor.
type LineHistory interface {
	// Add records a submitted line.
	Add(line string)

	// Prev returns the previous entry for the current line, preserving it as
	// the draft when navigation starts.
	Prev(current string) (string, bool)

	// Next returns the next entry or restores the draft past the newest entry.
	Next() (string, bool)

	// Reset leaves history browsing and clears the draft.
	Reset()
}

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

// IsCommandLine reports whether line is a slash-command input: its first
// non-space rune is "/".
func IsCommandLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "/")
}

// SplitHistory routes input between two independent histories: slash commands
// (first non-space rune "/") and all other lines (LLM/agent prompts).
// Navigation follows the stream selected by the current line so the two
// histories never mix; each stream keeps its own cursor and draft.
type SplitHistory struct {
	prompt  *History
	command *History
	active  *History
}

// NewSplitHistory returns a split history bounded to limit entries per stream
// (default 100).
func NewSplitHistory(limit int) *SplitHistory {
	return &SplitHistory{prompt: NewHistory(limit), command: NewHistory(limit)}
}

// Prompt returns the history stream for non-command prompts.
func (h *SplitHistory) Prompt() *History {
	if h == nil {
		return nil
	}
	return h.prompt
}

// Command returns the history stream for slash commands.
func (h *SplitHistory) Command() *History {
	if h == nil {
		return nil
	}
	return h.command
}

// Add records line in the stream selected by its kind and ends browsing in
// the other stream.
func (h *SplitHistory) Add(line string) {
	if h == nil {
		return
	}
	if strings.TrimSpace(strings.TrimRight(line, "\r\n")) == "" {
		return
	}
	target := h.prompt
	other := h.command
	if IsCommandLine(line) {
		target, other = h.command, h.prompt
	}
	other.Reset()
	target.Add(line)
	h.active = nil
}

// Prev returns the previous entry of the stream selected by current.
func (h *SplitHistory) Prev(current string) (string, bool) {
	if h == nil {
		return "", false
	}
	target := h.prompt
	if IsCommandLine(current) {
		target = h.command
	}
	if h.active != nil && h.active != target {
		h.active.Reset()
	}
	h.active = target
	return target.Prev(current)
}

// Next returns the next entry of the stream being browsed, if any.
func (h *SplitHistory) Next() (string, bool) {
	if h == nil || h.active == nil {
		return "", false
	}
	return h.active.Next()
}

// NextFor returns the next entry of the stream selected by current, resetting
// browsing in the other stream so a slash line never advances prompt history
// and a prompt line never advances command history.
func (h *SplitHistory) NextFor(current string) (string, bool) {
	if h == nil {
		return "", false
	}
	target, other := h.prompt, h.command
	if IsCommandLine(current) {
		target, other = h.command, h.prompt
	}
	if h.active != nil && h.active != target {
		h.active.Reset()
	}
	other.Reset()
	h.active = target
	return target.Next()
}

// Reset leaves history browsing in both streams.
func (h *SplitHistory) Reset() {
	if h == nil {
		return
	}
	h.prompt.Reset()
	h.command.Reset()
	h.active = nil
}

// EOF: "history.go"
