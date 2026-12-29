// File: "selection.go"

package tui

import (
	"context"
	"strings"

	"github.com/azorg/we/pkg/textwidth"
)

type textSelection struct {
	active  bool
	history bool
	drag    bool
	anchor  int
	alines  int
	acol    int
	head    int
	hline   int
	hcol    int

	// gran is the click granularity of the current gesture: "word" after a
	// double click and "line" after a triple click extend the selection by
	// whole words/lines while dragging (pi selectionGranularity).
	gran string

	// wordStart/wordEnd are the column span of the clicked word (double
	// click) and lineStart/lineEnd the span of the clicked line (triple
	// click); they bound the initial drag extension.
	wordStart int
	wordEnd   int
	lineStart int
	lineEnd   int
}

func (s *session) selectionRange() (l1, c1, l2, c2 int, ok bool) {
	if !s.selection.active {
		return 0, 0, 0, 0, false
	}
	l1, c1, l2, c2 = s.selection.alines, s.selection.acol, s.selection.hline, s.selection.hcol
	if l2 < l1 || (l2 == l1 && c2 < c1) {
		l1, c1, l2, c2 = l2, c2, l1, c1
	}
	return l1, c1, l2, c2, true
}

func (s *session) clearSelection() {
	s.selection = textSelection{}
}

func (s *session) historyCell(x, y int) (line, col int, ok bool) {
	p := &s.mainPrompt
	height := min(p.viewport, len(s.renderedHistory))
	row := y - (p.ruleRow - height)
	if !p.expanded || row < 0 || row >= height || x < 1 || (p.total > p.viewport && x >= s.renderedCols) {
		return 0, 0, false
	}
	line = p.scroll + row
	return line, x - 1, line >= 0 && line < len(s.renderedHistory)
}

func (s *session) startSelection(x, y int) {
	line, col, history := s.historyCell(x, y)
	ok := history
	if !history {
		line, col, ok = s.screenToTranscriptCell(x, y)
	}
	if !ok {
		s.clearSelection()
		return
	}
	s.selection = textSelection{active: true, history: history, drag: true, anchor: line, alines: line, acol: col, head: line, hline: line, hcol: col}
}

// extendSelection extends the active selection by the clicked cell, honouring
// the word/line granularity of a double/triple click gesture (pi
// updateSelectionFocus): dragging inside the clicked word/line keeps the whole
// range selected, dragging past it extends from the initial range end.
func (s *session) extendSelection(x, y int) {
	if !s.selection.active || !s.selection.drag {
		return
	}
	cell := s.screenToTranscriptCell
	if s.selection.history {
		cell = s.historyCell
	}
	line, col, ok := cell(x, y)
	if !ok {
		return
	}
	switch s.selection.gran {
	case "word":
		word, ok := s.wordSelectionAt(s.selectionSourceLine(line), col)
		if !ok {
			return
		}
		// Restore the initial anchor, then move the head to the far edge of
		// the dragged word: dragging upward keeps the clicked word selected
		// (pi updateSelectionFocus swaps the anchor to the initial range end).
		s.selection.alines = s.selection.anchor
		s.selection.acol = s.selection.wordStart
		if line < s.selection.anchor || (line == s.selection.anchor && word.start < s.selection.wordStart) {
			s.selection.acol = s.selection.wordEnd
			s.selection.hline = line
			s.selection.hcol = word.start
		} else {
			s.selection.hline = line
			s.selection.hcol = word.end
		}
	case "line":
		// Same rule for the whole-line range of the dragged line.
		s.selection.alines = s.selection.anchor
		s.selection.acol = s.selection.lineStart
		if line < s.selection.anchor {
			s.selection.acol = s.selection.lineEnd
			s.selection.hline = line
			s.selection.hcol = 0
		} else {
			s.selection.hline = line
			s.selection.hcol = lineVisibleWidth(s.selectionSourceLine(line))
		}
	default:
		s.selection.hline = line
		s.selection.hcol = col
	}
}

// beginWordSelection starts a double-click selection of the word under the
// clicked cell: the anchor keeps the word start and the head its end, so
// dragging extends the selection from the clicked word outward.
func (s *session) beginWordSelection(line, col int, history bool, word wordRange) {
	s.selection = textSelection{active: true, history: history, drag: true, anchor: line,
		alines: line, acol: word.start, head: line, hline: line, hcol: word.end,
		gran: "word", wordStart: word.start, wordEnd: word.end}
}

// beginLineSelection starts a triple-click selection of the whole rendered
// line under the clicked cell (pi getLineSelection: columns 0..width).
func (s *session) beginLineSelection(line, col int, history bool) {
	width := lineVisibleWidth(s.selectionSourceLine(line))
	s.selection = textSelection{active: true, history: history, drag: true, anchor: line,
		alines: line, acol: 0, head: line, hline: line, hcol: width,
		gran: "line", lineStart: 0, lineEnd: width}
}

// selectionSourceLine returns the rendered line of a transcript/history row
// used as the word/line source of a selection gesture.
func (s *session) selectionSourceLine(line int) string {
	lines := s.renderedAll
	if s.selection.history {
		lines = s.renderedHistory
	}
	if line < 0 || line >= len(lines) {
		return ""
	}
	return lines[line]
}

// lineVisibleWidth returns the visible width of a rendered line.
func lineVisibleWidth(line string) int {
	width := 0
	for len(line) > 0 {
		if n := textwidth.EscapeLen(line, 0); n > 0 {
			line = line[n:]
			continue
		}
		n, w := textwidth.Next(line)
		width += w
		line = line[n:]
	}
	return width
}

func (s *session) finishSelection() string {
	if !s.selection.active {
		return ""
	}
	s.selection.drag = false
	text := s.selectedText()
	if s.cfg.FullscreenCopyOnSelect && text != "" {
		s.copyToClipboard(text)
	}
	return text
}

func (s *session) screenToTranscriptCell(x, y int) (line, col int, ok bool) {
	if y < 1 || y > s.renderedVisible || len(s.renderedAll) == 0 {
		return 0, 0, false
	}
	line = s.renderedStart + y - 1
	if line < 0 {
		line = 0
	}
	if line >= len(s.renderedAll) {
		line = len(s.renderedAll) - 1
	}
	col = x - 1
	if col < 0 {
		col = 0
	}
	return line, col, true
}

// selectedText returns the selected visible text of the transcript or the
// prompt history panel, trimming trailing spaces of every row.
func (s *session) selectedText() string {
	lines := s.renderedAll
	if s.selection.history {
		lines = s.renderedHistory
	}
	l1, c1, l2, c2, ok := s.selectionRange()
	if !ok || len(lines) == 0 {
		return ""
	}
	if l1 < 0 {
		l1 = 0
	}
	if l2 >= len(lines) {
		l2 = len(lines) - 1
	}
	if l1 > l2 {
		return ""
	}
	var parts []string
	for line := l1; line <= l2; line++ {
		var part strings.Builder
		col := 0
		for text := lines[line]; len(text) > 0; {
			if n := textwidth.EscapeLen(text, 0); n > 0 {
				text = text[n:]
				continue
			}
			n, w := textwidth.Next(text)
			if (line != l1 || col+w > c1) && (line != l2 || col <= c2) {
				part.WriteString(text[:n])
			}
			col += w
			text = text[n:]
		}
		parts = append(parts, trimScrollbarCell(strings.TrimRight(part.String(), " ")))
	}
	return strings.TrimRight(strings.Join(parts, "\n"), "\n ")
}

func visibleLineRunes(s string) []rune {
	var b strings.Builder
	for len(s) > 0 {
		if n := textwidth.EscapeLen(s, 0); n > 0 {
			s = s[n:]
			continue
		}
		if s[0] != 27 {
			b.WriteByte(s[0])
		}
		s = s[1:]
	}
	return []rune(b.String())
}

// trimScrollbarCell drops the scrollbar column glyph (│/┃) the transcript
// rows are padded with, keeping the selected text free of track characters.
func trimScrollbarCell(s string) string {
	if strings.HasSuffix(s, "│") || strings.HasSuffix(s, "┃") {
		return strings.TrimRight(s[:len(s)-1], " ")
	}
	return s
}

// linkAt returns the OSC 8 URL covering visible column col (1-based) in line.
func linkAt(line string, col int) string {
	if col < 1 {
		col = 1
	}
	visible := 0
	current := ""
	for i := 0; i < len(line); {
		if n := textwidth.EscapeLen(line, i); n > 0 {
			seq := line[i : i+n]
			if strings.HasPrefix(seq, string(rune(27))+"]8;;") {
				end := len(seq) - 1
				if seq[end] != 7 {
					end--
				}
				current = seq[5:end]
			}
			i += n
			continue
		}
		n, w := textwidth.Next(line[i:])
		if col > visible && col <= visible+w {
			return current
		}
		visible += w
		i += n
	}
	return ""
}

// copyToClipboard writes text to the system clipboard and reports a failure
// in the transcript; copy-on-select and link copy stay silent on success.
func (s *session) copyToClipboard(text string) {
	if _, err := s.copyToClipboardResult(text); err != nil {
		s.sayService("copy: " + err.Error())
	}
}

// copyToClipboardResult tries the platform clipboard and terminal transport.
func (s *session) copyToClipboardResult(text string) (clipboardCopyResult, error) {
	if text == "" {
		return clipboardCopyResult{}, nil
	}
	return copyToSystemClipboard(context.Background(), s.clipboardEnv(), text, s.emitOSC52)
}

// highlightSelectionLine reverses the selected visible columns on a rendered
// transcript row while preserving ANSI SGR/OSC sequences.
func (s *session) highlightSelectionLine(line string, lineIndex int) string {
	l1, c1, l2, c2, ok := s.selectionRange()
	if !ok || lineIndex < l1 || lineIndex > l2 {
		return line
	}
	var b strings.Builder
	vis := 0
	selected := false
	for i := 0; i < len(line); {
		if skip := textwidth.EscapeLen(line, i); skip > 0 {
			b.WriteString(line[i : i+skip])
			i += skip
			continue
		}
		n, w := textwidth.Next(line[i:])
		want := (lineIndex != l1 || vis+w > c1) && (lineIndex != l2 || vis <= c2)
		if want && !selected {
			b.WriteString("\x1b[7m")
			selected = true
		}
		if !want && selected {
			b.WriteString("\x1b[27m")
			selected = false
		}
		b.WriteString(line[i : i+n])
		vis += w
		i += n
	}
	if selected {
		b.WriteString("\x1b[27m")
	}
	return b.String()
}

// EOF: "selection.go"
