// File: "editor.go"

package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/textwidth"
)

var thinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}

func cloneRunes(in []rune) []rune {
	if len(in) == 0 {
		return nil
	}
	return append([]rune(nil), in...)
}

// normalizePastedText converts pasted line endings to LF, expands tabs to
// spaces and strips control characters and ANSI escape sequences while keeping
// newlines.
func normalizePastedText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	rs := []rune(text)
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\n':
			b.WriteRune('\n')
		case r == '\t':
			b.WriteString("    ")
		case r == 0x1b:
			// Drop ANSI CSI/OSC sequences and stray escapes entirely.
			if i+1 < len(rs) {
				switch rs[i+1] {
				case '[':
					i += 2
					for i < len(rs) && (rs[i] < 0x40 || rs[i] > 0x7e) {
						i++
					}
				case ']':
					i += 2
					for i < len(rs) {
						if rs[i] == 0x07 {
							break
						}
						if rs[i] == 0x1b && i+1 < len(rs) && rs[i+1] == '\\' {
							i++
							break
						}
						i++
					}
				default:
					i++
				}
			}
		case unicode.IsControl(r):
			// Drop NUL, DEL, C1 and other control characters from the paste.
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func pasteLineCount(text string) int {
	if text == "" {
		return 0
	}
	n := strings.Count(text, "\n")
	if strings.HasSuffix(text, "\n") {
		return n
	}
	return n + 1
}

func isLargePaste(text string) bool {
	return pasteLineCount(text) > maxPasteLines || utf8.RuneCountInString(text) > maxPasteRunes
}

// parsePasteMarkerAt parses "[paste #<seq> <lines> lines]" at rune index i and
// returns the paste sequence number and marker length in runes.
func parsePasteMarkerAt(rs []rune, i int) (seq, length int, ok bool) {
	const prefix = "[paste #"
	if i < 0 || i+len(prefix) > len(rs) {
		return 0, 0, false
	}
	for k := 0; k < len(prefix); k++ {
		if rs[i+k] != rune(prefix[k]) {
			return 0, 0, false
		}
	}
	j := i + len(prefix)
	digits := 0
	for j < len(rs) && rs[j] >= '0' && rs[j] <= '9' {
		seq = seq*10 + int(rs[j]-'0')
		j++
		digits++
	}
	if digits == 0 || j >= len(rs) || rs[j] != ' ' {
		return 0, 0, false
	}
	j++
	lineDigits := 0
	for j < len(rs) && rs[j] >= '0' && rs[j] <= '9' {
		j++
		lineDigits++
	}
	if lineDigits == 0 {
		return 0, 0, false
	}
	suffix := []rune(" lines]")
	if j+len(suffix) > len(rs) {
		return 0, 0, false
	}
	for k, r := range suffix {
		if rs[j+k] != r {
			return 0, 0, false
		}
	}
	return seq, j + len(suffix) - i, true
}

func pasteMarkerEndingAt(rs []rune, end int) (int, bool) {
	if end > len(rs) {
		end = len(rs)
	}
	for i := end - 1; i >= 0 && end-i <= maxPasteLineScan; i-- {
		if rs[i] != '[' {
			continue
		}
		if _, n, ok := parsePasteMarkerAt(rs, i); ok && i+n == end {
			return i, true
		}
	}
	return 0, false
}

// expandPastes replaces atomic paste markers with their original normalized
// content when the line is submitted.
func (s *session) expandPastes(text string) string {
	if len(s.pastes) == 0 || !strings.Contains(text, "[paste #") {
		return text
	}
	rs := []rune(text)
	var b strings.Builder
	for i := 0; i < len(rs); {
		if rs[i] == '[' {
			if seq, n, ok := parsePasteMarkerAt(rs, i); ok {
				if content, found := s.pastes[seq]; found {
					b.WriteString(content)
					i += n
					continue
				}
			}
		}
		b.WriteRune(rs[i])
		i++
	}
	return b.String()
}

// insertPaste normalizes pasted text and inserts it literally when small or as
// an atomic expandable marker when it exceeds 10 lines or 1000 runes.
func (s *session) insertPaste(text string) {
	norm := normalizePastedText(text)
	if norm == "" {
		return
	}
	if !isLargePaste(norm) {
		s.insertText(norm)
		return
	}
	s.pasteSeq++
	if s.pastes == nil {
		s.pastes = map[int]string{}
	}
	s.pastes[s.pasteSeq] = norm
	marker := fmt.Sprintf("[paste #%d %d lines]", s.pasteSeq, pasteLineCount(norm))
	s.insertText(marker)
}

func (s *session) resetYankCycle() {
	s.yankActive = false
	s.yankIdx = 0
	s.yankStart = 0
	s.yankLen = 0
}

func (s *session) pushKill(text string) {
	if text == "" {
		return
	}
	s.yank = text
	s.killRing = append(s.killRing, text)
	if len(s.killRing) > maxKillRing {
		s.killRing = s.killRing[len(s.killRing)-maxKillRing:]
	}
	s.resetYankCycle()
}

func (s *session) yankFromRing() {
	if len(s.killRing) == 0 {
		if s.yank != "" {
			s.insertText(s.yank)
		}
		return
	}
	if s.yankActive && s.yankStart >= 0 && s.yankStart+s.yankLen <= len(s.editBuffer) {
		idx := s.yankIdx - 1
		if idx < 0 {
			idx = len(s.killRing) - 1
		}
		if s.yankIdx < 0 || s.yankIdx >= len(s.killRing) {
			s.yankIdx = len(s.killRing) - 1
		}
		s.yankIdx = idx
		entry := []rune(s.killRing[idx])
		s.pushUndo()
		out := make([]rune, 0, len(s.editBuffer)-s.yankLen+len(entry))
		out = append(out, s.editBuffer[:s.yankStart]...)
		out = append(out, entry...)
		out = append(out, s.editBuffer[s.yankStart+s.yankLen:]...)
		s.editBuffer = out
		s.cursor = s.yankStart + len(entry)
		s.yankLen = len(entry)
		s.yank = s.killRing[idx]
		return
	}
	idx := len(s.killRing) - 1
	entry := []rune(s.killRing[idx])
	s.pushUndo()
	at := s.cursor
	out := make([]rune, 0, len(s.editBuffer)+len(entry))
	out = append(out, s.editBuffer[:at]...)
	out = append(out, entry...)
	out = append(out, s.editBuffer[at:]...)
	s.editBuffer = out
	s.cursor = at + len(entry)
	s.yankStart = at
	s.yankLen = len(entry)
	s.yankIdx = idx
	s.yankActive = true
	s.yank = s.killRing[idx]
}

// externalEditorCommandWith resolves the configured externalEditor setting,
// then $VISUAL/$EDITOR (fallback vi).
func externalEditorCommandWith(override string) (parts []string, explicit bool, err error) {
	editor := strings.TrimSpace(override)
	if editor != "" {
		explicit = true
	} else {
		editor = strings.TrimSpace(os.Getenv("VISUAL"))
		if editor != "" {
			explicit = true
		} else {
			editor = strings.TrimSpace(os.Getenv("EDITOR"))
			if editor != "" {
				explicit = true
			} else {
				editor = "vi"
			}
		}
	}
	parts = strings.Fields(editor)
	if len(parts) == 0 {
		return nil, false, fmt.Errorf("empty editor command")
	}
	return parts, explicit, nil
}

// editExternally opens the current editor buffer in $VISUAL/$EDITOR using a
// 0600 temp file, releasing the TUI terminal while the editor runs and
// replacing the buffer/cursor only on success.
func (s *session) editExternally() error {
	parts, explicit, err := externalEditorCommandWith(s.cfg.ExternalEditor)
	if err != nil {
		return err
	}
	if !explicit && s.rawIn == nil {
		return fmt.Errorf("no terminal available (set $VISUAL or $EDITOR)")
	}
	tmp, err := os.CreateTemp("", "we-editor-*.md")
	if err != nil {
		return err
	}
	path := tmp.Name()
	defer func() { _ = os.Remove(path) }()
	if err := tmp.Chmod(configFilePerm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(string(s.editBuffer)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	released := false
	if s.rawMode && s.rawOut != nil {
		writeTerminalQuiet(s.rawOut, "\x1b[?2004l")
		if s.mouse {
			writeTerminalQuiet(s.rawOut, "\x1b[?1006l\x1b[?1002l")
		}
		writeTerminalQuiet(s.rawOut, "\x1b[?25h\x1b[?1049l")
		if s.restoreTerminal != nil {
			s.restoreTerminal()
		}
		released = true
	}
	restoreTUI := func() {
		if !released {
			return
		}
		// The alternate screen was re-entered empty; drop the differential
		// frame cache so the next render repaints the full layout.
		s.lastFrame = nil
		s.lastFrameCols = 0
		s.lastFrameRows = 0
		if s.rawIn != nil {
			restoreRawQuiet(s.rawIn)
		}
		if s.rawOut != nil {
			writeTerminalQuiet(s.rawOut, "\x1b[?1049h\x1b[?25h\x1b[?2004h")
			if s.mouse {
				writeTerminalQuiet(s.rawOut, "\x1b[?1002h\x1b[?1006h")
			}
		}
	}
	// #nosec G204 -- explicit user-configured editor command, no shell
	cmd := exec.CommandContext(context.Background(), parts[0], append(parts[1:], path)...)
	if s.rawIn != nil {
		cmd.Stdin = s.rawIn
	} else if f, ok := s.opts.Streams.Stdin.(*os.File); ok {
		cmd.Stdin = f
	}
	if s.rawOut != nil {
		cmd.Stdout = s.rawOut
		cmd.Stderr = s.rawOut
	}
	runErr := cmd.Run()
	restoreTUI()
	if runErr != nil {
		return fmt.Errorf("%s: %w", parts[0], runErr)
	}
	// #nosec G304 -- explicit user-selected file path opened in the editor
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	s.pushUndo()
	s.editBuffer = []rune(content)
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	s.completionDismissed = false
	s.resetYankCycle()
	return nil
}

// restoreRawQuiet re-enters raw mode on f after the external editor exits and
// drops the error: the TUI restores its own terminal state best-effort and the
// next read surfaces a vanished terminal.
func restoreRawQuiet(f *os.File) {
	if _, err := makeRaw(f); err != nil {
		return
	}
}

func (s *session) pushUndo() {
	snapshot := editSnapshot{buf: cloneRunes(s.editBuffer), cursor: s.cursor}
	s.undoStack = append(s.undoStack, snapshot)
	if len(s.undoStack) > maxUndoStack {
		s.undoStack = s.undoStack[len(s.undoStack)-maxUndoStack:]
	}
	s.redoStack = nil
}

func (s *session) undoEdit() bool {
	if len(s.undoStack) == 0 {
		return false
	}
	s.redoStack = append(s.redoStack, editSnapshot{buf: cloneRunes(s.editBuffer), cursor: s.cursor})
	last := s.undoStack[len(s.undoStack)-1]
	s.undoStack = s.undoStack[:len(s.undoStack)-1]
	s.editBuffer = cloneRunes(last.buf)
	s.cursor = last.cursor
	s.completionKey = ""
	s.resetYankCycle()
	return true
}

func (s *session) redoEdit() bool {
	if len(s.redoStack) == 0 {
		return false
	}
	s.undoStack = append(s.undoStack, editSnapshot{buf: cloneRunes(s.editBuffer), cursor: s.cursor})
	last := s.redoStack[len(s.redoStack)-1]
	s.redoStack = s.redoStack[:len(s.redoStack)-1]
	s.editBuffer = cloneRunes(last.buf)
	s.cursor = last.cursor
	s.completionKey = ""
	s.resetYankCycle()
	return true
}

func (s *session) insertText(text string) {
	if text != "" {
		s.stopCompletionCycle()
	}
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor > len(s.editBuffer) {
		s.cursor = len(s.editBuffer)
	}
	s.resetYankCycle()
	s.resetPreferredCol()
	if text != "" {
		s.pushUndo()
	}
	rs := []rune(text)
	out := make([]rune, 0, len(s.editBuffer)+len(rs))
	out = append(out, s.editBuffer[:s.cursor]...)
	out = append(out, rs...)
	out = append(out, s.editBuffer[s.cursor:]...)
	s.editBuffer = out
	s.cursor += len(rs)
}

func prevGrapheme(rs []rune, pos int) int { return textwidth.Previous(rs, pos) }

func nextGrapheme(rs []rune, pos int) int { return textwidth.Following(rs, pos) }

func (s *session) deleteBack() {
	if s.cursor <= 0 {
		return
	}
	s.stopCompletionCycle()
	if start, ok := pasteMarkerEndingAt(s.editBuffer, s.cursor); ok {
		s.pushUndo()
		deleted := string(s.editBuffer[start:s.cursor])
		s.editBuffer = append(s.editBuffer[:start], s.editBuffer[s.cursor:]...)
		s.cursor = start
		s.pushKill(deleted)
		return
	}
	s.pushUndo()
	start := prevGrapheme(s.editBuffer, s.cursor)
	deleted := string(s.editBuffer[start:s.cursor])
	s.editBuffer = append(s.editBuffer[:start], s.editBuffer[s.cursor:]...)
	s.cursor = start
	s.pushKill(deleted)
}

func (s *session) deleteForward() {
	if s.cursor >= len(s.editBuffer) {
		return
	}
	s.stopCompletionCycle()
	if _, n, ok := parsePasteMarkerAt(s.editBuffer, s.cursor); ok {
		s.pushUndo()
		deleted := string(s.editBuffer[s.cursor : s.cursor+n])
		s.editBuffer = append(s.editBuffer[:s.cursor], s.editBuffer[s.cursor+n:]...)
		s.pushKill(deleted)
		return
	}
	s.pushUndo()
	end := nextGrapheme(s.editBuffer, s.cursor)
	deleted := string(s.editBuffer[s.cursor:end])
	s.editBuffer = append(s.editBuffer[:s.cursor], s.editBuffer[end:]...)
	s.pushKill(deleted)
}

func (s *session) lineStart() int {
	for i := s.cursor - 1; i >= 0; i-- {
		if s.editBuffer[i] == '\n' {
			return i + 1
		}
	}
	return 0
}

func (s *session) lineEnd() int {
	for i := s.cursor; i < len(s.editBuffer); i++ {
		if s.editBuffer[i] == '\n' {
			return i
		}
	}
	return len(s.editBuffer)
}

func (s *session) deleteToStart() {
	start := s.lineStart()
	if start == s.cursor {
		return
	}
	s.pushUndo()
	deleted := string(s.editBuffer[start:s.cursor])
	s.editBuffer = append(s.editBuffer[:start], s.editBuffer[s.cursor:]...)
	s.cursor = start
	s.pushKill(deleted)
}

func (s *session) deleteToEnd() {
	end := s.lineEnd()
	if end == s.cursor {
		return
	}
	s.pushUndo()
	deleted := string(s.editBuffer[s.cursor:end])
	s.editBuffer = append(s.editBuffer[:s.cursor], s.editBuffer[end:]...)
	s.pushKill(deleted)
}

func (s *session) wordLeft() int {
	i := s.cursor
	for i > 0 && s.editBuffer[i-1] == ' ' {
		i--
	}
	for i > 0 && s.editBuffer[i-1] != ' ' && s.editBuffer[i-1] != '\n' {
		i--
	}
	return i
}

func (s *session) wordRight() int {
	i := s.cursor
	for i < len(s.editBuffer) && s.editBuffer[i] != ' ' && s.editBuffer[i] != '\n' {
		i++
	}
	for i < len(s.editBuffer) && s.editBuffer[i] == ' ' {
		i++
	}
	return i
}

func (s *session) deleteWordBack() {
	start := s.wordLeft()
	if start == s.cursor {
		return
	}
	s.pushUndo()
	deleted := string(s.editBuffer[start:s.cursor])
	s.editBuffer = append(s.editBuffer[:start], s.editBuffer[s.cursor:]...)
	s.cursor = start
	s.pushKill(deleted)
}

func (s *session) deleteWordForward() {
	end := s.wordRight()
	if end == s.cursor {
		return
	}
	s.pushUndo()
	deleted := string(s.editBuffer[s.cursor:end])
	s.editBuffer = append(s.editBuffer[:s.cursor], s.editBuffer[end:]...)
	s.pushKill(deleted)
}

// resetPreferredCol clears the sticky visual column remembered across vertical
// cursor movement; pi resets it on every non-vertical movement.
func (s *session) resetPreferredCol() {
	s.preferredVisualCol = 0
	s.preferredVisualSet = false
}

// editorWrapWidth is the terminal width used for editor soft wrapping. It
// mirrors the width of the last rendered frame (pi uses lastWidth) and falls
// back to the live terminal size before the first frame.
func (s *session) editorWrapWidth() int {
	if s.lastFrameCols >= minTerminalCols {
		return editorWrapWidthFor(s.lastFrameCols)
	}
	if s.rawOut != nil {
		if cols, _ := termSize(s.rawOut); cols >= minTerminalCols {
			return editorWrapWidthFor(cols)
		}
	}
	return editorWrapWidthFor(fullTerminalCols)
}

// editorVisualCursor returns the visual rows of the editor buffer together
// with the cursor's visual position for the current wrap width.
func (s *session) editorVisualCursor() (rows []editorVisualRow, row, col int) {
	return editorCursorLayout(s.editBuffer, s.cursor, s.editorWrapWidth())
}

// moveToVisualRow moves the cursor to targetRow preserving the sticky visual
// column with the same decision table as pi (preferred column survives a
// clamped move and is restored when a later row is wide enough).
func (s *session) moveToVisualRow(rows []editorVisualRow, row, col, targetRow int) {
	if targetRow < 0 || targetRow >= len(rows) {
		return
	}
	sourceMax := 0
	if row >= 0 && row < len(rows) {
		sourceMax = editorRowMaxVisualCol(s.editBuffer, rows, row)
	}
	targetMax := editorRowMaxVisualCol(s.editBuffer, rows, targetRow)
	targetTooShort := targetMax < col
	var moveCol int
	switch {
	case !s.preferredVisualSet || col < sourceMax:
		if targetTooShort {
			s.preferredVisualCol = col
			s.preferredVisualSet = true
			moveCol = targetMax
		} else {
			s.resetPreferredCol()
			moveCol = col
		}
	case targetTooShort || targetMax < s.preferredVisualCol:
		moveCol = targetMax
	default:
		moveCol = s.preferredVisualCol
		s.resetPreferredCol()
	}
	target := rows[targetRow]
	s.cursor = target.start + editorRuneIndexAtVisualCol(s.editBuffer[target.start:target.end], moveCol)
}

// inputHistoryDisabled reports whether the active prompt is a transient modal
// question whose answers must not be stored in or recalled from the shared
// chat input history.
func (s *session) inputHistoryDisabled() bool {
	if s.wizard || s.energyWizard || s.trustPrompt || s.initPrompt != nil || s.minillmOffer != nil || s.trustMenu != nil ||
		s.cfgMenu != nil || s.modelMenu != nil || s.picker != "" ||
		s.pendingApproval != nil || s.pendingRedaction != nil ||
		s.searchOpen || s.observing != "" {
		return true
	}
	return s.ui != nil && s.ui.hasDialog()
}

// completionAtCommandName reports whether the cursor is inside the first
// slash command token of a line, where the live menu offers command names.
func (s *session) completionAtCommandName() bool {
	cursor := s.cursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(s.editBuffer) {
		cursor = len(s.editBuffer)
	}
	before := string(s.editBuffer[:cursor])
	lineStart := strings.LastIndex(before, "\n") + 1
	line := strings.TrimLeft(before[lineStart:], " \t")
	return strings.HasPrefix(line, "/") && !strings.ContainsAny(line, " \t")
}

// historyStream returns the history entries, cursor and draft of the stream
// selected by the editor content: slash commands (first non-space rune "/")
// have their own history, all other lines share the LLM/agent prompt history.
func (s *session) historyStream(text string) (*[]string, *int, *string) {
	if cliui.IsCommandLine(text) {
		return &s.cmdHist, &s.cmdHistIdx, &s.cmdDraft
	}
	return &s.hist, &s.histIdx, &s.draft
}

// resetHistoryStream ends browsing in one history stream.
func resetHistoryStream(entries *[]string, idx *int, draft *string) {
	*idx = len(*entries)
	*draft = ""
}

// historyBrowsing reports whether the stream selected by the editor content
// is currently being browsed.
func (s *session) historyBrowsing() bool {
	entries, idx, _ := s.historyStream(string(s.editBuffer))
	return *idx < len(*entries)
}

// setHistoryBuffer replaces the editor content with a recalled history entry
// and keeps the live completion menu closed so repeated Up/Down keep browsing
// the history instead of moving the menu selection.
func (s *session) setHistoryBuffer(text string) {
	s.stopCompletionCycle()
	s.editBuffer = []rune(text)
	s.cursor = len(s.editBuffer)
	s.completionKey = fmt.Sprintf("%d:%s", s.cursor, string(s.editBuffer))
	s.completionIdx = 0
	s.completionDismissed = true
	s.resetPreferredCol()
}

// historyPrevious loads the previous entry of the history stream selected by
// the current editor content; the other stream is left and reset.
func (s *session) historyPrevious() {
	if s.inputHistoryDisabled() {
		return
	}
	text := string(s.editBuffer)
	entries, idx, draft := s.historyStream(text)
	if cliui.IsCommandLine(text) {
		resetHistoryStream(&s.hist, &s.histIdx, &s.draft)
	} else {
		resetHistoryStream(&s.cmdHist, &s.cmdHistIdx, &s.cmdDraft)
	}
	if len(*entries) == 0 {
		return
	}
	if *idx == len(*entries) {
		*draft = text
	}
	if *idx > 0 {
		*idx--
		s.setHistoryBuffer((*entries)[*idx])
	}
	s.resetPreferredCol()
}

// historyNext loads the next entry of the history stream selected by the
// current editor content or restores its draft.
func (s *session) historyNext() {
	if s.inputHistoryDisabled() {
		return
	}
	text := string(s.editBuffer)
	entries, idx, draft := s.historyStream(text)
	if cliui.IsCommandLine(text) {
		resetHistoryStream(&s.hist, &s.histIdx, &s.draft)
	} else {
		resetHistoryStream(&s.cmdHist, &s.cmdHistIdx, &s.cmdDraft)
	}
	if *idx < len(*entries)-1 {
		*idx++
		s.setHistoryBuffer((*entries)[*idx])
		return
	}
	if *idx < len(*entries) {
		*idx = len(*entries)
		s.setHistoryBuffer(*draft)
	}
}

func (s *session) moveUp() {
	s.resetYankCycle()
	rows, row, col := s.editorVisualCursor()
	if row > 0 {
		s.moveToVisualRow(rows, row, col, row-1)
		return
	}
	// First visual line: slash commands browse the command history directly,
	// regardless of the cursor column and an open command-name menu, so Up/Down
	// never require a preliminary move to the line start. Other prompts keep
	// the pi-style line-start step before browsing history.
	if cliui.IsCommandLine(string(s.editBuffer)) {
		s.historyPrevious()
		return
	}
	if col == 0 || s.historyBrowsing() {
		s.historyPrevious()
		return
	}
	s.cursor = s.lineStart()
	s.resetPreferredCol()
}

func (s *session) moveDown() {
	s.resetYankCycle()
	rows, row, col := s.editorVisualCursor()
	lastRow := len(rows) - 1
	if row < lastRow {
		s.moveToVisualRow(rows, row, col, row+1)
		return
	}
	if cliui.IsCommandLine(string(s.editBuffer)) || s.historyBrowsing() {
		s.historyNext()
		return
	}
	// Last visual line: move to the end of the logical line (as pi does).
	if s.cursor != s.lineEnd() {
		s.cursor = s.lineEnd()
	}
	s.resetPreferredCol()
}

func (s *session) recordHistory(text string) {
	if s.inputHistoryDisabled() {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	entries, idx, draft := s.historyStream(text)
	if cliui.IsCommandLine(text) {
		resetHistoryStream(&s.hist, &s.histIdx, &s.draft)
	} else {
		resetHistoryStream(&s.cmdHist, &s.cmdHistIdx, &s.cmdDraft)
	}
	if len(*entries) == 0 || (*entries)[len(*entries)-1] != text {
		*entries = append(*entries, text)
		if len(*entries) > cliui.DefaultHistoryLimit {
			*entries = (*entries)[len(*entries)-cliui.DefaultHistoryLimit:]
		}
	}
	*idx = len(*entries)
	*draft = ""
}

func (s *session) cycleThinking(dir int) (string, error) {
	idx := 0
	for i, l := range thinkingLevels {
		if l == s.thinking {
			idx = i
		}
	}
	idx = (idx + dir + len(thinkingLevels)) % len(thinkingLevels)
	s.setThinkingLevel(thinkingLevels[idx])
	s.emitExtension("thinking_level_select", map[string]any{
		"thinking": s.thinking, "model": s.effectiveModelRef(),
	})
	return s.thinking, s.persistThinkingLevel(s.thinking)
}

func (s *session) effectiveModelRef() string {
	base := s.modelRef
	if prov, modelName, _, err := config.ParseModelRef(base); err == nil {
		base = prov + "/" + modelName
	}
	if strings.TrimSpace(base) == "" {
		return base
	}
	if level := llm.NormalizeThinking(s.thinking); level != "" && level != "off" {
		return base + ":" + level
	}
	return base
}

func byteKeyName(b byte) string {
	switch b {
	case 1:
		return "ctrl+a"
	case 2:
		return "ctrl+b"
	case 3:
		return "ctrl+c"
	case 4:
		return "ctrl+d"
	case 5:
		return "ctrl+e"
	case 6:
		return "ctrl+f"
	case 7:
		return "ctrl+g"
	case 8, 127:
		return "backspace"
	case 9:
		return "tab"
	case 10:
		return "ctrl+j"
	case 11:
		return "ctrl+k"
	case 12:
		return "ctrl+l"
	case 13:
		return "enter"
	case 14:
		return "ctrl+n"
	case 15:
		return "ctrl+o"
	case 16:
		return "ctrl+p"
	case 17:
		return "ctrl+q"
	case 18:
		return "ctrl+r"
	case 19:
		return "ctrl+s"
	case 20:
		return "ctrl+t"
	case 21:
		return "ctrl+u"
	case 22:
		return "ctrl+v"
	case 23:
		return "ctrl+w"
	case 24:
		return "ctrl+x"
	case 25:
		return "ctrl+y"
	case 26:
		return "ctrl+z"
	case 31:
		return "ctrl+-"
	}
	return ""
}

func decodeRawRune(s *session, b byte) (rune, bool) {
	if b >= 32 && b < 127 {
		return rune(b), true
	}
	if b >= 0xC0 {
		n := 0
		switch {
		case b&0xE0 == 0xC0:
			n = 1
		case b&0xF0 == 0xE0:
			n = 2
		case b&0xF8 == 0xF0:
			n = 3
		}
		buf := []byte{b}
		for i := 0; i < n; i++ {
			cb, err := s.rawReader.ReadByte()
			if err != nil {
				break
			}
			buf = append(buf, cb)
		}
		if rr, size := utf8.DecodeRune(buf); rr != utf8.RuneError || size > 1 {
			return rr, true
		}
	}
	return 0, false
}

func (s *session) handleRawKey(ctx context.Context, b byte, fd uintptr, out *os.File) {
	if s.handbookPager != nil {
		if b == 27 {
			s.handleRawEscape(ctx, fd, out)
			return
		}
		s.handleHandbookRawByte(b)
		return
	}
	if s.searchOpen {
		s.handleRawSearchByte(b)
		return
	}
	if s.cfgMenu != nil {
		if b == 27 {
			s.handleRawEscape(ctx, fd, out)
			return
		}
		if key := byteKeyName(b); key != "" {
			s.handleKeyName(ctx, key, fd, out)
			return
		}
		if r, ok := decodeRawRune(s, b); ok {
			s.configMenuChar(r)
		}
		return
	}
	if s.modelMenu != nil {
		if b == 27 {
			s.handleRawEscape(ctx, fd, out)
			return
		}
		if key := byteKeyName(b); key != "" {
			s.handleKeyName(ctx, key, fd, out)
			return
		}
		if r, ok := decodeRawRune(s, b); ok {
			s.modelMenuChar(r)
		}
		return
	}
	if s.trustPrompt && len(s.editBuffer) == 0 {
		switch b {
		case 'y', 'Y':
			s.answerTrust("y")
			return
		case 'n', 'N':
			s.answerTrust("n")
			return
		}
	}
	if s.initPrompt != nil && len(s.editBuffer) == 0 {
		switch b {
		case 'y', 'Y':
			if out := s.answerInit("y"); out != "" {
				s.sayService(out)
			}
			return
		case 'n', 'N':
			if out := s.answerInit("n"); out != "" {
				s.sayService(out)
			}
			return
		}
	}
	if s.minillmOffer != nil && len(s.editBuffer) == 0 {
		switch b {
		case 'y', 'Y':
			if out := s.answerMinillmDownload("y"); out != "" {
				s.sayService(out)
			}
			return
		case 'n', 'N':
			if out := s.answerMinillmDownload("n"); out != "" {
				s.sayService(out)
			}
			return
		}
	}
	if s.trustMenu != nil {
		if s.trustMenu.stage == "resource" {
			if b == 27 {
				s.trustMenu.stage = "files"
				s.editBuffer = nil
				s.cursor = 0
				return
			}
		} else {
			s.handleTrustMenuRawByte(b, fd, out)
			return
		}
	}
	if s.picker != "" {
		if b == 27 {
			s.handleRawEscape(ctx, fd, out)
			return
		}
		s.handlePickerRawKey(b)
		return
	}
	if s.observing != "" {
		// Read-only observation: navigation/scroll/toggle keys are handled by
		// handleKeyName, but typed input never reaches the main editor or the
		// subagent (SPEC-T §2.1.9 г).
		if key := byteKeyName(b); key != "" {
			s.handleKeyName(ctx, key, fd, out)
			return
		}
		if b == 27 {
			s.handleRawEscape(ctx, fd, out)
			return
		}
		return
	}
	if s.mainPromptPanelActive() {
		// Expanded session prompt panel on the main tab: the editor is hidden
		// and typed text is not buffered (REQ-TUI-042); keys/actions are
		// handled normally.
		if key := byteKeyName(b); key != "" {
			s.handleKeyName(ctx, key, fd, out)
			return
		}
		if b == 27 {
			s.handleRawEscape(ctx, fd, out)
			return
		}
		return
	}
	if key := byteKeyName(b); key != "" {
		s.handleKeyName(ctx, key, fd, out)
		return
	}
	if b == 27 {
		s.handleRawEscape(ctx, fd, out)
		return
	}
	if b >= 32 && b < 127 || b >= 0xC0 {
		r := rune(b)
		if b >= 0xC0 {
			n := 1
			switch {
			case b&0xE0 == 0xC0:
				n = 1
			case b&0xF0 == 0xE0:
				n = 2
			case b&0xF8 == 0xF0:
				n = 3
			}
			buf := []byte{b}
			for i := 0; i < n; i++ {
				cb, err := s.rawReader.ReadByte()
				if err != nil {
					break
				}
				buf = append(buf, cb)
			}
			if rr, size := utf8.DecodeRune(buf); rr != utf8.RuneError || size > 1 {
				r = rr
			}
		}
		if r >= 32 {
			s.insertText(string(r))
		}
	}
}

// backslashLineContinuation replaces a trailing backslash that ends the
// current line with a newline and reports true. It implements the "\"+Enter
// line continuation used by terminals that cannot report Shift+Enter.
func (s *session) backslashLineContinuation() bool {
	i := s.cursor
	if i <= 0 || i > len(s.editBuffer) {
		return false
	}
	if s.editBuffer[i-1] != '\\' {
		return false
	}
	if i < len(s.editBuffer) && s.editBuffer[i] != '\n' {
		return false
	}
	s.stopCompletionCycle()
	s.pushUndo()
	out := make([]rune, 0, len(s.editBuffer))
	out = append(out, s.editBuffer[:i-1]...)
	out = append(out, '\n')
	out = append(out, s.editBuffer[i:]...)
	s.editBuffer = out
	s.cursor = i
	s.resetYankCycle()
	s.resetPreferredCol()
	return true
}

// keyAction resolves the configured action for a normalized key name,
// falling back to defaults when bindings were not initialized (e.g. tests).
func (s *session) keyAction(key string) string {
	// An explicitly loaded keybinding map is authoritative: remapping or
	// disabling an action (empty key list) also removes its built-in default
	// combination (REQ-TUI-002, SPEC-T §3). Fall back to the defaults only
	// when no bindings map is present (e.g. headless unit sessions).
	if s.bindings != nil && s.bindings.Bindings != nil {
		return s.bindings.Action(key)
	}
	for action, keys := range defaultKeybindings {
		for _, k := range keys {
			if k == key {
				return action
			}
		}
	}
	return ""
}

func (s *session) deliveryAllowed() bool {
	return s.rawMode && !s.exited && !s.busy && s.compacting == nil && len(s.editBuffer) == 0 && s.cursor == 0 && !s.inputHistoryDisabled() && !s.mainPromptPanelActive() && s.handbookPager == nil && !s.ui.OverlayBlocking()
}

func (s *session) cancelDelivery() {
	if s.delivery != nil {
		s.delivery.Cancel()
		s.delivery = nil
	}
}

// editorTextAllowed reports whether a queued extension text can reach the
// editor: empty draft submits, non-empty draft inserts at the cursor.
func (s *session) editorTextAllowed() bool {
	return s.rawMode && !s.exited && !s.busy && s.compacting == nil && !s.inputHistoryDisabled() &&
		!s.mainPromptPanelActive() && s.handbookPager == nil && !s.ui.OverlayBlocking() &&
		!s.wizard && !s.energyWizard && s.cfgMenu == nil && s.modelMenu == nil &&
		s.picker == "" && s.trustMenu == nil && s.pendingApproval == nil && s.pendingRedaction == nil
}

// smartInsertText adds only separating spaces so dictated words never glue
// to an existing draft or to following text, while leaving punctuation and
// opening/closing brackets natural.
func smartInsertText(draft []rune, cursor int, text string) string {
	if text == "" {
		return text
	}
	if unicode.IsSpace([]rune(text)[0]) && unicode.IsSpace([]rune(text)[len([]rune(text))-1]) {
		return text
	}
	runes := []rune(text)
	first, last := runes[0], runes[len(runes)-1]
	lead := !unicode.IsSpace(first) && !isAttachPunct(first) && !isOpeningPunct(first) &&
		cursor > 0 && !unicode.IsSpace(draft[cursor-1]) && !isOpeningPunct(draft[cursor-1])
	trail := !unicode.IsSpace(last) && !isOpeningPunct(last) && !isAttachPunct(last) &&
		cursor < len(draft) && !unicode.IsSpace(draft[cursor]) && !isAttachPunct(draft[cursor])
	out := text
	if lead {
		out = " " + out
	}
	if trail {
		out += " "
	}
	return out
}

func isOpeningPunct(r rune) bool {
	return strings.ContainsRune("([{\"'«„", r)
}

func isAttachPunct(r rune) bool {
	return strings.ContainsRune(".,;:!?)]}»", r)
}

// prepareAsyncEditorText validates one queued extension text for the input
// owner. It returns the commit, request id, and whether the commit submits.
func (s *session) prepareAsyncEditorText(ctx context.Context) (func(), uint64, bool, bool) {
	if s.ui == nil {
		return nil, 0, false, false
	}
	req, ok := s.ui.editorTextRequestSnapshot()
	if !ok || req.valid == nil || !s.editorTextAllowed() {
		return nil, 0, false, false
	}
	submit := len(s.editBuffer) == 0 && s.cursor == 0
	if !req.valid(submit) {
		return nil, 0, false, false
	}
	text := req.text
	if !submit {
		text = smartInsertText(s.editBuffer, s.cursor, text)
	}
	method := "insertEditorText"
	if submit {
		method = "submitText"
	}
	commit := s.shortcutEditor(ctx).Prepare(method, text)
	if commit == nil {
		return nil, 0, false, false
	}
	return commit, req.id, submit, true
}

// cancelPendingEditorText withdraws a queued extension text on input.
func (s *session) cancelPendingEditorText() {
	if s.ui != nil {
		s.ui.cancelPendingEditorText()
	}
}

// prepareDelivery runs only on the input owner. A final nonblocking input
// check after policy I/O gives an already queued keystroke priority.
func (s *session) prepareDelivery(ctx context.Context) func() {
	d := s.delivery
	if d == nil {
		return nil
	}
	if !s.deliveryAllowed() {
		s.cancelDelivery()
		return nil
	}
	select {
	case <-d.Done:
	default:
		return nil
	}
	s.delivery = nil
	check, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	text, ok := d.Take(check)
	if !ok || !s.deliveryAllowed() || check.Err() != nil {
		d.Cancel()
		return nil
	}
	return s.shortcutEditor(ctx).Prepare(d.Method, text)
}

func (s *session) shortcutEditor(ctx context.Context) ext.ShortcutEditor {
	return ext.ShortcutEditor{
		Reserve:  func() bool { return s.delivery == nil && s.deliveryAllowed() },
		Schedule: func(d ext.TaskDelivery) { s.delivery = &d },
		Read:     func() string { return string(s.editBuffer) },
		Prepare: func(method, text string) func() {
			if len(text) > 64<<10 || !utf8.ValidString(text) || strings.IndexFunc(text, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) >= 0 {
				return nil
			}
			if method == "submitText" {
				if len(s.editBuffer) != 0 || strings.TrimSpace(text) == "" || !s.rawMode || s.opts.Executor == nil || s.execDone == nil {
					return nil
				}
				return func() {
					s.recordHistory(text)
					s.recordPrompt(text)
					s.beginUserGroup(text)
					s.startPreparedExec(ctx, text, text, nil)
				}
			}
			if len(s.editBuffer) > 64<<10 || s.cursor < 0 || s.cursor > len(s.editBuffer) {
				return nil
			}
			draft := text
			switch method {
			case "insertEditorText":
				draft = string(s.editBuffer[:s.cursor]) + text + string(s.editBuffer[s.cursor:])
			case "setEditorText":
			default:
				return nil
			}
			trimmed := strings.TrimSpace(draft)
			if len(draft) > 64<<10 || strings.HasPrefix(trimmed, "!") || strings.HasPrefix(trimmed, "/") || strings.Contains(draft, "[paste #") {
				return nil
			}
			prev := ' '
			for _, r := range draft {
				if r == '@' && isAtBoundary(prev) {
					return nil
				}
				prev = r
			}
			if method == "insertEditorText" {
				return func() { s.insertText(text) }
			}
			return func() {
				s.pushUndo()
				s.stopCompletionCycle()
				s.resetYankCycle()
				s.resetPreferredCol()
				s.editBuffer = []rune(text)
				s.cursor = len(s.editBuffer)
			}
		},
	}
}

func (s *session) handleKeyName(ctx context.Context, key string, fd uintptr, out *os.File) {
	key = normalizeKeyName(key)
	if s.minillmRun != nil && s.keyAction(key) == "app.interrupt" {
		s.minillmRun.cancel()
		return
	}
	if s.compacting != nil {
		switch s.keyAction(key) {
		case "app.interrupt":
			s.compacting.cancel()
			return
		case "tui.input.submit", "app.message.followUp",
			"app.session.new", "app.session.tree", "app.session.fork", "app.session.resume",
			"app.model.select", "app.model.cycle", "app.model.cycleBackward", "app.thinking.cycle",
			"app.editor.external", "app.search":
			s.sayService(s.tr("compact.wait"))
			return
		}
	}
	if s.handbookPager != nil {
		s.handleHandbookKey(key)
		return
	}
	if s.cfgMenu != nil {
		s.handleConfigMenuKey(key)
		return
	}
	if s.modelMenu != nil {
		if out := s.modelMenuKey(key); out != "" {
			s.sayService(out)
		}
		return
	}
	if s.handlePickerRawKeySeq(key) {
		return
	}
	switch key {
	case "alt+l", "alt+i":
		s.pickVisibleLink(key == "alt+i")
		return
	}
	if s.observing != "" && (key == "escape" || key == "esc") {
		s.selectSubagentTab("")
		return
	}
	if s.observing != "" {
		switch key {
		case "tab":
			s.cycleSubagentTab(1)
			return
		case "shift+tab":
			s.cycleSubagentTab(-1)
			return
		}
	}
	// panelOpen reports whether the expanded session prompt panel owns the
	// editor area on the main tab (REQ-TUI-042).
	panelOpen := s.mainPromptPanelActive()
	// Context-sensitive pi semantics: Ctrl+D exits when the editor is empty,
	// otherwise deletes the character under the cursor (deleteCharForward).
	if key == "ctrl+d" && len(s.editBuffer) == 0 {
		s.exited = true
		return
	}
	if key == "escape" && (s.wizard || s.energyWizard) {
		s.editBuffer = nil
		s.cursor = 0
		switch {
		case s.wizard:
			s.wizard = false
			s.sayService("wizard cancelled")
		case s.energyWizard:
			s.energyWizard = false
			s.sayService("energy cancelled")
		}
		return
	}
	if key == "tab" && !panelOpen && !s.inputHistoryDisabled() && !s.ui.OverlayBlocking() &&
		s.cursor == len(s.editBuffer) && string(s.editBuffer) == "/config theme" {
		s.openThemePicker()
		return
	}
	// Live completion menu (pi-style): Tab accepts the selected suggestion,
	// Up/Down moves selection, Esc dismisses without clearing the editor.
	comps := s.syncCompletions()
	if s.observing == "" && !panelOpen && len(comps) > 0 {
		switch key {
		case "tab":
			s.completeToken()
			return
		case "shift+tab":
			return
		case "up":
			if s.completionIdx == 0 && s.completionAtCommandName() &&
				!s.inputHistoryDisabled() && len(s.cmdHist) > 0 {
				s.historyPrevious()
				return
			}
			if s.completionIdx > 0 {
				s.completionIdx--
			}
			s.completionChoice = comps[s.completionIdx].Value
			return
		case "down":
			if s.completionIdx < len(comps)-1 {
				s.completionIdx++
			}
			s.completionChoice = comps[s.completionIdx].Value
			return
		case "pageup":
			s.completionIdx -= 5
			if s.completionIdx < 0 {
				s.completionIdx = 0
			}
			s.completionChoice = comps[s.completionIdx].Value
			return
		case "pagedown":
			s.completionIdx += 5
			if s.completionIdx >= len(comps) {
				s.completionIdx = len(comps) - 1
			}
			s.completionChoice = comps[s.completionIdx].Value
			return
		case "escape":
			s.completionDismissed = true
			s.completionChoice = ""
			return
		case "enter":
			if s.completionChoice != "" && s.completionKey == fmt.Sprintf("%d:%s", s.cursor, string(s.editBuffer)) {
				s.acceptCompletion(comps)
			}
		}
	}
	if key == "ctrl+z" && len(s.editBuffer) == 0 && !s.busy && s.compacting == nil && !s.wizard && !s.energyWizard && s.cfgMenu == nil && s.modelMenu == nil && s.picker == "" && s.trustMenu == nil && s.pendingApproval == nil {
		s.suspendTerminal()
		return
	}
	action := s.keyAction(key)
	if s.observing != "" && s.scrollPromptPanelAction(action) {
		// Expanded task prompt panel on the observation tab: scroll keys
		// scroll the prompt panel instead of the transcript (REQ-TUI-035).
		return
	}
	if s.observing != "" {
		switch action {
		case "app.subagent.picker", "app.subagent.next", "app.subagent.prev",
			"app.subagent.tab1", "app.subagent.tab2", "app.subagent.tab3",
			"app.subagent.tab4", "app.subagent.tab5", "app.subagent.tab6",
			"app.subagent.tab7", "app.subagent.tab8", "app.subagent.tab9",
			"app.subagent.prompt", "app.subagent.close", "app.subagent.copyPrompt",
			"app.tool.toggle", "app.thinking.toggle", "app.search",
			"app.scroll.top", "app.scroll.bottom",
			"tui.altScreen.pageUp", "tui.altScreen.pageDown",
			"tui.altScreen.lineUp", "tui.altScreen.lineDown",
			"app.clear", "app.exit":
		case "app.interrupt":
			s.selectSubagentTab("")
			return
		default:
			return
		}
	}
	if panelOpen {
		// Expanded session prompt panel on the main tab: scroll keys scroll
		// the panel; editing/input actions and raw editing keys are ignored
		// so the hidden editor draft is preserved; app actions keep working
		// (REQ-TUI-042).
		if s.scrollPromptPanelAction(action) {
			return
		}
		if action == "" || action == "app.input.paste" || strings.HasPrefix(action, "tui.editor.") ||
			strings.HasPrefix(action, "tui.input.") || strings.HasPrefix(action, "tui.select.") {
			return
		}
	}
	if run := s.opts.ExtensionShortcuts[key]; run != nil && action == "" && (!s.busy || key == s.opts.VoiceReadShortcut) && s.compacting == nil &&
		len(comps) == 0 && !s.inputHistoryDisabled() && !s.ui.OverlayBlocking() {
		mod, letter, _ := strings.Cut(key, "+")
		if (mod == "ctrl" || mod == "alt") && len(letter) == 1 && letter[0] >= 'a' && letter[0] <= 'z' {
			var editor ext.ShortcutEditor
			if !s.busy {
				editor = s.shortcutEditor(ctx)
			}
			if _, err := run(ctx, editor); err != nil {
				s.sayService(s.tr("shortcut.failed"))
			}
			return
		}
	}
	// Escape keeps its built-in action unless an extension explicitly claims it.
	if key == "escape" && action == "app.interrupt" && !panelOpen && !s.busy && s.compacting == nil &&
		len(comps) == 0 && !s.inputHistoryDisabled() && !s.ui.OverlayBlocking() {
		if run := s.opts.ExtensionShortcuts["escape"]; run != nil {
			if handled, err := run(ctx, s.shortcutEditor(ctx)); err == nil && handled {
				return
			}
		}
	}
	if action != "" && action != "tui.editor.yank" {
		s.resetYankCycle()
	}
	if action != "tui.editor.cursorUp" && action != "tui.editor.cursorDown" &&
		action != "tui.select.up" && action != "tui.select.down" {
		s.resetPreferredCol()
	}
	switch action {
	case "tui.editor.cursorUp", "tui.select.up":
		s.moveUp()
	case "tui.editor.cursorDown", "tui.select.down":
		s.moveDown()
	case "tui.editor.cursorLeft":
		s.cursor = prevGrapheme(s.editBuffer, s.cursor)
	case "tui.editor.cursorRight":
		s.cursor = nextGrapheme(s.editBuffer, s.cursor)
	case "tui.editor.cursorWordLeft":
		s.cursor = s.wordLeft()
	case "tui.editor.cursorWordRight":
		s.cursor = s.wordRight()
	case "tui.editor.cursorLineStart":
		s.cursor = s.lineStart()
	case "tui.editor.cursorLineEnd":
		s.cursor = s.lineEnd()
	case "tui.editor.deleteCharBackward":
		s.deleteBack()
	case "tui.editor.deleteCharForward":
		s.deleteForward()
	case "tui.editor.deleteWordBackward":
		s.deleteWordBack()
	case "tui.editor.deleteWordForward":
		s.deleteWordForward()
	case "tui.editor.deleteToLineStart":
		s.deleteToStart()
	case "tui.editor.deleteToLineEnd":
		s.deleteToEnd()
	case "tui.editor.yank":
		s.yankFromRing()
	case "tui.editor.undo":
		s.undoEdit()
	case "tui.editor.redo":
		s.redoEdit()
	case "app.scroll.top":
		s.scrollTop()
	case "app.scroll.bottom":
		s.scrollBottom()
	case "tui.input.submit":
		// "\"+Enter continues the input on a new line instead of submitting:
		// the fallback for terminals that cannot report Shift+Enter.
		if s.backslashLineContinuation() {
			return
		}
		line := string(s.editBuffer)
		s.editBuffer = nil
		s.cursor = 0
		if strings.TrimSpace(line) != "" {
			s.recordHistory(line)
		}
		s.submit(ctx, line)
	case "tui.input.newLine":
		s.insertText("\n")
	case "tui.input.tab":
		if !s.completeToken() {
			s.syncCompletions()
		}
	case "tui.altScreen.pageUp":
		s.scrollUp()
	case "tui.altScreen.pageDown":
		s.scrollDown()
	case "tui.altScreen.lineUp":
		s.scrollWheel(s.scrollStep())
	case "tui.altScreen.lineDown":
		s.scrollWheel(-s.scrollStep())
	case "tui.altScreen.halfPageUp":
		s.scrollHalfUp()
	case "tui.altScreen.halfPageDown":
		s.scrollHalfDown()
	case "tui.altScreen.promptUp":
		s.promptJump(-1)
	case "tui.altScreen.promptDown":
		s.promptJump(1)
	case "app.interrupt":
		if s.busy {
			s.lastEscape = time.Time{}
			if s.execCancel != nil {
				s.execCancel()
			}
			if s.hasQueued() {
				s.sayService(s.dequeueToEditor())
			}
			s.sayService("aborting...")
			return
		}
		if len(s.editBuffer) > 0 {
			s.editBuffer = nil
			s.cursor = 0
			s.lastEscape = time.Time{}
			return
		}
		now := time.Now()
		if !s.lastEscape.IsZero() && now.Sub(s.lastEscape) <= doublePressWindow {
			s.lastEscape = time.Time{}
			switch normalizeDoubleEscapeAction(s.doubleEscapeAction) {
			case "tree":
				s.sayService(s.handleCommand("/tree"))
			case "fork":
				s.sayService(s.handleFork("fork", nil))
			case "none":
				// Double Escape intentionally does nothing.
			}
			return
		}
		s.lastEscape = now
	case "app.clear":
		now := time.Now()
		if !s.lastCtrlC.IsZero() && now.Sub(s.lastCtrlC) <= doublePressWindow {
			s.exited = true
			return
		}
		s.lastCtrlC = now
		if len(s.editBuffer) > 0 {
			s.editBuffer = nil
			s.cursor = 0
		} else {
			s.sayService("Press Ctrl+C again or Ctrl+D to exit.")
		}
	case "app.exit":
		if len(s.editBuffer) == 0 {
			s.exited = true
		} else {
			s.deleteForward()
		}
	case "app.thinking.cycle":
		level, err := s.cycleThinking(1)
		s.sayService("thinking: " + level)
		if err != nil {
			s.sayService("warning: save thinking level: " + err.Error())
		}
	case "app.message.followUp":
		line := s.expandPastes(string(s.editBuffer))
		s.editBuffer = nil
		s.cursor = 0
		if strings.TrimSpace(line) == "" {
			return
		}
		if s.busy {
			s.queueInput(line, true)
		} else {
			s.recordHistory(line)
			if s.rawMode && s.approvalCh != nil {
				s.recordPrompt(line)
				s.startExec(ctx, line)
			} else {
				s.submit(ctx, line)
			}
		}
	case "app.message.dequeue":
		s.sayService(s.dequeueToEditor())
	case "app.model.select":
		if out := s.handleCommand("/model"); out != "" {
			s.sayService(out)
		}
	case "app.model.cycle":
		s.sayService(s.cycleModel(1))
	case "app.model.cycleBackward":
		s.sayService(s.cycleModel(-1))
	case "app.message.copy":
		s.sayService(s.handleCopy())
	case "app.session.new":
		if out := s.handleCommand("/new"); out != "" {
			s.sayService(out)
		}
	case "app.session.tree":
		if out := s.handleCommand("/tree"); out != "" {
			s.sayService(out)
		}
	case "app.session.fork":
		if out := s.handleCommand("/fork"); out != "" {
			s.sayService(out)
		}
	case "app.session.resume":
		if out := s.handleCommand("/resume"); out != "" {
			s.sayService(out)
		}
	case "app.input.paste":
		s.pasteClipboard(ctx, fd)
	case "app.editor.external":
		if err := s.editExternally(); err != nil {
			s.sayService("error: external editor: " + err.Error())
		}
	case "app.tool.toggle":
		s.toolExpanded = !s.toolExpanded
		if s.toolExpanded {
			s.toolsRevealed = true
		}
		s.sayService("tool output: " + map[bool]string{true: "expanded", false: "collapsed"}[s.toolExpanded])
	case "app.thinking.toggle":
		s.thinkingExpanded = !s.thinkingExpanded
		if s.thinkingExpanded {
			s.thinkingRevealed = true
		}
		if s.hideThinking {
			s.hideThinking = false
		}
		s.sayService("thinking: " + map[bool]string{true: "expanded", false: "collapsed"}[s.thinkingExpanded])
	case "app.search":
		if s.rawMode {
			s.searchOpen = true
			s.searchQuery = ""
			s.searchIdx = 0
			s.updateSearchMatches()
		} else {
			s.sayService("usage: /search <text>")
		}
	case "app.subagent.picker":
		s.openSubagentPicker()
	case "app.subagent.next":
		s.cycleSubagentTab(1)
	case "app.subagent.prev":
		s.cycleSubagentTab(-1)
	case "app.subagent.tab1":
		s.selectSubagentTabNumber(1)
	case "app.subagent.tab2":
		s.selectSubagentTabNumber(2)
	case "app.subagent.tab3":
		s.selectSubagentTabNumber(3)
	case "app.subagent.tab4":
		s.selectSubagentTabNumber(4)
	case "app.subagent.tab5":
		s.selectSubagentTabNumber(5)
	case "app.subagent.tab6":
		s.selectSubagentTabNumber(6)
	case "app.subagent.tab7":
		s.selectSubagentTabNumber(7)
	case "app.subagent.tab8":
		s.selectSubagentTabNumber(8)
	case "app.subagent.tab9":
		s.selectSubagentTabNumber(9)
	case "app.subagent.prompt":
		s.togglePromptPanel()
	case "app.subagent.close":
		s.closeActiveSubagentTab()
	case "app.subagent.copyPrompt":
		s.sayService(s.handleCopySubagentPrompt())
	default:
		if key != "up" && key != "down" {
			s.resetPreferredCol()
		}
		s.resetYankCycle()
		switch key {
		case "delete":
			s.deleteForward()
		case "home":
			s.cursor = s.lineStart()
		case "end":
			s.cursor = s.lineEnd()
		case "left":
			s.cursor = prevGrapheme(s.editBuffer, s.cursor)
		case "right":
			s.cursor = nextGrapheme(s.editBuffer, s.cursor)
		case "up":
			s.moveUp()
		case "down":
			s.moveDown()
		case "pageup":
			s.scrollUp()
		case "pagedown":
			s.scrollDown()
		}
	}
}

func (s *session) handleRawEscape(ctx context.Context, fd uintptr, out *os.File) {
	next, ok, err := readInputByte(s.rawReader, fd, inputPollTimeout)
	if err != nil || !ok {
		s.handleKeyName(ctx, "escape", fd, out)
		return
	}
	switch next {
	case ']':
		// OSC reply (for example late palette response): consume through BEL/ST.
		buf := []byte{'\x1b', ']'}
		for i := 0; i < 512; i++ {
			cb, ok, err := readInputByte(s.rawReader, fd, inputReadTimeout)
			if err != nil || !ok {
				break
			}
			buf = append(buf, cb)
			if cb == 0x07 {
				break
			}
			if cb == '\\' && len(buf) >= 2 && buf[len(buf)-2] == 0x1b {
				break
			}
		}
		s.applyLatePaletteResponses(string(buf))
		return
	case '_':
		// APC reply (Kitty graphics query): consume through ST and apply so
		// the reply never reaches the editor as text (D-234).
		buf := []byte{'\x1b', '_'}
		for i := 0; i < 4096; i++ {
			cb, ok, err := readInputByte(s.rawReader, fd, inputReadTimeout)
			if err != nil || !ok {
				break
			}
			buf = append(buf, cb)
			if cb == '\\' && len(buf) >= 2 && buf[len(buf)-2] == 0x1b {
				break
			}
		}
		s.applyLateKittyGraphics(string(buf))
		return
	case 27:
		// Two back-to-back Escape bytes: process both presses so the
		// doubleEscapeAction threshold sees them.
		s.handleKeyName(ctx, "escape", fd, out)
		s.handleKeyName(ctx, "escape", fd, out)
		return
	case '\r', '\n':
		s.handleKeyName(ctx, "shift+enter", fd, out)
		return
	case 127, 8:
		s.handleKeyName(ctx, "alt+backspace", fd, out)
		return
	case '[', 'O':
		s.dispatchEscape(ctx, s.readEscapeTail(fd), fd, out)
		return
	default:
		if next >= 32 && next < 127 {
			s.handleKeyName(ctx, "alt+"+strings.ToLower(string(next)), fd, out)
		}
		return
	}
}

// readEscapeTail reads the remainder of a CSI/SS3 sequence up to its final
// byte. Mouse reports and function keys are consumed as one unit so they are
// never inserted into the editor as text.
func (s *session) readEscapeTail(fd uintptr) string {
	var seq strings.Builder
	for i := 0; i < 32; i++ {
		cb, ok, err := readInputByte(s.rawReader, fd, inputReadTimeout)
		if err != nil || !ok {
			break
		}
		seq.WriteByte(cb)
		if (cb >= 'A' && cb <= 'Z') || (cb >= 'a' && cb <= 'z') || cb == '~' || cb == 'M' || cb == 'm' {
			break
		}
	}
	return seq.String()
}

// parseEscapeKeySequence decodes CSI-u ("<codepoint>;<mod>u") and
// modifyOtherKeys ("27;<mod>;<codepoint>~") sequences into normalized key
// names so ctrl/alt/shift combinations can be remapped.
func parseEscapeKeySequence(seq string) string {
	var cp, mod int
	if strings.HasSuffix(seq, "u") {
		parts := strings.Split(strings.TrimSuffix(seq, "u"), ";")
		if len(parts) < 1 || len(parts) > 2 {
			return ""
		}
		if _, err := fmt.Sscanf(parts[0], "%d", &cp); err != nil {
			return ""
		}
		if len(parts) == 2 {
			modPart := parts[1]
			eventType := 1
			if idx := strings.IndexByte(modPart, ':'); idx >= 0 {
				if _, err := fmt.Sscanf(modPart[idx+1:], "%d", &eventType); err != nil {
					return ""
				}
				modPart = modPart[:idx]
			}
			if eventType == 3 {
				return "" // key release: ignore
			}
			if _, err := fmt.Sscanf(modPart, "%d", &mod); err != nil {
				return ""
			}
		}
	} else if strings.HasSuffix(seq, "~") {
		parts := strings.Split(strings.TrimSuffix(seq, "~"), ";")
		if len(parts) != 3 || parts[0] != "27" {
			return ""
		}
		if _, err := fmt.Sscanf(parts[1], "%d", &mod); err != nil {
			return ""
		}
		if _, err := fmt.Sscanf(parts[2], "%d", &cp); err != nil {
			return ""
		}
	} else {
		return ""
	}
	if cp <= 0 {
		return ""
	}
	var key string
	switch cp {
	case 9:
		key = "tab"
	case 13:
		key = "enter"
	case 27:
		key = "escape"
	case 32:
		key = "space"
	case 127:
		key = "backspace"
	default:
		if cp >= 33 && cp <= 126 {
			key = strings.ToLower(string(rune(cp)))
		}
	}
	if key == "" {
		return ""
	}
	m := mod - 1
	if mod <= 0 || m <= 0 {
		return normalizeKeyName(key)
	}
	var mods []string
	if m&4 != 0 {
		mods = append(mods, "ctrl")
	}
	if m&2 != 0 {
		mods = append(mods, "alt")
	}
	if m&1 != 0 {
		mods = append(mods, "shift")
	}
	if m&8 != 0 {
		mods = append(mods, "super")
	}
	if len(mods) == 0 {
		return normalizeKeyName(key)
	}
	return normalizeKeyName(strings.Join(append(mods, key), "+"))
}

func (s *session) dispatchEscape(ctx context.Context, seq string, fd uintptr, out *os.File) {
	if seq == "200~" {
		paste := s.readBracketedPaste(fd)
		// Read-only observation and the handbook pager consume pasted input
		// without buffering it into the hidden editor.
		if s.observing != "" || s.handbookPager != nil {
			return
		}
		s.insertPaste(paste)
		return
	}
	if strings.HasPrefix(seq, "<") {
		if b, x, y, press, ok := parseSGRMouse(seq); ok {
			s.handleMouse(b, x, y, press, out)
		}
		return
	}
	// Late reply to the Kitty keyboard protocol query (CSI ? <flags> u):
	// enable the protocol so modified keys such as Ctrl+Enter arrive.
	if strings.HasPrefix(seq, "?") && kittyFlagsRe.MatchString("\x1b["+seq) {
		s.enableLateKeyProtocol()
		return
	}
	// Reply to the cell-size query (CSI 6 ; height ; width t): store the cell
	// geometry so inline images scale to the real terminal cells (D-148).
	if cell, ok := parseCellSizeResponse(seq); ok {
		s.applyImageCellSize(cell)
		return
	}
	key := ""
	switch seq {
	case "A":
		key = "up"
	case "B":
		key = "down"
	case "C":
		key = "right"
	case "D":
		key = "left"
	case "1;5H":
		key = "ctrl+home"
	case "1;5F":
		key = "ctrl+end"
	case "H", "1~", "7~":
		key = "home"
	case "F", "4~", "8~":
		key = "end"
	case "90;6u", "1;6Z":
		key = "ctrl+shift+z"
	case "3~":
		key = "delete"
	case "5~":
		key = "pageup"
	case "6~":
		key = "pagedown"
	case "1;5A":
		key = "ctrl+up"
	case "1;5B":
		key = "ctrl+down"
	case "1;6A":
		key = "ctrl+shift+up"
	case "1;6B":
		key = "ctrl+shift+down"
	case "5;2~":
		key = "shift+pageup"
	case "6;2~":
		key = "shift+pagedown"
	case "Z":
		key = "shift+tab"
	case "1;3D", "1;5D":
		key = "alt+left"
	case "1;3C", "1;5C":
		key = "alt+right"
	case "1;2A":
		key = "shift+up"
	case "1;2B":
		key = "shift+down"
	case "1;3A", "1;4A":
		key = "alt+up"
	case "1;3B", "1;4B":
		key = "alt+down"
	case "13;2u", "27;2;13~":
		key = "shift+enter"
	case "13;3u", "27;3;13~":
		key = "alt+enter"
	case "2~":
		key = "insert"
	}
	if key == "" {
		key = parseEscapeKeySequence(seq)
	}
	if key == "" && strings.HasSuffix(seq, "~") {
		key = seq
	}
	if key != "" {
		s.handleKeyName(ctx, key, fd, out)
	}
}

// readBracketedPaste reads a bracketed paste payload until ESC[201~ and
// returns the raw text.
func (s *session) readBracketedPaste(fd uintptr) string {
	const end = "\x1b[201~"
	buf := make([]byte, 0, maxPasteSnapshotBytes)
	for {
		cb, ok, err := readInputByte(s.rawReader, fd, pasteReadTimeout)
		if err != nil || !ok {
			break
		}
		buf = append(buf, cb)
		if len(buf) >= len(end) && string(buf[len(buf)-len(end):]) == end {
			return string(buf[:len(buf)-len(end)])
		}
	}
	return string(buf)
}

// parseSGRMouse parses SGR mouse sequence "<b;x;yM/m".
func parseSGRMouse(seq string) (button, x, y int, press bool, ok bool) {
	if len(seq) < 2 || seq[0] != '<' {
		return 0, 0, 0, false, false
	}
	press = seq[len(seq)-1] == 'M'
	parts := strings.Split(seq[1:len(seq)-1], ";")
	if len(parts) != 3 {
		return 0, 0, 0, false, false
	}
	if _, err := fmt.Sscanf(parts[0], "%d", &button); err != nil {
		return 0, 0, 0, false, false
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &x); err != nil {
		return 0, 0, 0, false, false
	}
	if _, err := fmt.Sscanf(parts[2], "%d", &y); err != nil {
		return 0, 0, 0, false, false
	}
	return button, x, y, press, true
}

func (s *session) handleMouse(button, x, y int, press bool, out *os.File) {
	if s.handbookPager != nil {
		// The modal handbook pager owns the wheel; other mouse events must not
		// change the hidden transcript or selection.
		if button&scrollWheelUp != 0 {
			switch button & 3 {
			case 0:
				s.scrollHandbook(-s.scrollStep())
			case 1:
				s.scrollHandbook(s.scrollStep())
			}
		}
		return
	}
	// Wheel events: 64 = up, 65 = down; ignore motion bit (32). The step is
	// configurable (scroll-lines bounds/default from config) so chat scrolling is gentle.
	if button&scrollWheelUp != 0 {
		// An expanded prompt panel scrolls its own content (REQ-TUI-035,
		// REQ-TUI-042); otherwise the wheel scrolls the transcript.
		if p := s.activePromptPanel(); p != nil {
			switch button & 3 {
			case 0:
				p.scrollBy(-s.scrollStep())
			case 1:
				p.scrollBy(s.scrollStep())
			}
			return
		}
		switch button & 3 {
		case 0:
			s.scrollWheel(s.scrollStep())
		case 1:
			s.scrollWheel(-s.scrollStep())
		}
		return
	}
	if button&3 == 0 && !press && s.scrollbarDragging {
		s.scrollbarDragging = false
		s.touchScrollbar()
		return
	}
	// Drag motion belongs to the gesture that began at mouse-down, even
	// if the pointer crosses between the text and the scrollbar column.
	if button&32 != 0 {
		s.linkClick = false
		if s.scrollbarDragging && button&3 == 0 {
			s.jumpScrollbar(y)
		} else if s.editorSel.active && s.editorSel.drag {
			if row, col, ok := s.editorSelectionCell(x, y); ok {
				s.editorSelectionExtend(row, col)
			}
		} else if s.selection.active && s.selection.drag {
			s.extendSelection(x, y)
		}
		return
	}
	if !press {
		click := s.linkClick
		s.linkClick = false
		if button == 0 && click && s.clickVisibleLink(x, y) {
			s.clearSelection()
			return
		}
		if button&3 == 0 && s.editorSel.active && s.editorSel.drag {
			s.editorSelectionFinish()
		}
		if button&3 == 0 && s.selection.drag {
			s.finishSelection()
		}
		return
	}
	s.scrollbarDragging = false
	if button&3 == 0 && s.scrollbarShown && x == s.renderedCols && y >= 1 && y <= s.renderedVisible {
		s.clearSelection()
		s.scrollbarDragging = true
		s.jumpScrollbar(y)
		return
	}
	if button&3 == 2 {
		// Right click: copy the OSC 8 URL under the cursor, or the selection.
		if line, col, ok := s.screenToTranscriptCell(x, y); ok && line < len(s.renderedAll) {
			if url := linkAt(s.renderedAll[line], col+1); url != "" {
				s.copyToClipboard(url)
				return
			}
		}
		if text := s.selectedText(); text != "" {
			s.copyToClipboard(text)
		}
		return
	}
	if button&3 == 0 {
		// Left click on the sub: footer badge opens the subagent picker.
		if s.subBadgeWidth > 0 && y == s.subBadgeRow && x >= s.subBadgeCol && x < s.subBadgeCol+s.subBadgeWidth {
			s.openSubagentPicker()
			return
		}
		// Click on a subagent tab switches the observed tab.
		for _, z := range s.tabHits {
			if y == z.Row && x >= z.Col && x < z.Col+z.Width {
				s.selectSubagentTab(z.ID)
				return
			}
		}
	}
	// Left click on the lower prompt panel rule toggles the unified prompt
	// panel of the active tab: the session prompt history on main
	// (REQ-TUI-042) or the task prompt on a subagent tab (REQ-TUI-035).
	if button&3 == 0 && s.activePromptRuleRow() > 0 && y == s.activePromptRuleRow() {
		s.togglePromptPanel()
		return
	}
	// Left click on the Alt+W hint closes a finished observed subagent tab
	// (REQ-TUI-036).
	if button&3 == 0 && s.observing != "" && s.subCloseHintWidth > 0 && y == s.subCloseHintRow && x >= s.subCloseHintCol && x < s.subCloseHintCol+s.subCloseHintWidth {
		if s.closeActiveSubagentTab() && s.picker == "subagents" {
			s.closePicker()
		}
		return
	}
	// Left click on the jump-to-latest indicator returns to the live tail
	// (pi behavior).
	if button&3 == 0 && s.jumpWidth > 0 && y == s.jumpRow && x >= s.jumpCol && x < s.jumpCol+s.jumpWidth {
		s.scrollBottom()
		return
	}
	// Left click in the editor positions the cursor and selects: a single
	// click places the cursor, a double click selects the word and a triple
	// click the whole visual line (pi selection granularity); dragging extends
	// the selection.
	if button&3 == 0 && s.observing == "" && x >= 1 {
		if row, col, ok := s.editorSelectionCell(x, y); ok {
			s.setCursorForEditorCell(row, col)
			word, hasWord := wordRangeAt(s.editorLinesRendered[row], col)
			count := s.advanceClickCount(time.Now(), y, false, word, hasWord)
			switch count {
			case 2:
				if hasWord {
					s.editorSel = editorSelection{active: true, drag: true, gran: "word",
						aRow: row, aCol: word.start, hRow: row, hCol: word.end, wStart: word.start, wEnd: word.end}
					return
				}
			case 3:
				s.editorSel = editorSelection{active: true, drag: true, gran: "line",
					aRow: row, aCol: 0, hRow: row, hCol: VisibleWidthLine(s.editorLinesRendered[row]), lEnd: VisibleWidthLine(s.editorLinesRendered[row])}
				return
			}
			s.editorSelectionStart(row, col)
			return
		}
	}
	// Only transcript gestures can activate links.
	if button&3 == 0 && y >= 1 {
		line, col, history := s.historyCell(x, y)
		if !history {
			line, col, _ = s.screenToTranscriptCell(x, y)
		}
		if !history && y > s.renderedVisible {
			return
		}
		// Double click selects the word and triple click the whole rendered
		// line under the pointer (pi selection granularity); a single click
		// keeps the character selection.
		word, hasWord := s.wordSelectionAt(s.selectionSourceLineFor(line, history), col)
		count := s.advanceClickCount(time.Now(), y, history, word, hasWord)
		switch count {
		case 2:
			if hasWord {
				s.beginWordSelection(line, col, history, word)
				return
			}
		case 3:
			s.beginLineSelection(line, col, history)
			return
		}
		s.linkClick = button == 0 && y <= s.renderedVisible
		s.startSelection(x, y)
	}
}

// selectionSourceLineFor returns the rendered source line of a selection
// gesture on the transcript or the prompt history panel.
func (s *session) selectionSourceLineFor(line int, history bool) string {
	lines := s.renderedAll
	if history {
		lines = s.renderedHistory
	}
	if line < 0 || line >= len(lines) {
		return ""
	}
	return lines[line]
}

// setCursorForEditorCell uses the same rune boundaries and column limits as
// keyboard navigation, including when several visual rows have identical text.
func (s *session) setCursorForEditorCell(row, col int) {
	rows := editorVisualRows(s.editBuffer, s.editorWrapWidth())
	if row < 0 || row >= len(rows) {
		return
	}
	target := rows[row]
	col = min(col, editorRowMaxVisualCol(s.editBuffer, rows, row))
	s.cursor = target.start + editorRuneIndexAtVisualCol(s.editBuffer[target.start:target.end], col)
	s.resetPreferredCol()
}

func (s *session) scrollTop() {
	s.touchScrollbar()
	s.setScrollOffset(scrollMaxOffset)
}

func (s *session) scrollBottom() {
	s.touchScrollbar()
	s.setScrollOffset(0)
}

func (s *session) scrollStep() int {
	if raw := strings.ToLower(strings.TrimSpace(s.cfg.FullscreenWheelScrollLines)); raw != "" && raw != "auto" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= config.MaxFullscreenWheelScrollLines {
			return n
		}
	}
	n := s.cfg.ScrollLines
	if n < config.MinScrollLines || n > config.MaxScrollLines {
		n = config.DefaultScrollLines
	}
	return n
}

func (s *session) scrollWheel(lines int) {
	if lines == 0 {
		return
	}
	s.touchScrollbar()
	s.setScrollOffset(s.scroll + lines)
}

func (s *session) scrollUp() {
	s.touchScrollbar()
	page := pageScrollLines
	if f, ok := s.out.(*os.File); ok {
		_, rows := termSize(f)
		page = rows - pageScrollReserve
		if page < 1 {
			page = 1
		}
	}
	next := s.scroll + page
	if max := len(s.transcript); next > max {
		next = max
	}
	s.setScrollOffset(next)
}

func (s *session) scrollDown() {
	s.touchScrollbar()
	page := pageScrollLines
	if f, ok := s.out.(*os.File); ok {
		_, rows := termSize(f)
		page = rows - pageScrollReserve
		if page < 1 {
			page = 1
		}
	}
	s.setScrollOffset(s.scroll - page)
}

func (s *session) filteredModels() []config.ModelEntry {
	rows := s.cfg.ListModels()
	if len(s.modelPatterns) > 0 {
		rows = config.FilterModelsByPatterns(rows, s.modelPatterns)
	}
	return rows
}

// completeLine uses the same branch boundary as the fullscreen editor.
func (s *session) completeLine(line string, cursor int) (string, int, bool) {
	runes := []rune(line)
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}
	s.editBuffer = runes
	s.cursor = cursor
	if !s.completeToken() {
		return line, cursor, false
	}
	return string(s.editBuffer), s.cursor, true
}

func (s *session) selectModel(ref string) string {
	resolved, err := s.cfg.Resolve(ref)
	if err != nil {
		// Preserve legacy /model behavior: syntactically valid references are
		// accepted even if not present in the current configuration.
		if prov, mod, thinking, perr := config.ParseModelRef(ref); perr == nil {
			norm := prov + "/" + mod
			if thinking != "" {
				norm += ":" + thinking
			}
			s.modelRef = norm
			s.syncThinkingFromModelRef(norm)
			s.emitExtension("model_select", map[string]any{"model": s.modelRef})
			if rerr := config.RecordLastModel(s.agentDir(), s.modelRef); rerr != nil {
				return "model: " + s.modelRef + " (warning: " + rerr.Error() + ")"
			}
			return "model: " + s.modelRef
		}
		return "error: " + err.Error()
	}
	s.modelRef = resolved.Ref
	s.syncThinkingFromModelRef(resolved.Ref)
	s.emitExtension("model_select", map[string]any{"model": s.modelRef})
	if err := config.RecordLastModel(s.agentDir(), resolved.Ref); err != nil {
		return "model: " + s.modelRef + " (warning: " + err.Error() + ")"
	}
	return "model: " + s.modelRef
}

func (s *session) cycleModel(dir int) string {
	rows := s.filteredModels()
	if len(rows) == 0 {
		return "error: no models match --models patterns"
	}
	cur := 0
	for i, m := range rows {
		if m.Ref == s.modelRef {
			cur = i
			break
		}
	}
	idx := (cur + dir + len(rows)) % len(rows)
	s.modelRef = rows[idx].Ref
	s.syncThinkingFromModelRef(s.modelRef)
	s.emitExtension("model_select", map[string]any{"model": s.modelRef})
	if err := config.RecordLastModel(s.agentDir(), s.modelRef); err != nil {
		return "model: " + s.modelRef + " (warning: " + err.Error() + ")"
	}
	return "model: " + s.modelRef
}

func (s *session) pickerLabel() string {
	switch s.picker {
	case "session":
		return "session> "
	case "tree":
		return "tree> "
	case "subagents":
		return "subagents> "
	case "copy-link":
		return s.tr("link.picker") + " "
	case "load-image":
		return s.tr("image.picker") + " "
	}
	return "picker> "
}

func (s *session) pickerPrompt() string {
	switch s.picker {
	case "session":
		return "select session (type number or id, 0 cancel):"
	case "tree":
		return "select message to fork from (type number or 0 cancel):"
	case "subagents":
		return "select subagent (type number or 0 cancel):"
	}
	return "select item (type number or 0 cancel):"
}

// pickerPanelWrap returns the maximum visible width of one picker panel row.
// A panel is rendered as editor input, which soft-wraps at
// editorWrapWidthFor(cols); a wider row would be split into an orphan second
// row and break the dock layout (REQ-TUI-015, REQ-TUI-031).
func pickerPanelWrap(cols int) int {
	if w := editorWrapWidthFor(cols); w > 0 {
		return w
	}
	return 1
}

// pickerPanelItemWidth returns the room left for item text after the
// two-column selection marker on a picker panel row.
func pickerPanelItemWidth(wrap int) int {
	if w := wrap - 2; w > 0 {
		return w
	}
	return 1
}

// pickerPanelLines renders a readable picker list in the editor area: the
// header shows the prompt and position, and up to half the terminal height is
// used for visible items so model selection shows a fuller list at once.
func (s *session) pickerPanelLines(cols, rows int) []string {
	if cols < minPopupWidth {
		cols = minPopupWidth
	}
	if rows < minLayoutRows {
		rows = minLayoutRows
	}
	label := s.pickerLabel()
	if s.picker == "subagents" {
		return s.subagentPickerPanelLines(cols, rows)
	}
	if s.picker == "session" {
		return s.sessionPickerPanelLines(cols, rows)
	}
	if s.picker == "tree" {
		return s.treePickerPanelLines(cols, rows)
	}
	if len(s.pickerItems) == 0 {
		return []string{label}
	}
	wrap := pickerPanelWrap(cols)
	idx := s.pickerIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.pickerItems) {
		idx = len(s.pickerItems) - 1
	}
	header := fmt.Sprintf("%s%d/%d %s", label, idx+1, len(s.pickerItems), s.pickerItems[idx])
	header = markdownTruncatePlain(header, wrap)
	maxHeight := rows / maxPopupHeightDivisor
	if maxHeight < minPopupHeight {
		maxHeight = minPopupHeight
	}
	itemRows := maxHeight - 1
	if itemRows > len(s.pickerItems) {
		itemRows = len(s.pickerItems)
	}
	start := 0
	if idx >= itemRows {
		start = idx - itemRows + 1
	}
	end := start + itemRows
	if end > len(s.pickerItems) {
		end = len(s.pickerItems)
	}
	lines := []string{header}
	for i := start; i < end; i++ {
		mark := "  "
		if i == idx {
			mark = "→ "
		}
		lines = append(lines, mark+truncateWithEllipsis(s.pickerItems[i], pickerPanelItemWidth(wrap)))
	}
	return lines
}

func markdownTruncatePlain(s string, width int) string {
	if width <= 0 {
		return s
	}
	return truncateWithEllipsis(s, width)
}

func (s *session) selectPickerIndex(idx int) string {
	if idx < 0 || idx >= len(s.pickerItems) {
		return ""
	}
	ref := s.pickerItems[idx]
	kind := s.picker
	if kind == "copy-link" || kind == "load-image" {
		s.useVisibleLink(ref, kind == "load-image")
		s.closePicker()
		return ""
	}
	if kind == "session" && idx < len(s.pickerRefs) {
		ref = s.pickerRefs[idx]
	}
	var keep int
	if kind == "tree" && idx < len(s.pickerTree) {
		keep = s.pickerTree[idx]
	}
	subagentID := ""
	if kind == "subagents" && idx < len(s.pickerSubagentIDs) {
		subagentID = s.pickerSubagentIDs[idx]
	}
	s.picker = ""
	s.pickerTree = nil
	s.pickerSubagentIDs = nil
	s.pickerItems = nil
	s.pickerRefs = nil
	s.pickerMode = ""
	s.pickerConfirmID = ""
	s.pickerRenameID = ""
	s.pickerRenameInput = nil
	switch kind {
	case "session":
		return s.loadSessionRef(ref)
	case "tree":
		return s.forkSessionPrefix("fork", keep)
	case "subagents":
		s.selectSubagentTab(subagentID)
		return ""
	}
	return ""
}

// subagentPickerPanelLines renders the subagent picker dock list with its
// header, hint and live items (REQ-TUI-031, SPEC-T §2.1.9 в). The header
// carries the position counter that the "type number" hint refers to
// (REQ-TUI-015), and every row fits the editor wrap width so the dock list is
// never split into wrapped orphan rows.
func (s *session) subagentPickerPanelLines(cols, rows int) []string {
	label := "subagents> "
	hint := s.pickerPrompt()
	wrap := pickerPanelWrap(cols)
	maxHeight := rows / maxPopupHeightDivisor
	if maxHeight < minPopupHeight {
		maxHeight = minPopupHeight
	}
	itemRows := maxHeight - 2
	if itemRows < 1 {
		itemRows = 1
	}
	idx := s.pickerIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.pickerItems) {
		idx = len(s.pickerItems) - 1
	}
	header := label
	if len(s.pickerItems) > 0 {
		header = fmt.Sprintf("%s%d/%d", label, idx+1, len(s.pickerItems))
	}
	lines := []string{truncateWithEllipsis(header, wrap)}
	if len(s.pickerItems) == 0 {
		if itemRows >= 1 {
			lines = append(lines, truncateWithEllipsis("no subagents", wrap))
		}
		if s.pickerNotice != "" && len(lines) < maxHeight {
			lines = append(lines, truncateWithEllipsis(s.pickerNotice, wrap))
		}
		if len(lines) < maxHeight {
			lines = append(lines, truncateWithEllipsis(hint, wrap))
		}
		return lines
	}
	if len(lines) < maxHeight {
		lines = append(lines, truncateWithEllipsis(hint, wrap))
	}
	if s.pickerNotice != "" && len(lines) < maxHeight {
		lines = append(lines, truncateWithEllipsis(s.pickerNotice, wrap))
	}
	itemRows = maxHeight - len(lines)
	if itemRows < 1 {
		itemRows = 1
	}
	start := 0
	if idx >= itemRows {
		start = idx - itemRows + 1
	}
	end := start + itemRows
	if end > len(s.pickerItems) {
		end = len(s.pickerItems)
	}
	for i := start; i < end; i++ {
		mark := "  "
		if i == idx {
			mark = "→ "
		}
		lines = append(lines, mark+truncateWithEllipsis(s.pickerItems[i], pickerPanelItemWidth(wrap)))
	}
	return lines
}

func (s *session) openSessionPicker() string {
	return s.openSessionPickerQuery("")
}

func (s *session) handlePickerInput(line string) string {
	line = strings.TrimSpace(line)
	kind := s.picker
	if kind == "subagents" {
		if strings.EqualFold(line, "main") {
			s.picker = ""
			s.pickerSubagentIDs = nil
			s.pickerItems = nil
			s.pickerNotice = ""
			s.selectSubagentTab("")
			return ""
		}
		if line == "" || line == "0" || strings.EqualFold(line, "q") || strings.EqualFold(line, "cancel") || strings.EqualFold(line, "esc") || strings.EqualFold(line, "escape") {
			s.picker = ""
			s.pickerSubagentIDs = nil
			s.pickerItems = nil
			s.pickerNotice = ""
			if s.observing != "" {
				s.selectSubagentTab("")
			}
			return "subagent selection cancelled"
		}
		var idx int
		if _, err := fmt.Sscanf(line, "%d", &idx); err == nil && idx >= 1 && idx <= len(s.pickerItems) {
			s.selectPickerIndex(idx - 1)
			return ""
		}
		s.picker = ""
		s.pickerSubagentIDs = nil
		s.pickerItems = nil
		s.pickerNotice = ""
		return "error: invalid subagent selection (use number or 0 cancel)"
	}
	if line == "" || line == "0" || strings.EqualFold(line, "q") || strings.EqualFold(line, "cancel") {
		s.picker = ""
		s.pickerTree = nil
		switch kind {
		case "session":
			return "session selection cancelled"
		case "tree":
			return "tree selection cancelled"
		}
		return "model selection cancelled"
	}
	var idx int
	if _, err := fmt.Sscanf(line, "%d", &idx); err == nil && idx >= 1 && idx <= len(s.pickerItems) {
		if out := s.selectPickerIndex(idx - 1); out != "" {
			return out
		}
	}
	if kind == "session" {
		s.picker = ""
		return s.loadSessionRef(line)
	}
	if kind == "tree" {
		s.picker = ""
		s.pickerTree = nil
		return "error: invalid message selection (use number or 0 cancel)"
	}
	s.picker = ""
	return "error: unknown picker"
}

func (s *session) closePicker() {
	kind := s.picker
	s.picker = ""
	s.pickerTree = nil
	s.pickerSubagentIDs = nil
	s.pickerItems = nil
	s.pickerRefs = nil
	s.pickerMode = ""
	s.pickerConfirmID = ""
	s.pickerRenameID = ""
	s.pickerRenameInput = nil
	if kind == "session" {
		s.pickerSessionQuery = ""
		s.pickerNotice = ""
	}
	if kind == "tree" {
		s.treeQuery = ""
	}
	if kind == "subagents" {
		s.pickerNotice = ""
	}
	if kind == "subagents" && s.observing != "" {
		s.selectSubagentTab("")
	}
}

// pickerNumberKey handles the number keys promised by the picker hint
// "type number or 0 cancel" (REQ-TUI-031): a digit selects the item with that
// 1-based position (the counter shown in the panel header) and "0" cancels.
func (s *session) pickerNumberKey(b byte) {
	if b == '0' {
		s.closePicker()
		return
	}
	if n := int(b - '0'); n >= 1 && n <= len(s.pickerItems) {
		s.pickerIdx = n - 1
	}
}

func (s *session) handlePickerRawKey(b byte) {
	if s.picker == "session" && s.handleSessionPickerByte(b) {
		return
	}
	if s.picker == "tree" && s.handleTreePickerByte(b) {
		return
	}
	switch b {
	case 27, 3:
		// Esc and Ctrl+C close the picker without side effects and return
		// the editor (REQ-TUI-015).
		s.closePicker()
	case 13:
		if len(s.pickerItems) > 0 {
			if out := s.selectPickerIndex(s.pickerIdx); out != "" {
				s.sayService(out)
			}
		}
		s.closePicker()
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		s.pickerNumberKey(b)
	case 'k':
		if s.pickerIdx > 0 {
			s.pickerIdx--
		}
	case 'j':
		if s.pickerIdx < len(s.pickerItems)-1 {
			s.pickerIdx++
		}
	}
}

func (s *session) handlePickerRawKeySeq(key string) bool {
	if s.picker == "" {
		return false
	}
	if s.picker == "session" && s.handleSessionPickerKey(key) {
		return true
	}
	if s.picker == "tree" && s.handleTreePickerKey(key) {
		return true
	}
	if s.picker == "subagents" {
		switch s.keyAction(key) {
		case "app.subagent.copyPrompt":
			msg := s.handleCopySubagentPrompt()
			s.pickerNotice = msg
			s.sayService(msg)
			return true
		case "app.subagent.close":
			if s.observing != "" && s.closeActiveSubagentTab() {
				s.closePicker()
			}
			return true
		case "app.subagent.prompt":
			if s.observing != "" {
				s.selectSubagentTab(s.observing)
				if !s.subPrompt.expanded {
					s.togglePromptPanel()
				}
			}
			return true
		}
	}
	switch key {
	case "up":
		if s.pickerIdx > 0 {
			s.pickerIdx--
		}
	case "down":
		if s.pickerIdx < len(s.pickerItems)-1 {
			s.pickerIdx++
		}
	case "enter":
		if len(s.pickerItems) > 0 {
			if out := s.selectPickerIndex(s.pickerIdx); out != "" {
				s.sayService(out)
			}
		}
		s.closePicker()
	case "escape", "ctrl+c":
		// Esc and Ctrl+C close the picker without side effects (REQ-TUI-015).
		s.closePicker()
	}
	return true
}

// handleApprovalInput handles one raw input byte while an approval prompt is
// active. Mouse reports and escape sequences are consumed as input events
// (never as approval letters or editor text); a bare Escape denies.
func (s *session) handleApprovalInput(b byte, fd uintptr, out *os.File) {
	if s.trustMenu != nil {
		s.handleTrustMenuRawByte(b, fd, out)
		return
	}
	if b == 27 {
		next, ok, err := readInputByte(s.rawReader, fd, inputReadTimeout)
		if err != nil || !ok {
			s.handleApprovalKey('d')
			return
		}
		switch next {
		case '[':
			seq := s.readEscapeTail(fd)
			if seq == "M" {
				// Legacy X10 mouse report: consume button/x/y bytes.
				for i := 0; i < 3; i++ {
					if _, ok, err := readInputByte(s.rawReader, fd, inputReadTimeout); err != nil || !ok {
						break
					}
				}
				return
			}
			if strings.HasPrefix(seq, "<") {
				if btn, x, y, press, ok := parseSGRMouse(seq); ok {
					s.handleMouse(btn, x, y, press, out)
				}
			}
		case 'O':
			_ = s.readEscapeTail(fd)
		}
		return
	}
	if b == '?' || b == 'h' || b == 'H' {
		if s.pendingApproval != nil {
			s.sayHighlightedTrustHelp(approvalHelpText(s.pendingApproval.req))
		}
		return
	}
	if b == '\r' || b == '\n' {
		if s.pendingApproval != nil && s.pendingApproval.req.Tool == "bash" {
			s.handleApprovalKey('B')
		} else {
			s.handleApprovalKey('P')
		}
		return
	}
	if b < 32 || b == 127 {
		return
	}
	s.handleApprovalKey(b)
}

func (s *session) handleApprovalKey(b byte) {
	call := s.pendingApproval
	if call == nil {
		return
	}
	d := approvalDecisionFromRaw(string(b), call.req)
	s.pendingApproval = nil
	line := approvalDecisionLine(d, call.req)
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{line}, Roles: []string{classifyServiceRole(line)}})
	select {
	case call.resp <- d:
	default:
	}
}

// approvalDecisionFromRaw decodes the one-letter line/raw approval answer.
// Uppercase keys request a directory subtree grant only for path tools; for
// other tools (for example bash) they act as their lowercase exact-action
// scope instead of producing an invalid directory grant.
func approvalDecisionFromRaw(raw string, req core.ApprovalRequest) core.ApprovalDecision {
	if len(raw) == 0 {
		return core.ApprovalDeny
	}
	dirCapable := core.DirectoryCapability(req.Tool) != ""
	if req.Tool == "bash" {
		switch raw[0] {
		case 'b':
			return core.ApprovalShellSession
		case 'B':
			return core.ApprovalShellProject
		}
	}
	switch raw[0] {
	case 'o', 'y':
		return core.ApprovalOnce
	case 'O', 'Y':
		if dirCapable {
			return core.ApprovalDirOnce
		}
		return core.ApprovalOnce
	case 's':
		return core.ApprovalSession
	case 'S':
		if dirCapable {
			return core.ApprovalDirSession
		}
		return core.ApprovalSession
	case 'p':
		return core.ApprovalProject
	case 'P':
		if dirCapable {
			return core.ApprovalDirProject
		}
		return core.ApprovalProject
	case 'g', 'a':
		return core.ApprovalGlobal
	case 'G', 'A':
		if dirCapable {
			return core.ApprovalDirGlobal
		}
		return core.ApprovalGlobal
	default:
		return core.ApprovalDeny
	}
}

// EOF: "editor.go"
