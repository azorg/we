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
	if s.picker != "" || s.pendingApproval != nil || s.wizard || s.setupActive() || s.menu {
		return nil
	}
	buf := string(s.editBuffer)
	pos := s.cursor
	if pos < 0 {
		pos = 0
	}
	if pos > len(buf) {
		pos = len(buf)
	}
	before := buf[:pos]
	start := strings.LastIndexAny(before, " \t\n") + 1
	token := before[start:]
	lineStart := strings.LastIndex(before, "\n") + 1
	line := before[lineStart:]
	trimmedLine := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(trimmedLine, "/") {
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
		return s.fileCompletions(prefix, quoted)
	}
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

// syncCompletions refreshes completion state for the current editor buffer,
// resetting selection when the buffer/cursor changed.
func (s *session) syncCompletions() []completionItem {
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
	buf := string(s.editBuffer)
	pos := s.cursor
	if pos < 0 {
		pos = 0
	}
	if pos > len(buf) {
		pos = len(buf)
	}
	before := buf[:pos]
	start := tokenStartBefore(before)
	s.pushUndo()
	replacement := item.Value
	// pi accepts a completion with a trailing space (except directories) so
	// the suggestion list closes and arguments can be typed directly.
	if !strings.HasSuffix(replacement, "/") && !strings.HasSuffix(replacement, "/\"") {
		replacement += " "
	}
	s.editBuffer = []rune(buf[:start] + replacement + buf[pos:])
	s.cursor = start + len([]rune(replacement))
	// Tab accepts and closes the popup; the next edit re-opens completion
	// for the new buffer/argument context.
	s.completionKey = fmt.Sprintf("%d:%s", s.cursor, string(s.editBuffer))
	s.completionDismissed = true
	s.completionIdx = 0
	s.resetYankCycle()
	return true
}

func displayWidthRune(r rune) int {
	w := markdown.RuneWidth(r)
	if w < 0 {
		return 0
	}
	return w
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
	var rowRunes []rune
	rowW := 0
	cursorRow = -1
	flush := func() {
		lines = append(lines, string(rowRunes))
		rowRunes = nil
		rowW = 0
	}
	recordCursor := func(col int) {
		if cursorRow < 0 {
			cursorRow = len(lines)
			cursorCol = col
		}
	}
	for i := 0; i <= len(input); i++ {
		if i == cursor {
			// If the cursor is at the end of a full visual row, soft-wrap it
			// to the next row only when more content follows; otherwise keep
			// it at the row end.
			recordCursor(rowW)
		}
		if i == len(input) {
			break
		}
		r := input[i]
		if r == '\n' {
			flush()
			continue
		}
		rw := displayWidthRune(r)
		if rowW+rw > width {
			flush()
		}
		rowRunes = append(rowRunes, r)
		rowW += rw
	}
	if len(rowRunes) > 0 || len(lines) == 0 {
		lines = append(lines, string(rowRunes))
	}
	if cursorRow < 0 {
		cursorRow = len(lines) - 1
		if cursorRow < 0 {
			cursorRow = 0
		}
		cursorCol = VisibleWidthLine(lines[cursorRow])
	}
	if cursorRow >= len(lines) {
		cursorRow = len(lines) - 1
	}
	if cursor == len(input) && cursorRow == len(lines)-1 && cursorCol >= width {
		// Cursor after exactly width columns ends up on a soft-wrap row.
		lines = append(lines, "")
		cursorRow = len(lines) - 1
		cursorCol = 0
	}
	return lines, cursorRow, cursorCol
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
	if len(items) > maxVisible {
		out = append(out, fmt.Sprintf("(%d/%d)", s.completionIdx+1, len(items)))
	}
	return out
}

func (s *session) scrollbarGlyph(row, view, total, start int) string {
	if total <= view || view <= 0 {
		return ""
	}
	thumb := view * view / total
	if thumb < 1 {
		thumb = 1
	}
	if thumb > view {
		thumb = view
	}
	maxStart := total - view
	maxThumbStart := view - thumb
	thumbStart := 0
	if maxStart > 0 && maxThumbStart > 0 {
		thumbStart = start * maxThumbStart / maxStart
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
			{footerCtxCols, "  ctx:" + s.contextUsageText()},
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
