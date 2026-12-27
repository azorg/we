// File: "subagent.go"

package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/bytesize"
	"github.com/azorg/we/pkg/markdown"
)

const (
	// maxSubagentTranscriptLines bounds the in-memory transcript buffer kept
	// for each subagent (SPEC-T §2.1.9, ADR-0026 §3.7).
	maxSubagentTranscriptLines = 2000

	// maxSubagentStreamBytes bounds the live streaming tail kept before it is
	// flushed into the bounded transcript, so a subagent cannot grow memory
	// without limit before turn_end.
	maxSubagentStreamBytes = 256 * 1024

	// maxClosedSubagentHistory bounds the in-session closed-tab history kept
	// for the current turn (option C', D-160); the oldest closed entries are
	// dropped first.
	maxClosedSubagentHistory = 32
)

// subagentViewLine is one logical transcript line shown on a subagent tab.
type subagentViewLine struct {
	text  string
	group string
}

// subagentState holds the live observation state of one subagent run.
type subagentState struct {
	info            core.SubagentInfo
	usage           core.Usage
	liveUsage       core.Usage
	liveContext     int
	lines           []string
	toolEntries     []toolEntry
	streamText      string
	streamThinking  string
	lastTool        string
	startedAt       time.Time
	finishedAt      time.Time
	providerRetryAt time.Time
	tps             tokenRateTracker
	closed          bool
	closedSeq       uint64
}

// tabHitZone is one clickable tab item on the subagent tab bar.
type tabHitZone struct {
	Row   int
	Col   int
	Width int
	ID    string
}

func (s *session) subagentByID(id string) *subagentState {
	if s.subagents == nil || id == "" {
		return nil
	}
	return s.subagents[id]
}

// resetSubagents drops all subagent observation state for the next main turn.
func (s *session) resetSubagents() {
	if s.observing != "" {
		s.resetScrollFollow()
	}
	s.subagents = nil
	s.subagentOrder = nil
	s.subClosedSeq = 0
	s.observing = ""
	s.subPrompt = promptPanel{}
	s.subCloseHintRow, s.subCloseHintCol, s.subCloseHintWidth = 0, 0, 0
	s.subBadgeRow, s.subBadgeCol, s.subBadgeWidth = 0, 0, 0
	s.subBadgeFooterLine = 0
	s.tabHits = nil
	if s.picker == "subagents" {
		s.picker = ""
		s.pickerSubagentIDs = nil
		s.pickerItems = nil
		s.pickerIdx = 0
		s.pickerNotice = ""
	}
}

// activeSubagentIDs returns the open (not closed) subagent ids in stable order.
func (s *session) activeSubagentIDs() []string {
	out := make([]string, 0, len(s.subagentOrder))
	for _, id := range s.subagentOrder {
		if st := s.subagentByID(id); st != nil && !st.closed {
			out = append(out, id)
		}
	}
	return out
}

// activeSubagentCount returns the number of open subagent tabs.
func (s *session) activeSubagentCount() int {
	n := 0
	for _, id := range s.subagentOrder {
		if st := s.subagentByID(id); st != nil && !st.closed {
			n++
		}
	}
	return n
}

// hasSubagentTabs reports whether an open subagent tab or an observation view
// exists. Closed history entries alone do not show the tab bar or badge
// (option C', D-160).
func (s *session) hasSubagentTabs() bool {
	return s.observing != "" || s.activeSubagentCount() > 0
}

// closedSubagentCount returns the number of closed history entries.
func (s *session) closedSubagentCount() int {
	n := 0
	for _, id := range s.subagentOrder {
		if st := s.subagentByID(id); st != nil && st.closed {
			n++
		}
	}
	return n
}

// subagentIDWithin reports whether id is root or a nested subagent of root.
func subagentIDWithin(id, root string) bool {
	return id == root || strings.HasPrefix(id, root+".")
}

func (s *session) ensureSubagent(id string) *subagentState {
	if s.subagents == nil {
		s.subagents = map[string]*subagentState{}
	}
	st := s.subagents[id]
	if st != nil {
		return st
	}
	st = &subagentState{info: core.SubagentInfo{ID: id}}
	s.subagents[id] = st
	for _, existing := range s.subagentOrder {
		if existing == id {
			return st
		}
	}
	// Keep a stable order independent of parallel event arrival: ids are
	// assigned in tool-call order (s1, s2, ...; nested s1.1).
	pos := len(s.subagentOrder)
	for i, existing := range s.subagentOrder {
		if subagentIDLess(id, existing) {
			pos = i
			break
		}
	}
	s.subagentOrder = append(s.subagentOrder, "")
	copy(s.subagentOrder[pos+1:], s.subagentOrder[pos:])
	s.subagentOrder[pos] = id
	return st
}

// subagentIDLess compares identifiers numerically per dot segment so s2 sorts
// before s10 and s1.1 sorts between s1 and s2.
func subagentIDLess(a, b string) bool {
	as := strings.Split(strings.TrimPrefix(a, "s"), ".")
	bs := strings.Split(strings.TrimPrefix(b, "s"), ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			if an != bn {
				return an < bn
			}
			continue
		}
		if as[i] != bs[i] {
			return as[i] < bs[i]
		}
	}
	return len(as) < len(bs)
}

func (st *subagentState) appendLines(lines ...string) {
	for _, line := range lines {
		st.lines = append(st.lines, sanitize(line))
	}
	if extra := len(st.lines) - maxSubagentTranscriptLines; extra > 0 {
		st.lines = append([]string(nil), st.lines[extra:]...)
	}
}

func (s *session) flushSubagentToolEntries(st *subagentState) {
	for _, e := range st.toolEntries {
		st.appendLines(s.renderToolEntry(e)...)
	}
	st.toolEntries = nil
}

func (s *session) flushSubagentThinking(st *subagentState) {
	text := strings.TrimRight(st.streamThinking, "\n")
	st.streamThinking = ""
	if strings.TrimSpace(text) == "" {
		return
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i == 0 {
			st.appendLines("thinking: " + line)
			continue
		}
		st.appendLines("  " + line)
	}
}

func (s *session) flushSubagentStreamText(st *subagentState, fallback string) {
	text := st.streamText
	if strings.TrimSpace(text) == "" {
		text = fallback
	}
	st.streamText = ""
	if strings.TrimSpace(text) == "" {
		return
	}
	st.appendLines(strings.Split(strings.TrimRight(text, "\n"), "\n")...)
}

func (s *session) flushSubagentStreams(st *subagentState, fallback string) {
	s.flushSubagentToolEntries(st)
	s.flushSubagentThinking(st)
	s.flushSubagentStreamText(st, fallback)
}

// appendSubagentStreamDelta appends a streaming delta and flushes the buffer
// into the bounded transcript before it can grow past the live byte cap.
func (s *session) appendSubagentStreamDelta(st *subagentState, delta string, thinking bool) {
	if thinking {
		st.streamThinking += delta
		if len(st.streamThinking) > maxSubagentStreamBytes {
			s.flushSubagentThinking(st)
		}
		return
	}
	st.streamText += delta
	if len(st.streamText) > maxSubagentStreamBytes {
		s.flushSubagentStreamText(st, "")
	}
}

// subagentTranscriptLines builds the logical lines shown on a subagent tab.
// The same sequence is used for rendering and transcript search so search
// matches and highlighting stay consistent (REQ-TUI-032, SPEC-T §2.1.9 г).
func (s *session) subagentTranscriptLines(st *subagentState, hiddenThinkingText string) []subagentViewLine {
	if st == nil {
		return nil
	}
	out := make([]subagentViewLine, 0, len(st.lines)+len(st.toolEntries))
	for _, line := range st.lines {
		out = append(out, subagentViewLine{text: line})
	}
	for _, e := range st.toolEntries {
		for _, line := range s.renderToolEntry(e) {
			out = append(out, subagentViewLine{text: line, group: "intermediate"})
		}
	}
	if strings.TrimSpace(st.streamThinking) != "" && !s.hideThinking {
		tlines := strings.Split(strings.TrimSpace(st.streamThinking), "\n")
		if !s.thinkingExpanded && len(tlines) > 4 {
			hidden := len(tlines) - 4
			tlines = append(tlines[:4], fmt.Sprintf("... %d more lines (Ctrl+T to expand)", hidden))
		}
		label := "thinking:"
		if hiddenThinkingText != "" {
			label = hiddenThinkingText
		}
		for i, line := range tlines {
			text := line
			if i == 0 {
				text = label + " " + line
			}
			out = append(out, subagentViewLine{text: text, group: "intermediate"})
		}
	}
	if st.streamText != "" {
		for _, line := range strings.Split(strings.TrimRight(st.streamText, "\n"), "\n") {
			out = append(out, subagentViewLine{text: line, group: "assistant"})
		}
	}
	return out
}

// searchSourceLines returns the logical lines searched by the transcript
// search overlay for the active tab.
func (s *session) searchSourceLines() []string {
	if st := s.subagentByID(s.observing); st != nil {
		view := s.subagentTranscriptLines(st, "")
		out := make([]string, 0, len(view))
		for _, line := range view {
			out = append(out, line.text)
		}
		return out
	}
	return s.transcript
}

// handleSubagentEvent applies one tagged subagent event to the observation
// state and keeps an open picker live (REQ-AGENT-005, REQ-TUI-030..032).
func (s *session) handleSubagentEvent(ev core.Event) {
	id := ev.AgentID
	if ev.Subagent != nil && strings.TrimSpace(ev.Subagent.ID) != "" {
		id = ev.Subagent.ID
	}
	if id == "" {
		return
	}
	now := time.Now()
	st := s.ensureSubagent(id)
	if st.startedAt.IsZero() {
		st.startedAt = now
	}
	switch ev.Type {
	case core.EventSubagentStart:
		if ev.Subagent != nil {
			st.info = *ev.Subagent
			st.info.ID = id
			st.usage = ev.Subagent.Usage
		}
		if ev.AgentRole != "" && strings.TrimSpace(st.info.Role) == "" {
			st.info.Role = ev.AgentRole
		}
		if strings.TrimSpace(st.info.Status) == "" {
			st.info.Status = "running"
		}
		st.appendLines(fmt.Sprintf("[subagent] %s %s", id, st.info.Status))
	case core.EventRetry:
		if ev.RetryPhase == core.ProviderResumePhase {
			st.providerRetryAt = now.Add(time.Duration(ev.DelayMs) * time.Millisecond)
		}
	case core.EventRetryReady:
		st.providerRetryAt = time.Time{}
	case core.EventSubagentEnd:
		st.providerRetryAt = time.Time{}
		s.flushSubagentStreams(st, ev.Delta)
		if ev.Subagent != nil {
			prevPrompt := st.info.Prompt
			st.info = *ev.Subagent
			st.info.ID = id
			if st.info.Prompt == "" {
				st.info.Prompt = prevPrompt
			}
			st.usage = ev.Subagent.Usage
		}
		if ev.AgentRole != "" && strings.TrimSpace(st.info.Role) == "" {
			st.info.Role = ev.AgentRole
		}
		if strings.TrimSpace(st.info.Status) == "" {
			st.info.Status = "done"
		}
		st.finishedAt = now
		st.appendLines(fmt.Sprintf("[subagent] %s %s", id, st.info.Status))
	case core.EventTextDelta:
		s.appendSubagentStreamDelta(st, ev.Delta, false)
		st.tps.AddBytes(now, len([]byte(ev.Delta)), s.tpsWindow())
	case core.EventThinkingDelta:
		s.appendSubagentStreamDelta(st, ev.Delta, true)
		st.tps.AddBytes(now, len([]byte(ev.Delta)), s.tpsWindow())
	case core.EventToolStart:
		s.flushSubagentThinking(st)
		s.flushSubagentStreamText(st, "")
		st.lastTool = ev.Tool
		st.toolEntries = append(st.toolEntries, toolEntry{Name: ev.Tool, Input: s.decodeToolInputForDisplay(ev.Input), Running: true, Start: now})
	case core.EventToolEnd:
		updated := false
		for i := len(st.toolEntries) - 1; i >= 0; i-- {
			e := &st.toolEntries[i]
			if e.Name == ev.Tool && e.Running {
				e.Output = s.unmaskForDisplay(ev.Output)
				e.IsError = ev.IsError
				e.Running = false
				if ev.DurationMs > 0 {
					e.Duration = time.Duration(ev.DurationMs) * time.Millisecond
				} else {
					e.Duration = time.Since(e.Start)
				}
				updated = true
				break
			}
		}
		if !updated {
			e := toolEntry{Name: ev.Tool, Output: s.unmaskForDisplay(ev.Output), IsError: ev.IsError, Duration: time.Duration(ev.DurationMs) * time.Millisecond}
			st.toolEntries = append(st.toolEntries, e)
		}
	case core.EventTurnEnd:
		st.providerRetryAt = time.Time{}
		s.flushSubagentStreams(st, ev.Delta)
		if st.info.Status == "" || st.info.Status == "running" {
			st.info.Step++
		}
	case core.EventUsage:
		st.usage = ev.Usage
		st.info.Usage = ev.Usage
		st.noteUsage(ev.Usage)
	case core.EventCompact:
		st.liveContext = 0
	}
	if s.picker == "subagents" {
		s.refreshSubagentPicker("")
	}
}

// subagentTerminalStatus reports whether a subagent has fully finished and
// its observation tab may be closed (REQ-TUI-036).
func subagentTerminalStatus(status string) bool {
	switch status {
	case "done", "error", "timeout", "aborted":
		return true
	}
	return false
}

// subagentTabClosable reports whether the subagent tab and its nested
// descendants are all in a terminal status.
func (s *session) subagentTabClosable(id string) bool {
	st := s.subagentByID(id)
	if st == nil || st.closed || !subagentTerminalStatus(subagentStatus(st)) {
		return false
	}
	for _, other := range s.subagentOrder {
		if !strings.HasPrefix(other, id+".") {
			continue
		}
		ost := s.subagentByID(other)
		if ost != nil && !subagentTerminalStatus(subagentStatus(ost)) {
			return false
		}
	}
	return true
}

// closeSubagentTab closes one finished subagent tab (and its finished nested
// descendants) and keeps it as closed in-session history for the picker
// instead of deleting it (REQ-TUI-036, option C', D-160).
func (s *session) closeSubagentTab(id string) bool {
	if id == "" || !s.subagentTabClosable(id) {
		return false
	}
	marked := false
	for _, existing := range s.subagentOrder {
		if existing != id && !strings.HasPrefix(existing, id+".") {
			continue
		}
		st := s.subagentByID(existing)
		if st == nil || st.closed {
			continue
		}
		s.subClosedSeq++
		st.closed = true
		st.closedSeq = s.subClosedSeq
		marked = true
	}
	if !marked {
		return false
	}
	if s.observing != "" && subagentIDWithin(s.observing, id) {
		s.observing = ""
		s.resetScrollFollow()
		if s.searchOpen {
			s.searchIdx = 0
			s.updateSearchMatches()
		}
	}
	if s.activeSubagentCount() == 0 {
		s.subPrompt = promptPanel{}
	}
	s.trimClosedSubagentHistory()
	if s.picker == "subagents" {
		s.refreshSubagentPicker("")
	}
	return true
}

// removeSubagentIDs deletes subagent ids (and, with descendants, their nested
// entries) from the observation state and keeps the order of the rest.
func (s *session) removeSubagentIDs(ids map[string]bool, descendants bool) bool {
	kept := make([]string, 0, len(s.subagentOrder))
	removed := false
	droppedObserved := false
	for _, existing := range s.subagentOrder {
		drop := ids[existing]
		if !drop && descendants {
			for root := range ids {
				if subagentIDWithin(existing, root) {
					drop = true
					break
				}
			}
		}
		if !drop {
			kept = append(kept, existing)
			continue
		}
		delete(s.subagents, existing)
		if s.observing != "" && subagentIDWithin(s.observing, existing) {
			droppedObserved = true
		}
		removed = true
	}
	if !removed {
		return false
	}
	s.subagentOrder = kept
	if droppedObserved {
		s.observing = ""
		s.resetScrollFollow()
		if s.searchOpen {
			s.searchIdx = 0
			s.updateSearchMatches()
		}
	}
	if s.activeSubagentCount() == 0 {
		s.subPrompt = promptPanel{}
	}
	if s.picker == "subagents" {
		s.refreshSubagentPicker("")
	}
	return true
}

// dropClosedSubagent permanently drops a closed history entry and its closed
// nested entries from the in-session list (REQ-TUI-036, option C', D-160).
func (s *session) dropClosedSubagent(id string) bool {
	st := s.subagentByID(id)
	if st == nil || !st.closed {
		return false
	}
	return s.removeSubagentIDs(map[string]bool{id: true}, true)
}

// trimClosedSubagentHistory enforces the closed history cap, dropping the
// oldest closed entries first (bounded memory).
func (s *session) trimClosedSubagentHistory() {
	for s.closedSubagentCount() > maxClosedSubagentHistory {
		oldestID := ""
		var oldestSeq uint64
		for _, id := range s.subagentOrder {
			st := s.subagentByID(id)
			if st == nil || !st.closed {
				continue
			}
			if oldestID == "" || st.closedSeq < oldestSeq {
				oldestID = id
				oldestSeq = st.closedSeq
			}
		}
		if oldestID == "" || !s.dropClosedSubagent(oldestID) {
			return
		}
	}
}

// closeActiveSubagentTab closes the observed finished subagent tab (a closed
// history entry is dropped permanently), or, on the main tab, every finished
// open subagent tab (REQ-TUI-036, option C', D-160).
func (s *session) closeActiveSubagentTab() bool {
	if s.observing != "" {
		if st := s.subagentByID(s.observing); st != nil && st.closed {
			return s.dropClosedSubagent(s.observing)
		}
		return s.closeSubagentTab(s.observing)
	}
	closed := false
	for _, id := range s.activeSubagentIDs() {
		if s.closeSubagentTab(id) {
			closed = true
		}
	}
	return closed
}

// copyPromptTarget returns the subagent whose task prompt is copied: the
// picker selection when the picker is open, otherwise the observed tab
// (REQ-TUI-043, option C', D-160).
func (s *session) copyPromptTarget() *subagentState {
	if s.picker == "subagents" {
		if s.pickerIdx >= 0 && s.pickerIdx < len(s.pickerSubagentIDs) {
			return s.subagentByID(s.pickerSubagentIDs[s.pickerIdx])
		}
		return nil
	}
	if s.observing != "" {
		return s.subagentByID(s.observing)
	}
	return nil
}

// handleCopySubagentPrompt copies the subagent task prompt through the
// shared clipboard chain (native utility or OSC 52) and returns the user
// confirmation message (REQ-TUI-043, option C', D-160). The local prompt is
// decoded for the user's clipboard (D-172).
func (s *session) handleCopySubagentPrompt() string {
	st := s.copyPromptTarget()
	if st == nil {
		return "copy: no subagent selected"
	}
	prompt := s.unmaskForDisplay(st.info.Prompt)
	if strings.TrimSpace(prompt) == "" {
		return "copy: subagent prompt is empty"
	}
	if !s.rawMode {
		return "copy: clipboard copy is available in TUI raw mode; use /export in line mode"
	}
	res, err := s.copyToClipboardResult(prompt)
	if err != nil {
		return "copy: " + err.Error()
	}
	if res.Native {
		return "copied subagent prompt"
	}
	return "copied subagent prompt (OSC 52)"
}

// subagentPromptContentLines renders the subagent task prompt for the prompt
// panel (REQ-TUI-035), sharing the history renderer with the main panel
// (REQ-TUI-042). A single task prompt has no numbering and the full text is
// returned (scrolling happens in the panel window).
func (s *session) subagentPromptContentLines(st *subagentState, cols int) []string {
	prompt := ""
	if st != nil {
		prompt = s.unmaskForDisplay(st.info.Prompt)
	}
	if strings.TrimSpace(prompt) == "" {
		return []string{"(no prompt)"}
	}
	return promptPanelHistoryLines([]string{prompt}, cols)
}

func (s *session) subagentRunningCount() int {
	n := 0
	for _, id := range s.subagentOrder {
		st := s.subagentByID(id)
		if st != nil && st.info.Status == "running" {
			n++
		}
	}
	return n
}

func subagentStatus(st *subagentState) string {
	status := strings.TrimSpace(st.info.Status)
	if status == "" {
		return "running"
	}
	return status
}

// subagentDisplayStatus returns the status rendered in the picker and the
// observation footer: closed history entries show closed (option C', D-160).
func subagentDisplayStatus(st *subagentState) string {
	if st != nil && st.closed {
		return "closed"
	}
	return subagentStatus(st)
}

func subagentRole(st *subagentState) string {
	role := strings.TrimSpace(st.info.Role)
	if role == "" {
		return "-"
	}
	return role
}

func subagentGlyph(status string) string {
	switch status {
	case "running":
		return "●"
	case "done":
		return "✓"
	case "error", "timeout":
		return "✗"
	default:
		return "○"
	}
}

func (s *session) subagentStatusColor(status string) string {
	switch status {
	case "running":
		return s.theme.Accent
	case "done":
		return s.theme.Success
	case "error", "timeout":
		return s.theme.Error
	case "closed":
		return s.theme.Muted
	default:
		return s.theme.Muted
	}
}

func formatSubagentElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	if total < 3600 {
		return fmt.Sprintf("%d:%02d", total/60, total%60)
	}
	return fmt.Sprintf("%d:%02d:%02d", total/3600, (total%3600)/60, total%60)
}

func subagentElapsed(st *subagentState, now time.Time) time.Duration {
	switch {
	case !st.startedAt.IsZero() && !st.finishedAt.IsZero():
		return st.finishedAt.Sub(st.startedAt)
	case !st.startedAt.IsZero():
		return now.Sub(st.startedAt)
	case st.usage.DurationMs > 0:
		return time.Duration(st.usage.DurationMs) * time.Millisecond
	}
	return 0
}

func (s *session) subagentRateText(st *subagentState, now time.Time) string {
	if subagentStatus(st) != "running" {
		return ""
	}
	rate, ok := st.tps.Rate(now, s.tpsWindow())
	if !ok || rate <= 0 {
		return ""
	}
	return formatTokenRate(rate)
}

// subagentPickerItem formats one fixed-order picker entry (REQ-TUI-031).
func (s *session) subagentPickerItem(st *subagentState, now time.Time) string {
	status := subagentDisplayStatus(st)
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s step:%d/%d %s",
		st.info.ID, subagentRole(st), status,
		st.info.Step, st.info.MaxSteps,
		formatSubagentElapsed(subagentElapsed(st, now)),
	)
	// Metric order matches the main footer and observation footer
	// (SPEC-T §2.1.9): rate first, then ↑ input tokens, ↓ output tokens,
	// TX/RX bytes and cost.
	if rate := s.subagentRateText(st, now); rate != "" {
		b.WriteString(" " + rate)
	}
	fmt.Fprintf(&b, " ↑%s ↓%s",
		formatTokenCount(st.usage.InputTokens),
		formatTokenCount(st.usage.OutputTokens),
	)
	if st.usage.RequestBytes > 0 || st.usage.ResponseBytes > 0 {
		b.WriteString(" tx:" + bytesize.Format(int64(st.usage.RequestBytes)))
		b.WriteString(" rx:" + bytesize.Format(int64(st.usage.ResponseBytes)))
	}
	if st.usage.CostKnown {
		b.WriteString(" " + formatCost(st.usage))
	}
	if tool := strings.TrimSpace(st.lastTool); tool != "" {
		b.WriteString(" tool:" + tool)
	}
	if st.info.Depth > 0 {
		fmt.Fprintf(&b, " depth:%d", st.info.Depth)
	}
	return b.String()
}

// refreshSubagentPicker rebuilds picker items from the live subagent list and
// keeps the selection on the same subagent id when possible.
func (s *session) refreshSubagentPicker(preferredID string) {
	if s.picker != "subagents" {
		return
	}
	selectedID := preferredID
	if selectedID == "" && s.pickerIdx >= 0 && s.pickerIdx < len(s.pickerSubagentIDs) {
		selectedID = s.pickerSubagentIDs[s.pickerIdx]
	}
	if selectedID == "" && s.observing != "" {
		selectedID = s.observing
	}
	now := time.Now()
	items := make([]string, 0, len(s.subagentOrder))
	ids := make([]string, 0, len(s.subagentOrder))
	for _, id := range s.subagentOrder {
		st := s.subagentByID(id)
		if st == nil {
			continue
		}
		items = append(items, s.subagentPickerItem(st, now))
		ids = append(ids, id)
	}
	s.pickerItems = items
	s.pickerSubagentIDs = ids
	s.pickerIdx = 0
	for i, id := range ids {
		if id == selectedID {
			s.pickerIdx = i
			break
		}
	}
	if s.pickerIdx >= len(s.pickerItems) {
		s.pickerIdx = len(s.pickerItems) - 1
	}
	if s.pickerIdx < 0 {
		s.pickerIdx = 0
	}
}

func (s *session) openSubagentPicker() string {
	s.picker = "subagents"
	s.pickerItems = nil
	s.pickerSubagentIDs = nil
	s.pickerIdx = 0
	s.pickerNotice = ""
	s.refreshSubagentPicker("")
	return ""
}

// selectSubagentTab switches the observed tab; an empty id selects main.
func (s *session) selectSubagentTab(id string) {
	if id != "" && s.subagentByID(id) == nil {
		return
	}
	s.observing = id
	s.subCloseHintRow, s.subCloseHintCol, s.subCloseHintWidth = 0, 0, 0
	s.resetScrollFollow()
	if s.searchOpen {
		s.searchIdx = 0
		s.updateSearchMatches()
	}
	if s.picker == "subagents" {
		s.picker = ""
		s.pickerSubagentIDs = nil
		s.pickerItems = nil
		s.pickerIdx = 0
		s.pickerNotice = ""
	}
}

func (s *session) cycleSubagentTab(dir int) {
	active := s.activeSubagentIDs()
	tabs := make([]string, 0, len(active)+1)
	tabs = append(tabs, "")
	tabs = append(tabs, active...)
	if len(tabs) <= 1 {
		return
	}
	idx := 0
	for i, id := range tabs {
		if id == s.observing {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(tabs)) % len(tabs)
	s.selectSubagentTab(tabs[idx])
}

func (s *session) selectSubagentTabNumber(n int) {
	if n <= 1 {
		s.selectSubagentTab("")
		return
	}
	active := s.activeSubagentIDs()
	idx := n - 2
	if idx < 0 || idx >= len(active) {
		return
	}
	s.selectSubagentTab(active[idx])
}

func (s *session) openSubagentObservation() bool {
	if s.observing == "" {
		return false
	}
	if s.subagentByID(s.observing) == nil {
		s.observing = ""
		return false
	}
	return true
}

// subagentFooterStyle returns semantic colors for a status value.
func (s *session) observationSubagent() *subagentState {
	if !s.openSubagentObservation() {
		return nil
	}
	return s.subagentByID(s.observing)
}

// noteUsage records the context fill of the subagent's latest provider call
// from a cumulative usage snapshot, mirroring the main footer
// (SPEC-T §2.1.9): the delta against the previous snapshot is exactly one
// call, so multi-step runs never sum the context of earlier steps.
func (st *subagentState) noteUsage(u core.Usage) {
	if fill := contextFillTokens(st.liveUsage, u); fill > 0 {
		st.liveContext = fill
	}
	st.liveUsage = u
}

// subagentContextWindow returns the context window of the subagent model;
// without a resolvable model the footer falls back to the default window
// (the same 128K fallback as the main footer).
func (s *session) subagentContextWindow(st *subagentState) int {
	if ref := strings.TrimSpace(st.info.Model); ref != "" {
		if r, err := s.cfg.Resolve(ref); err == nil && r.ContextWindow > 0 {
			return r.ContextWindow
		}
	}
	return DefaultContextWindow
}

// subagentContextText formats the subagent context fill for its tab footer
// (REQ-TUI-032, SPEC-T §2.1.9): the subagent has its own agent and context.
func (s *session) subagentContextText(st *subagentState) string {
	return formatContextUsage(st.liveContext, s.subagentContextWindow(st))
}

// observationFooterLines builds the read-only subagent footer (full or
// compact per SPEC-T §2.1.9).
func (s *session) observationFooterLines(cols, rows int) []string {
	s.subBadgeWidth = 0
	s.subCloseHintRow, s.subCloseHintCol, s.subCloseHintWidth = 0, 0, 0
	st := s.observationSubagent()
	if st == nil {
		return nil
	}
	if !st.providerRetryAt.IsZero() {
		wait := s.renderFooterLine([]footerSegment{{s.providerRetryStatus(st.providerRetryAt, false) + " [Esc: back]", s.theme.Accent}})
		if cols < fullTerminalCols || rows < fullTerminalRows {
			return []string{truncateWithEllipsis(wait, cols)}
		}
		return []string{s.fullObservationFooterLine1(st, cols), truncateWithEllipsis(wait, cols)}
	}
	if cols < fullTerminalCols || rows < fullTerminalRows {
		return []string{s.compactObservationFooterLine(st, cols)}
	}
	return []string{s.fullObservationFooterLine1(st, cols), s.fullObservationFooterLine2(st, cols)}
}

func (s *session) fullObservationFooterLine1(st *subagentState, cols int) string {
	status := subagentDisplayStatus(st)
	fields := map[string][]footerSegment{
		"sub":    {{"sub:", s.theme.Muted}, {st.info.ID, s.theme.Header}},
		"role":   {{" role:", s.theme.Muted}, {subagentRole(st), s.theme.Prompt}},
		"model":  {{" ", s.theme.Muted}, {displayOr(st.info.Model, "-"), s.theme.Prompt}},
		"ctx":    {{" ", s.theme.Muted}, {s.subagentContextText(st), s.theme.Text}},
		"status": {{" status:", s.theme.Muted}, {status, s.subagentStatusColor(status)}},
		"step":   {{" step:", s.theme.Muted}, {fmt.Sprintf("%d/%d", st.info.Step, st.info.MaxSteps), s.theme.Text}},
		"time":   {{" time:", s.theme.Muted}, {formatSubagentElapsed(subagentElapsed(st, time.Now())), s.theme.Text}},
	}
	order := []string{"sub", "role", "model", "ctx", "status", "step", "time"}
	dropped := map[string]bool{}
	width := func() int {
		n := 0
		for _, key := range order {
			if !dropped[key] {
				n += footerSegmentsWidth(fields[key])
			}
		}
		return n
	}
	for _, key := range []string{"time", "step", "role"} {
		if width() <= cols {
			break
		}
		dropped[key] = true
	}
	var segs []footerSegment
	for _, key := range order {
		if !dropped[key] {
			segs = append(segs, fields[key]...)
		}
	}
	line := s.renderFooterLine(segs)
	if markdown.VisibleWidth(line) > cols {
		// Keep the mandatory sub/model/ctx/status fields visible by truncating
		// the model value first; only fall back to whole-line truncation when
		// even the fixed labels do not fit.
		model := displayOr(st.info.Model, "-")
		base := []footerSegment{
			{"sub:", s.theme.Muted}, {st.info.ID, s.theme.Header},
			{" ", s.theme.Muted}, {model, s.theme.Prompt},
			{" ", s.theme.Muted}, {s.subagentContextText(st), s.theme.Text},
			{" status:", s.theme.Muted}, {status, s.subagentStatusColor(status)},
		}
		fixed := 0
		for i, seg := range base {
			if i == 3 {
				continue
			}
			fixed += footerSegmentsWidth([]footerSegment{seg})
		}
		if avail := cols - fixed; avail >= 1 {
			base[3].text = truncateWithEllipsis(model, avail)
			line = s.renderFooterLine(base)
		}
		if markdown.VisibleWidth(line) > cols {
			line = truncateWithEllipsis(line, cols)
		}
	}
	return line
}

func (s *session) fullObservationFooterLine2(st *subagentState, cols int) string {
	now := time.Now()
	s.subCloseHintCol, s.subCloseHintWidth = 0, 0
	// Metric order matches the main footer and picker (SPEC-T §2.1.9,
	// REQ-TUI-027/032): rate first, then ↑ input tokens, ↓ output tokens,
	// TX/RX bytes and cost.
	required := []footerSegment{
		{"↑", s.theme.Muted}, {formatTokenCount(st.usage.InputTokens), s.theme.Text},
		{" ↓", s.theme.Muted}, {formatTokenCount(st.usage.OutputTokens), s.theme.Text},
	}
	hintPrefix := []footerSegment{{" read-only Esc:back Tab:next ", s.theme.Prompt}}
	hintLabel := []footerSegment{{"Alt+W:close", s.theme.Prompt}}
	hint := append(append([]footerSegment(nil), hintPrefix...), hintLabel...)
	type optionalGroup []footerSegment
	var optional []optionalGroup
	if st.usage.RequestBytes > 0 || st.usage.ResponseBytes > 0 {
		optional = append(optional, optionalGroup{
			{" tx:", s.theme.Muted}, {bytesize.Format(int64(st.usage.RequestBytes)), s.theme.Text},
			{" rx:", s.theme.Muted}, {bytesize.Format(int64(st.usage.ResponseBytes)), s.theme.Text},
		})
	}
	if st.usage.CostKnown {
		optional = append(optional, optionalGroup{
			{" ", s.theme.Muted}, {formatCost(st.usage), s.theme.Success},
		})
	}
	requiredWidth := footerSegmentsWidth(required)
	hintWidth := footerSegmentsWidth(hint)
	used := requiredWidth + hintWidth
	rate := s.subagentRateText(st, now)
	rateWidth := 0
	if rate != "" {
		// The rate is prepended before ↑ tokens: one extra separator column.
		rateWidth = markdown.VisibleWidth(rate) + 1
	}
	rateChosen := false
	if rateWidth > 0 && used+rateWidth <= cols {
		rateChosen = true
		used += rateWidth
	}
	var accepted []optionalGroup
	acceptedWidth := 0
	for _, g := range optional {
		gw := footerSegmentsWidth(g)
		if used+gw <= cols {
			accepted = append(accepted, g)
			used += gw
			acceptedWidth += gw
		}
	}
	var segs []footerSegment
	bodyWidth := requiredWidth
	if rateChosen {
		segs = append(segs, footerSegment{rate, s.theme.Text}, footerSegment{" ", s.theme.Muted})
		segs = append(segs, required...)
		bodyWidth += rateWidth
	} else {
		segs = append(segs, required...)
	}
	for _, g := range accepted {
		segs = append(segs, g...)
	}
	segs = append(segs, hint...)
	closeCol := bodyWidth + acceptedWidth + footerSegmentsWidth(hintPrefix) + 1
	if closeCol <= cols {
		width := footerSegmentsWidth(hintLabel)
		if avail := cols - closeCol + 1; width > avail {
			width = avail
		}
		if width > 0 {
			s.subCloseHintCol = closeCol
			s.subCloseHintWidth = width
		}
	}
	line := s.renderFooterLine(segs)
	if markdown.VisibleWidth(line) > cols {
		line = truncateWithEllipsis(line, cols)
	}
	return line
}

func (s *session) compactObservationFooterLine(st *subagentState, cols int) string {
	status := subagentDisplayStatus(st)
	prefix := []footerSegment{
		{"sub:", s.theme.Muted}, {st.info.ID, s.theme.Header},
		{" " + subagentRole(st) + " ", s.theme.Prompt},
		{status, s.subagentStatusColor(status)},
		{" ", s.theme.Muted}, {s.subagentContextText(st), s.theme.Text},
	}
	// Metric order matches the full footers (SPEC-T §2.1.9): rate first,
	// then ↑ input tokens, ↓ output tokens; fields beyond the width are
	// dropped from the tail.
	var metrics [][]footerSegment
	if rate := s.subagentRateText(st, time.Now()); rate != "" {
		metrics = append(metrics, []footerSegment{{" " + rate, s.theme.Text}})
	}
	metrics = append(metrics,
		[]footerSegment{{" ↑", s.theme.Muted}, {formatTokenCount(st.usage.InputTokens), s.theme.Text}},
		[]footerSegment{{" ↓", s.theme.Muted}, {formatTokenCount(st.usage.OutputTokens), s.theme.Text}},
	)
	segs := append([]footerSegment(nil), prefix...)
	for _, g := range metrics {
		if footerSegmentsWidth(segs)+footerSegmentsWidth(g) > cols {
			break
		}
		segs = append(segs, g...)
	}
	line := s.renderFooterLine(segs)
	if markdown.VisibleWidth(line) > cols {
		line = truncateWithEllipsis(line, cols)
	}
	return line
}

func truncateWithEllipsis(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if markdown.VisibleWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return markdown.Truncate(s, width-1) + "…"
}

// buildSubagentTabBar renders the tab bar and returns clickable item zones
// (column relative to the line, 1-based).
func (s *session) buildSubagentTabBar(cols int) (string, []tabHitZone) {
	activeIDs := s.activeSubagentIDs()
	n := len(activeIDs) + 1
	if n <= 1 && s.observing == "" {
		return "", nil
	}
	type tabItem struct {
		id     string
		prefix string
		glyph  string
		status string
	}
	items := make([]tabItem, 0, n)
	items = append(items, tabItem{id: "", prefix: "1 main"})
	for i, id := range activeIDs {
		st := s.subagentByID(id)
		if st == nil {
			continue
		}
		status := subagentStatus(st)
		items = append(items, tabItem{
			id:     id,
			prefix: fmt.Sprintf("%d %s %s ", i+2, id, subagentRole(st)),
			glyph:  subagentGlyph(status),
			status: status,
		})
	}
	plainItem := func(it tabItem) string {
		if it.glyph == "" {
			return it.prefix
		}
		return it.prefix + it.glyph
	}
	active := 0
	for i, it := range items {
		if it.id == s.observing {
			active = i
			break
		}
	}
	visible := make([]bool, len(items))
	for i := range visible {
		visible[i] = true
	}
	renderPlain := func() string {
		var parts []string
		leadingHidden := false
		hiddenSinceLast := false
		trailing := 0
		for i, it := range items {
			if !visible[i] {
				if len(parts) == 0 {
					leadingHidden = true
				} else {
					hiddenSinceLast = true
				}
				trailing++
				continue
			}
			if leadingHidden {
				parts = append(parts, "…")
				leadingHidden = false
			}
			if hiddenSinceLast {
				parts = append(parts, "…")
				hiddenSinceLast = false
			}
			parts = append(parts, plainItem(it))
			trailing = 0
		}
		if trailing > 0 && len(parts) > 0 {
			parts = append(parts, fmt.Sprintf("+%d", trailing))
		}
		return strings.Join(parts, " | ")
	}
	if markdown.VisibleWidth(renderPlain()) > cols {
		for i := range visible {
			visible[i] = false
		}
		visible[active] = true
		order := []int{}
		for d := 1; d < len(items); d++ {
			if active-d >= 0 {
				order = append(order, active-d)
			}
			if active+d < len(items) {
				order = append(order, active+d)
			}
		}
		for _, idx := range order {
			visible[idx] = true
			if markdown.VisibleWidth(renderPlain()) > cols {
				visible[idx] = false
			}
		}
	}
	var segs []footerSegment
	var zones []tabHitZone
	col := 1
	appendSeg := func(text, fg string) {
		if text == "" {
			return
		}
		segs = append(segs, footerSegment{text, fg})
		col += markdown.VisibleWidth(text)
	}
	leadingHidden := false
	hiddenSinceLast := false
	trailing := 0
	for i, it := range items {
		if !visible[i] {
			if len(segs) == 0 {
				leadingHidden = true
			} else {
				hiddenSinceLast = true
			}
			trailing++
			continue
		}
		if len(segs) > 0 {
			appendSeg(" | ", s.theme.Muted)
		}
		if leadingHidden {
			appendSeg("…", s.theme.Muted)
			appendSeg(" | ", s.theme.Muted)
			leadingHidden = false
		}
		if hiddenSinceLast {
			appendSeg("…", s.theme.Muted)
			appendSeg(" | ", s.theme.Muted)
			hiddenSinceLast = false
		}
		startCol := col
		itemPlain := plainItem(it)
		if i == active {
			fg := s.theme.Accent
			appendSeg(it.prefix, joinSGR(fg, "1"))
			if it.glyph != "" {
				appendSeg(it.glyph, joinSGR(s.subagentStatusColor(it.status), "1"))
			}
		} else {
			appendSeg(it.prefix, s.theme.Muted)
			if it.glyph != "" {
				appendSeg(it.glyph, s.subagentStatusColor(it.status))
			}
		}
		width := markdown.VisibleWidth(itemPlain)
		zones = append(zones, tabHitZone{Col: startCol, Width: width, ID: it.id})
		trailing = 0
	}
	if trailing > 0 && len(segs) > 0 {
		appendSeg(" | ", s.theme.Muted)
		appendSeg(fmt.Sprintf("+%d", trailing), s.theme.Muted)
	}
	line := s.renderFooterLine(segs)
	if markdown.VisibleWidth(line) > cols {
		line = truncateWithEllipsis(line, cols)
	}
	var outZones []tabHitZone
	for _, z := range zones {
		if z.Col > cols {
			continue
		}
		if z.Col+z.Width-1 > cols {
			z.Width = cols - z.Col + 1
		}
		outZones = append(outZones, z)
	}
	return line, outZones
}

// EOF: "subagent.go"
