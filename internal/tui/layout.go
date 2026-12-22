// File: "layout.go"

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/pkg/markdown"
)

type completionItem struct {
	Value string
	Label string
	Desc  string
}

func (s *session) computeCompletions() []completionItem {
	if s.picker != "" || s.pendingApproval != nil || s.pendingRedaction != nil || s.wizard || s.cfgMenu != nil || s.modelMenu != nil {
		return nil
	}
	pos := s.cursor
	if pos < 0 {
		pos = 0
	}
	if pos > len(s.editBuffer) {
		pos = len(s.editBuffer)
	}
	before := string(s.editBuffer[:pos])
	start := strings.LastIndexAny(before, " \t\n") + 1
	token := before[start:]
	lineStart := strings.LastIndex(before, "\n") + 1
	line := before[lineStart:]
	trimmedLine := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(trimmedLine, "/") {
		s.atCancelPending()
		fields := strings.Fields(trimmedLine)
		if len(fields) > 0 {
			cmdToken := fields[0]
			afterStart := strings.Index(line, cmdToken) + len(cmdToken)
			rest := line[afterStart:]
			endsSpace := strings.HasSuffix(rest, " ") || strings.HasSuffix(rest, "\t")
			if len(fields) == 1 && !endsSpace {
				return rankCommandCompletions(s, cmdToken)
			}
			if _, ok := s.lookupCommand(cmdToken); ok {
				parts := strings.Fields(rest)
				argIndex := len(parts)
				prior := parts
				prefix := ""
				if !endsSpace && len(parts) > 0 {
					prefix = parts[len(parts)-1]
					prior = parts[:len(parts)-1]
					argIndex = len(parts) - 1
				}
				return s.completeCommandArgs(cmdToken, prior, argIndex, prefix)
			}
		}
	}
	if prefix, quoted, ok := atCompletionContext(before); ok {
		return s.atCompletions(prefix, quoted, s.atForceSync)
	}
	s.atCancelPending()
	if token == "" {
		return nil
	}
	var items []completionItem
	if strings.HasPrefix(token, "/") && !strings.ContainsAny(token, " \t\n") {
		return rankCommandCompletions(s, token)
	}
	return items
}

func rankCommandCompletions(s *session, query string) []completionItem {
	type ranked struct {
		item completionItem
		rank int
	}
	var matches []ranked
	for _, spec := range s.commandRegistry() {
		rank, ok := fuzzyMatchRank(spec.Name, query)
		if !ok {
			continue
		}
		matches = append(matches, ranked{item: completionItem{
			Value: spec.Name,
			Label: strings.TrimPrefix(spec.Name, "/"),
			Desc:  spec.Short,
		}, rank: rank})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].rank < matches[j].rank
	})
	items := make([]completionItem, 0, len(matches))
	for _, m := range matches {
		items = append(items, m.item)
	}
	return items
}

// atCompletionContext detects an active @path token at the cursor. It returns
// the path prefix typed so far and whether the token is inside @"...".
func atCompletionContext(before string) (prefix string, quoted bool, ok bool) {
	lineStart := strings.LastIndex(before, "\n") + 1
	line := before[lineStart:]
	if q := strings.LastIndex(line, `@"`); q >= 0 {
		after := line[q+2:]
		if !strings.Contains(after, `"`) {
			return after, true, true
		}
	}
	end := len(line)
	start := end
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(line[:start])
		if unicode.IsSpace(r) || strings.ContainsRune("([{<`", r) {
			break
		}
		start -= size
	}
	token := line[start:]
	if !strings.HasPrefix(token, "@") {
		return "", false, false
	}
	if strings.HasPrefix(token, `@"`) {
		if strings.Contains(token[2:], `"`) {
			return "", false, false
		}
		return token[2:], true, true
	}
	return token[1:], false, true
}

// fuzzyMatchRank reports whether query matches name fuzzily: exact prefix
// (0), substring (1), or ordered subsequence (2).
func fuzzyMatchRank(name, query string) (int, bool) {
	name = strings.ToLower(name)
	query = strings.ToLower(query)
	if query == "" {
		return 0, true
	}
	if strings.HasPrefix(name, query) {
		return 0, true
	}
	if strings.Contains(name, query) {
		return 1, true
	}
	qi := 0
	for _, r := range name {
		if qi < len(query) && byte(r) == query[qi] {
			qi++
		}
	}
	if qi == len(query) {
		return 2, true
	}
	return 0, false
}

func (s *session) fileCompletions(prefix string, quoted bool) []completionItem {
	baseDir := s.opts.WorkDir
	if baseDir == "" {
		baseDir = "."
	}
	expanded := prefix
	if prefix == "~" || strings.HasPrefix(prefix, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			expanded = home + strings.TrimPrefix(prefix, "~")
		}
	}
	origDirPrefix := ""
	if idx := strings.LastIndex(prefix, "/"); idx >= 0 {
		origDirPrefix = prefix[:idx+1]
	}
	dirPrefix, filePrefix := "", expanded
	if idx := strings.LastIndex(expanded, "/"); idx >= 0 {
		dirPrefix = expanded[:idx+1]
		filePrefix = expanded[idx+1:]
	}
	fsDir := filepath.FromSlash(dirPrefix)
	if !filepath.IsAbs(fsDir) {
		fsDir = filepath.Join(baseDir, fsDir)
	}
	entries, err := os.ReadDir(fsDir)
	if err != nil {
		return nil
	}
	type ranked struct {
		item completionItem
		rank int
	}
	var matches []ranked
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(filePrefix, ".") {
			continue
		}
		rank, ok := fuzzyMatchRank(name, filePrefix)
		if !ok {
			continue
		}
		base := "@" + origDirPrefix + name
		if quoted {
			base = `@"` + origDirPrefix + name
			if e.IsDir() {
				base += "/"
			}
			base += `"`
		} else if e.IsDir() {
			base += "/"
		}
		desc := "file"
		if e.IsDir() {
			desc = "dir"
		}
		matches = append(matches, ranked{item: completionItem{Value: base, Label: base, Desc: desc}, rank: rank})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].rank != matches[j].rank {
			return matches[i].rank < matches[j].rank
		}
		return matches[i].item.Value < matches[j].item.Value
	})
	items := make([]completionItem, 0, len(matches))
	for _, m := range matches {
		items = append(items, m.item)
	}
	return items
}

// stopCompletionCycle clears any active TAB cycle state.
func (s *session) stopCompletionCycle() {
	s.completionCycleActive = false
	s.completionCycle.Reset()
	s.completionCyclePrefix = ""
	s.completionCycleBase = ""
	s.completionCycleSuffix = ""
	s.completionCycleStart = 0
	s.completionCycleToken = ""
	s.completionCycleItems = nil
	s.completionCycleAll = nil
	s.completionKey = ""
	s.completionDismissed = false
	s.completionIdx = 0
}

func (s *session) completionContext() (start int, prefix, base, suffix string) {
	cursor := s.cursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(s.editBuffer) {
		cursor = len(s.editBuffer)
	}
	beforeRunes := s.editBuffer[:cursor]
	beforeStr := string(beforeRunes)
	startByte := tokenStartBefore(beforeStr)
	start = len([]rune(beforeStr[:startByte]))
	prefix = string(beforeRunes[start:])
	base = string(s.editBuffer[:start])
	suffix = string(s.editBuffer[cursor:])
	return start, prefix, base, suffix
}

func (s *session) completionContextValid() bool {
	if !s.completionCycleActive {
		return false
	}
	cursor := s.cursor
	if cursor < 0 || cursor > len(s.editBuffer) || cursor < s.completionCycleStart {
		return false
	}
	if string(s.editBuffer[:s.completionCycleStart]) != s.completionCycleBase {
		return false
	}
	if string(s.editBuffer[s.completionCycleStart:cursor]) != s.completionCycleToken {
		return false
	}
	return string(s.editBuffer[cursor:]) == s.completionCycleSuffix
}

func matchedCompletionItems(items []completionItem, prefix string) []completionItem {
	if prefix == "" {
		return append([]completionItem(nil), items...)
	}
	low := strings.ToLower(prefix)
	out := make([]completionItem, 0, len(items))
	for _, it := range items {
		if strings.HasPrefix(strings.ToLower(it.Value), low) {
			out = append(out, it)
		}
	}
	return out
}

// cycleCompletion advances the shared TAB/Shift+Tab completion cycle for the
// token at the cursor. It replaces the token without appending a space or
// dismissing the completion menu; repeated TAB wraps over all matches.
func (s *session) cycleCompletion(forward bool) bool {
	delta := 1
	if !forward {
		delta = -1
	}
	start, prefix, base, suffix := s.completionContext()
	if s.completionCycleActive && s.completionContextValid() {
		values := make([]string, len(s.completionCycleAll))
		for i, it := range s.completionCycleAll {
			values[i] = it.Value
		}
		candidate, pos, _, ok := s.completionCycle.Next(s.completionCyclePrefix, values, delta)
		if !ok {
			return false
		}
		s.replaceCompletionToken(start, candidate)
		s.completionCycleToken = candidate
		s.completionIdx = pos - 1
		if s.completionIdx < 0 {
			s.completionIdx = 0
		}
		s.completionDismissed = false
		s.completionKey = fmt.Sprintf("%d:%s", s.cursor, string(s.editBuffer))
		s.resetYankCycle()
		s.resetPreferredCol()
		return true
	}
	prevForce := s.atForceSync
	s.atForceSync = true
	items := s.computeCompletions()
	s.atForceSync = prevForce
	if len(items) == 0 {
		return false
	}
	values := make([]string, len(items))
	for i, it := range items {
		values[i] = it.Value
	}
	cyclePrefix := prefix
	if prefix != "" {
		anyPrefix := false
		low := strings.ToLower(prefix)
		for _, it := range items {
			if strings.HasPrefix(strings.ToLower(it.Value), low) {
				anyPrefix = true
				break
			}
		}
		if !anyPrefix {
			cyclePrefix = ""
		}
	}
	s.completionCycle.Reset()
	s.completionCyclePrefix = cyclePrefix
	s.completionCycleAll = append([]completionItem(nil), items...)
	candidate, pos, total, ok := s.completionCycle.Next(cyclePrefix, values, delta)
	if !ok {
		return false
	}
	matched := matchedCompletionItems(items, cyclePrefix)
	if len(matched) == 0 {
		matched = append([]completionItem(nil), items...)
	}
	s.completionCycleItems = matched
	s.completionCycleActive = true
	s.completionCycleBase = base
	s.completionCycleSuffix = suffix
	s.completionCycleStart = start
	s.replaceCompletionToken(start, candidate)
	s.completionCycleToken = candidate
	s.completionIdx = pos - 1
	if s.completionIdx < 0 {
		s.completionIdx = 0
	}
	if total > 0 && s.completionIdx >= total {
		s.completionIdx = total - 1
	}
	s.completionDismissed = false
	s.completionKey = fmt.Sprintf("%d:%s", s.cursor, string(s.editBuffer))
	s.resetYankCycle()
	s.resetPreferredCol()
	return true
}

func (s *session) replaceCompletionToken(start int, value string) {
	if start < 0 {
		start = 0
	}
	if start > len(s.editBuffer) {
		start = len(s.editBuffer)
	}
	cursor := s.cursor
	if cursor < start {
		cursor = start
	}
	if cursor > len(s.editBuffer) {
		cursor = len(s.editBuffer)
	}
	out := make([]rune, 0, start+len([]rune(value))+len(s.editBuffer)-cursor)
	out = append(out, s.editBuffer[:start]...)
	out = append(out, []rune(value)...)
	out = append(out, s.editBuffer[cursor:]...)
	s.editBuffer = out
	s.cursor = start + len([]rune(value))
}

// syncCompletions refreshes completion state for the current editor buffer,
// resetting selection when the buffer/cursor changed.
func (s *session) syncCompletions() []completionItem {
	if s.completionCycleActive {
		if !s.completionContextValid() {
			s.completionCycleActive = false
			s.completionCycle.Reset()
			s.completionKey = ""
		} else if len(s.completionCycleItems) > 0 {
			if s.completionIdx < 0 {
				s.completionIdx = 0
			}
			if s.completionIdx >= len(s.completionCycleItems) {
				s.completionIdx = 0
			}
			return s.completionCycleItems
		}
	}
	key := fmt.Sprintf("%d:%s", s.cursor, string(s.editBuffer))
	if key != s.completionKey {
		s.completionKey = key
		s.completionIdx = 0
		s.completionDismissed = false
	}
	if s.completionDismissed {
		return nil
	}
	items := s.computeCompletions()
	if len(items) == 0 {
		return nil
	}
	if s.completionIdx < 0 {
		s.completionIdx = 0
	}
	if s.completionIdx >= len(items) {
		s.completionIdx = 0
	}
	return items
}

func tokenStartBefore(before string) int {
	start := len(before)
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(before[:start])
		if unicode.IsSpace(r) || strings.ContainsRune("([{<`", r) {
			break
		}
		start -= size
	}
	return start
}

func (s *session) acceptCompletion(items []completionItem) bool {
	if len(items) == 0 {
		return false
	}
	if s.completionIdx < 0 || s.completionIdx >= len(items) {
		s.completionIdx = 0
	}
	item := items[s.completionIdx]
	start, _, _, _ := s.completionContext()
	s.replaceCompletionToken(start, item.Value)
	s.completionCycleActive = false
	s.completionCycle.Reset()
	s.completionKey = fmt.Sprintf("%d:%s", s.cursor, string(s.editBuffer))
	s.completionDismissed = true
	s.completionIdx = 0
	s.resetYankCycle()
	s.resetPreferredCol()
	return true
}

func displayWidthRune(r rune) int {
	w := markdown.RuneWidth(r)
	if w < 0 {
		return 0
	}
	return w
}

// editorVisualRow is one visual (soft-wrapped) row of the editor buffer.
// start and end are rune indices into the buffer; end excludes a hard line
// break ('\n'), so rows of the same logical line share a boundary while rows
// split by '\n' have a gap of one rune.
type editorVisualRow struct {
	start int
	end   int
}

// editorWrapWidthFor returns the soft-wrap width for a frame of cols columns.
// pi reserves one terminal column for the end-of-line cursor when the editor
// has no horizontal padding, so a line of cols runes wraps into two rows.
func editorWrapWidthFor(cols int) int {
	if cols < 2 {
		return 1
	}
	return cols - 1
}

// isCJKBreakRune reports whether adjacent runes around r may be split without
// a whitespace boundary (matching pi cjkBreakRegex).
func isCJKBreakRune(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) ||
		unicode.Is(unicode.Bopomofo, r)
}

// wrapEditorLine splits one logical line (input[lineStart:lineEnd], without
// '\n') into word-aware visual rows matching pi wordWrapLine: break after the
// last whitespace run before a word, allow breaks between CJK runes, and fall
// back to a hard break when a word is wider than width.
func wrapEditorLine(input []rune, lineStart, lineEnd, width int) []editorVisualRow {
	line := input[lineStart:lineEnd]
	if len(line) == 0 || VisibleWidthLine(string(line)) <= width {
		return []editorVisualRow{{start: lineStart, end: lineEnd}}
	}
	rows := make([]editorVisualRow, 0, len(line)/width+2)
	chunkStart := 0
	currentWidth := 0
	wrapOpp := -1
	wrapOppWidth := 0
	for i, r := range line {
		rw := displayWidthRune(r)
		isWS := unicode.IsSpace(r)
		if currentWidth+rw > width {
			if wrapOpp >= 0 && currentWidth-wrapOppWidth+rw <= width {
				rows = append(rows, editorVisualRow{start: lineStart + chunkStart, end: lineStart + wrapOpp})
				chunkStart = wrapOpp
				currentWidth -= wrapOppWidth
			} else if chunkStart < i {
				rows = append(rows, editorVisualRow{start: lineStart + chunkStart, end: lineStart + i})
				chunkStart = i
				currentWidth = 0
			}
			wrapOpp = -1
		}
		currentWidth += rw
		if i+1 < len(line) {
			next := line[i+1]
			nextWS := unicode.IsSpace(next)
			if isWS && !nextWS {
				if i+1 > chunkStart {
					wrapOpp = i + 1
					wrapOppWidth = currentWidth
				}
			} else if !isWS && !nextWS && (isCJKBreakRune(r) || isCJKBreakRune(next)) {
				if i+1 > chunkStart {
					wrapOpp = i + 1
					wrapOppWidth = currentWidth
				}
			}
		}
	}
	if chunkStart < len(line) || len(rows) == 0 {
		rows = append(rows, editorVisualRow{start: lineStart + chunkStart, end: lineEnd})
	}
	return rows
}

// editorVisualRows splits the editor input into visual rows using the same
// rules as wrapEditorInput: hard breaks on '\n' and word-aware soft wrapping
// at width columns. A buffer that ends with '\n' keeps its trailing empty row.
func editorVisualRows(input []rune, width int) []editorVisualRow {
	if width < 1 {
		width = 1
	}
	rows := make([]editorVisualRow, 0, len(input)/width+2)
	lineStart := 0
	for i := 0; i <= len(input); i++ {
		if i == len(input) || input[i] == '\n' {
			rows = append(rows, wrapEditorLine(input, lineStart, i, width)...)
			lineStart = i + 1
		}
	}
	return rows
}

// editorRowIsLastSegment reports whether rows[i] is the last visual row of its
// logical line.
func editorRowIsLastSegment(rows []editorVisualRow, i int) bool {
	return i == len(rows)-1 || rows[i+1].start != rows[i].end
}

// editorRowMaxVisualCol returns the greatest visual column the cursor may take
// on rows[i]. On non-last segments the position after the last cell belongs to
// the next visual row, so it is clamped to width-1 like pi.
func editorRowMaxVisualCol(input []rune, rows []editorVisualRow, i int) int {
	row := rows[i]
	w := VisibleWidthLine(string(input[row.start:row.end]))
	if !editorRowIsLastSegment(rows, i) && w > 0 {
		w--
	}
	return w
}

// editorRuneIndexAtVisualCol maps a visual column to a rune offset within rs,
// never splitting a wide rune and clamping to the end of the slice.
func editorRuneIndexAtVisualCol(rs []rune, col int) int {
	if col <= 0 {
		return 0
	}
	w := 0
	for i, r := range rs {
		rw := displayWidthRune(r)
		if w+rw > col {
			return i
		}
		w += rw
	}
	return len(rs)
}

// editorCursorLayout maps the cursor to its visual position: the visual row
// index (0-based) and the visual column on that row. The wrap width already
// reserves the end-of-line cursor column (see editorWrapWidthFor), so a cursor
// at the end of a full-width row stays on that row rather than creating a
// virtual empty row.
func editorCursorLayout(input []rune, cursor, width int) (rows []editorVisualRow, row, col int) {
	if width < 1 {
		width = 1
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(input) {
		cursor = len(input)
	}
	rows = editorVisualRows(input, width)
	row = len(rows) - 1
	for i, r := range rows {
		if cursor < r.start {
			row = i - 1
			break
		}
		lineEnd := r.end == len(input) || input[r.end] == '\n'
		if cursor < r.end || (cursor == r.end && lineEnd) {
			row = i
			break
		}
	}
	if row < 0 {
		row = 0
	}
	col = VisibleWidthLine(string(input[rows[row].start:cursor]))
	return rows, row, col
}

// wrapEditorInput converts editor input into visual lines bounded by width,
// returning the visual cursor row and column (0-based).
func wrapEditorInput(input []rune, cursor, width int) (lines []string, cursorRow, cursorCol int) {
	if width < 1 {
		width = 1
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(input) {
		cursor = len(input)
	}
	rows, row, col := editorCursorLayout(input, cursor, width)
	lines = make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, string(input[r.start:r.end]))
	}
	return lines, row, col
}

// VisibleWidthLine returns visible width of one line (exported wrapper used by
// tests via markdown).
func VisibleWidthLine(s string) int { return markdown.VisibleWidth(s) }

func (s *session) completionDisplayLines(items []completionItem, cols int) []string {
	if len(items) == 0 {
		return nil
	}
	const maxVisible = maxVisibleCompletions
	start := 0
	if s.completionIdx >= maxVisible {
		start = s.completionIdx - maxVisible + 1
	}
	end := start + maxVisible
	if end > len(items) {
		end = len(items)
	}
	var out []string
	for i := start; i < end; i++ {
		item := items[i]
		arrow := " "
		if i == s.completionIdx {
			arrow = "→"
		}
		line := arrow + " " + item.Label
		if item.Desc != "" {
			line += "  " + item.Desc
		}
		lines := markdown.Wrap(line, cols)
		out = append(out, lines...)
	}
	if len(out) > maxVisible {
		out = out[:maxVisible]
	}
	idx := s.completionIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	out = append(out, fmt.Sprintf("(%d/%d)", idx+1, len(items)))
	return out
}

// roundDiv divides a by b rounding to nearest (half up), matching JS
// Math.round for non-negative operands.
func roundDiv(a, b int) int {
	if b <= 0 {
		return 0
	}
	return (a + b/2) / b
}

// scrollbarGlyph returns the scrollbar cell for one track row. The thumb size
// and offset follow the pi geometry: view*view/total rounded to nearest with a
// minimum of min(2, view) rows so a long transcript keeps a visible, draggable
// thumb, and start scaled over the remaining track rounded to nearest.
func (s *session) scrollbarGlyph(row, view, total, start int) string {
	if total <= view || view <= 0 {
		return ""
	}
	minThumb := 2
	if view < minThumb {
		minThumb = view
	}
	thumb := roundDiv(view*view, total)
	if thumb < minThumb {
		thumb = minThumb
	}
	if thumb > view {
		thumb = view
	}
	maxStart := total - view
	maxThumbStart := view - thumb
	thumbStart := 0
	if maxStart > 0 && maxThumbStart > 0 {
		thumbStart = roundDiv(start*maxThumbStart, maxStart)
	}
	if row >= thumbStart && row < thumbStart+thumb {
		return "┃"
	}
	return "│"
}

func normalizeDoubleEscapeAction(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "tree", "fork", "none":
		return strings.ToLower(strings.TrimSpace(action))
	default:
		return "tree"
	}
}

func normalizeScrollbarMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "auto", "always", "hidden":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "always"
	}
}

func (s *session) scrollbarExpired() bool {
	if normalizeScrollbarMode(s.scrollbarMode) != "auto" {
		return false
	}
	return !s.scrollbarVisibleUntil.IsZero() && !time.Now().Before(s.scrollbarVisibleUntil)
}

func (s *session) touchScrollbar() {
	if normalizeScrollbarMode(s.scrollbarMode) == "auto" {
		s.scrollbarVisibleUntil = time.Now().Add(scrollbarFlashDuration)
	}
}

// compactFooterLine returns one-line footer for small terminals: it keeps
// the shortened current directory and model name, and adds optional fields
// only when the terminal is wide enough.
func (s *session) compactFooterLine(cols, rows int) string {
	dir := displayHomePath(s.opts.WorkDir)
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	model, _ := s.footerModel()
	if i := strings.LastIndex(model, "/"); i >= 0 && i+1 < len(model) {
		model = model[i+1:]
	}
	if strings.TrimSpace(model) == "" {
		model = "-"
	}
	const prefixes = 4 + 8 // "dir:" + "  model:"
	avail := cols - prefixes
	if avail < 2 {
		return markdown.Truncate("dir:"+dir, cols)
	}
	dw := markdown.VisibleWidth(dir)
	mw := markdown.VisibleWidth(model)
	dirW, modelW := dw, mw
	if dw+mw > avail {
		// Prefer a readable model name and shorten the path first; keep at
		// least 4 cells for each part when possible.
		modelW = mw
		if modelW > avail/2 {
			modelW = avail / 2
		}
		if modelW < 4 && avail >= 8 {
			modelW = 4
		}
		if modelW > avail-4 {
			modelW = avail - 4
		}
		if modelW < 1 {
			modelW = 1
		}
		dirW = avail - modelW
		if dirW < 1 {
			dirW = 1
			modelW = avail - 1
		}
	}
	if dirW < 1 {
		dirW = 1
	}
	dir = shortenFooterPath(dir, dirW)
	model = markdown.Truncate(model, modelW)
	line := "dir:" + dir + "  model:" + model
	if rows >= footerWidthTierRow {
		extras := []struct {
			minCols int
			text    string
		}{
			{footerModeCols, "  mode:" + string(s.mode)},
			{footerThinkCols, "  think:" + s.thinking},
			{footerSessCols, "  sess:" + s.sessionShort()},
		}
		if cost, ok := s.costText(); ok {
			extras = append(extras, struct {
				minCols int
				text    string
			}{footerCostCols, "  cost:" + cost})
		}
		for _, extra := range extras {
			if cols < extra.minCols {
				continue
			}
			if markdown.VisibleWidth(line)+markdown.VisibleWidth(extra.text) <= cols {
				line += extra.text
			}
		}
	}
	// ctx: is appended last in every state (unified position, fit-or-drop).
	if ctx := "  ctx:" + s.contextUsageText(); markdown.VisibleWidth(line)+markdown.VisibleWidth(ctx) <= cols {
		line += ctx
	}
	return markdown.Truncate(line, cols)
}

// shortenFooterPath shortens a directory path from the left while keeping
// the basename (…/base, or just base when even that is too long).
func shortenFooterPath(path string, width int) string {
	if width < 1 {
		return ""
	}
	if markdown.VisibleWidth(path) <= width {
		return path
	}
	base := filepath.Base(path)
	if base != "" && base != "." && base != string(filepath.Separator) {
		cand := "…/" + base
		if markdown.VisibleWidth(cand) <= width {
			return cand
		}
		if markdown.VisibleWidth(base) <= width {
			return base
		}
		runes := []rune(base)
		if width == 1 {
			return "…"
		}
		take := runes
		if len(take) > width-1 {
			take = take[len(take)-(width-1):]
		}
		return "…" + string(take)
	}
	if width == 1 {
		return "…"
	}
	runes := []rune(path)
	if len(runes) > width-1 {
		runes = runes[len(runes)-(width-1):]
	}
	return "…" + string(runes)
}

// displayHomePath abbreviates paths inside the user's home directory with "~"
// (home itself is "~", descendants "~/rel"); paths outside home stay absolute.
func displayHomePath(path string) string {
	if strings.TrimSpace(path) == "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return path
	}
	cleanHome := filepath.Clean(home)
	cleanPath := filepath.Clean(path)
	rel, err := filepath.Rel(cleanHome, cleanPath)
	if err != nil || filepath.IsAbs(rel) {
		return path
	}
	if rel == "." {
		return "~"
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return "~" + string(filepath.Separator) + rel
}

// EOF: "layout.go"
