// File: "layout.go"

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/azorg/we/pkg/markdown"
)

type completionItem struct {
	Value string
	Label string
	Desc  string
}

var commandDescriptions = map[string]string{
	"/help":          "show commands and keys",
	"/hotkeys":       "show active keybindings",
	"/settings":      "open settings menu",
	"/model":         "select model (provider/model)",
	"/thinking":      "set thinking level",
	"/scoped-models": "configure model cycle scope",
	"/login":         "authenticate provider",
	"/logout":        "logout provider",
	"/new":           "start a new session",
	"/resume":        "resume a saved session",
	"/session":       "show current session",
	"/name":          "set session name",
	"/tree":          "navigate session history",
	"/fork":          "fork current session",
	"/clone":         "clone current session",
	"/compact":       "compact context with archive",
	"/import":        "import a JSONL session",
	"/export":        "export session JSONL/HTML",
	"/copy":          "copy last assistant message",
	"/search":        "search transcript",
	"/permissions":   "manage permissions and rules",
	"/mode":          "set permission mode",
	"/full-access":   "grant full access (bypasses guards)",
	"/redaction":     "configure sensitive-data masking",
	"/theme":         "select TUI color theme",
	"/wizard":        "provider/model setup wizard",
	"/trust":         "manage project trust",
	"/mcp":           "show MCP servers",
	"/reload":        "reload config and resources",
	"/changelog":     "show version/changelog pointer",
	"/quit":          "exit the TUI",
}

func (s *session) computeCompletions() []completionItem {
	if s.picker != "" || s.pendingApproval != nil || s.wizard || s.menu {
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
	if token == "" {
		return nil
	}
	var items []completionItem
	if strings.HasPrefix(token, "/") && !strings.ContainsAny(token, " \t\n") {
		for _, c := range slashCommands {
			if strings.HasPrefix(c, token) {
				items = append(items, completionItem{
					Value: c,
					Label: strings.TrimPrefix(c, "/"),
					Desc:  commandDescriptions[c],
				})
			}
		}
		for _, sk := range s.skills {
			v := "/skill:" + sk.Name
			if strings.HasPrefix(v, token) {
				items = append(items, completionItem{Value: v, Label: strings.TrimPrefix(v, "/"), Desc: "skill"})
			}
		}
		for _, pr := range s.prompts {
			v := "/" + pr.Name
			if strings.HasPrefix(v, token) {
				items = append(items, completionItem{Value: v, Label: pr.Name, Desc: "prompt template"})
			}
		}
	} else if strings.HasPrefix(token, "@") {
		prefix := strings.TrimPrefix(token, "@")
		baseDir := s.opts.WorkDir
		if baseDir == "" {
			baseDir = "."
		}
		dirPrefix, filePrefix := "", prefix
		if idx := strings.LastIndex(prefix, "/"); idx >= 0 {
			dirPrefix = prefix[:idx+1]
			filePrefix = prefix[idx+1:]
		}
		entries, err := os.ReadDir(filepath.Join(baseDir, filepath.FromSlash(dirPrefix)))
		if err == nil {
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, ".") && !strings.HasPrefix(filePrefix, ".") {
					continue
				}
				if !strings.HasPrefix(name, filePrefix) {
					continue
				}
				val := "@" + dirPrefix + name
				desc := "file"
				if e.IsDir() {
					val += "/"
					desc = "dir"
				}
				items = append(items, completionItem{Value: val, Label: val, Desc: desc})
			}
		}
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
	start := strings.LastIndexAny(before, " \t\n") + 1
	s.pushUndo()
	replacement := item.Value
	// pi accepts a completion with a trailing space (except directories) so
	// the suggestion list closes and arguments can be typed directly.
	if !strings.HasSuffix(replacement, "/") {
		replacement += " "
	}
	s.editBuffer = []rune(buf[:start] + replacement + buf[pos:])
	s.cursor = start + len([]rune(replacement))
	s.completionKey = ""
	s.completionDismissed = false
	s.completionIdx = 0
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
	const maxVisible = 5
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
		s.scrollbarVisibleUntil = time.Now().Add(time.Second)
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
	model := s.modelRef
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
	if rows >= 10 {
		extras := []struct {
			minCols int
			text    string
		}{
			{50, "  mode:" + string(s.mode)},
			{58, "  think:" + s.thinking},
			{66, "  sess:" + s.sessionShort()},
			{72, "  ctx:~" + fmt.Sprintf("%d", s.contextEstimate())},
			{78, "  cost:" + formatCost(s.usage)},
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
