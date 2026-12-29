// File: "selection_word.go"

package tui

import (
	"strings"
	"time"
	"unicode"

	"github.com/azorg/we/pkg/textwidth"
)

// mouseClickWindow bounds the interval between two left-button presses that
// count as one double/triple click gesture (pi: DOUBLE_CLICK_INTERVAL_MS).
const mouseClickWindow = doublePressWindow

// mouseClickState remembers the last word click for the double/triple click
// selection gesture (pi tui-alt-screen.js getClickCount).
type mouseClickState struct {
	at      time.Time
	count   int
	row     int
	history bool
	start   int
	end     int
}

// wordRange is the visible column span [start, end) of one selected word on a
// rendered line (0-based columns, end exclusive).
type wordRange struct {
	start int
	end   int
}

// terminalWordJoiners are single-character segments that join two words when
// clicked (pi TERMINAL_WORD_SELECTION_JOINERS, iTerm2 default word set).
const terminalWordJoiners = "/-+~_."

// editorSelection tracks the click selection gesture inside the editor input
// area (pi: the editor owns its own selection). Line numbers are indices of
// the editor visual rows of the last frame; the column is a 0-based visible
// column of the rendered row.
type editorSelection struct {
	active bool
	drag   bool
	gran   string // "", "word", "line"
	aRow   int
	aCol   int
	hRow   int
	hCol   int
	wStart int
	wEnd   int
	lEnd   int
}

// editorSelectionCell resolves a screen cell (1-based row/column) inside the
// rendered editor area to the editor visual row (0-based) and visible column.
func (s *session) editorSelectionCell(x, y int) (row, col int, ok bool) {
	if s.editorRowsRendered <= 0 || y < s.editorTopRow || y >= s.editorTopRow+s.editorRowsRendered {
		return 0, 0, false
	}
	row = s.editorWinStartRendered + (y - s.editorTopRow)
	if row < 0 || row >= len(s.editorLinesRendered) {
		return 0, 0, false
	}
	col = x - 1
	if col < 0 {
		col = 0
	}
	return row, col, true
}

// editorSelectionStart begins a character selection gesture in the editor.
func (s *session) editorSelectionStart(row, col int) {
	s.editorSel = editorSelection{active: true, drag: true, aRow: row, aCol: col, hRow: row, hCol: col}
}

// editorSelectionExtend extends the editor selection by the dragged cell;
// word/line granularity extends by whole words/lines like the transcript
// selection (pi updateSelectionFocus).
func (s *session) editorSelectionExtend(row, col int) {
	if !s.editorSel.active || !s.editorSel.drag {
		return
	}
	switch s.editorSel.gran {
	case "word":
		width := VisibleWidthLine(s.editorLinesRendered[row])
		word, ok := wordRangeAt(s.editorLinesRendered[row], col)
		if !ok {
			// The pointer is over trailing spaces or past the line end:
			// a word drag still extends by whole words up to the line edge.
			if row < s.editorSel.aRow || (row == s.editorSel.aRow && col <= s.editorSel.aCol) {
				s.editorSel.hRow = row
				s.editorSel.hCol = 0
			} else {
				s.editorSel.hRow = row
				s.editorSel.hCol = width
			}
			return
		}
		if row < s.editorSel.aRow || (row == s.editorSel.aRow && word.start < s.editorSel.aCol) {
			s.editorSel.hRow = row
			s.editorSel.hCol = word.start
		} else {
			s.editorSel.hRow = row
			s.editorSel.hCol = word.end
		}
	case "line":
		if row < s.editorSel.aRow {
			s.editorSel.hRow = row
			s.editorSel.hCol = 0
		} else {
			s.editorSel.hRow = row
			s.editorSel.hCol = VisibleWidthLine(s.editorLinesRendered[row])
		}
	default:
		s.editorSel.hRow = row
		s.editorSel.hCol = col
	}
}

// editorSelectionFinish ends the gesture and copies the selection when
// copy-on-select is enabled.
func (s *session) editorSelectionFinish() {
	if !s.editorSel.active {
		return
	}
	s.editorSel.drag = false
	if s.cfg.FullscreenCopyOnSelect {
		if text := s.editorSelectedText(); text != "" {
			s.copyToClipboard(text)
		}
	}
}

// editorSelectedText returns the selected editor text between the anchor and
// the head, visual rows joined with newlines.
func (s *session) editorSelectedText() string {
	if !s.editorSel.active || len(s.editorLinesRendered) == 0 {
		return ""
	}
	r1, c1 := s.editorSel.aRow, s.editorSel.aCol
	r2, c2 := s.editorSel.hRow, s.editorSel.hCol
	if r2 < r1 || (r2 == r1 && c2 < c1) {
		r1, c1, r2, c2 = r2, c2, r1, c1
	}
	var parts []string
	for row := r1; row <= r2 && row < len(s.editorLinesRendered); row++ {
		text := s.editorLinesRendered[row]
		start := 0
		if row == r1 {
			start = editorRuneIndexAtVisualCol([]rune(text), c1)
		}
		end := len([]rune(text))
		if row == r2 {
			end = editorRuneIndexAtVisualCol([]rune(text), c2)
		}
		if end < start {
			end = start
		}
		parts = append(parts, strings.TrimRight(string([]rune(text)[start:end]), " "))
	}
	return strings.Join(parts, "\n")
}

// highlightEditorSelectionLine reverses the selected visible columns of one
// rendered editor row, keeping the software cursor cell intact.
func (s *session) highlightEditorSelectionLine(text string, row int) string {
	if !s.editorSel.active {
		return text
	}
	r1, c1 := s.editorSel.aRow, s.editorSel.aCol
	r2, c2 := s.editorSel.hRow, s.editorSel.hCol
	if r2 < r1 || (r2 == r1 && c2 < c1) {
		r1, c1, r2, c2 = r2, c2, r1, c1
	}
	if row < r1 || row > r2 {
		return text
	}
	var b strings.Builder
	vis := 0
	selected := false
	for i := 0; i < len(text); {
		if text[i] != 0x1b {
			n, w := textwidth.Next(text[i:])
			// The software cursor escape is inserted as one unit; keep it.
			if strings.HasPrefix(text[i:], "\x1b[7m") {
				b.WriteString(text[i : i+4])
				i += 4
				continue
			}
			if strings.HasPrefix(text[i:], "\x1b[27m") {
				b.WriteString(text[i : i+5])
				i += 5
				continue
			}
			want := (row != r1 || vis+w > c1) && (row != r2 || vis <= c2)
			if want && !selected {
				b.WriteString("\x1b[7m")
				selected = true
			}
			if !want && selected {
				b.WriteString("\x1b[27m")
				selected = false
			}
			b.WriteString(text[i : i+n])
			vis += w
			i += n
			continue
		}
		n := textwidth.EscapeLen(text, i)
		if n <= 0 {
			n = 1
		}
		b.WriteString(text[i : i+n])
		i += n
	}
	if selected {
		b.WriteString("\x1b[27m")
	}
	return b.String()
}

// textSegment is one visible grapheme of a rendered line.
type textSegment struct {
	text     string
	start    int
	end      int
	wordLike bool
	joiner   bool
}

// lineSegments splits a rendered line into visible grapheme segments with
// their 0-based column spans, skipping terminal escape sequences.
func lineSegments(line string) []textSegment {
	var segments []textSegment
	visible := 0
	for len(line) > 0 {
		if n := textwidth.EscapeLen(line, 0); n > 0 {
			line = line[n:]
			continue
		}
		n, w := textwidth.Next(line)
		text := line[:n]
		segments = append(segments, textSegment{
			text:     text,
			start:    visible,
			end:      visible + w,
			wordLike: isWordSegment(text),
			joiner:   len([]rune(text)) == 1 && strings.ContainsRune(terminalWordJoiners, []rune(text)[0]),
		})
		visible += w
		line = line[n:]
	}
	return segments
}

// wordRangeAt returns the word under visible column col of line, or ok=false
// when the column is not part of a selectable word. Words are runs of letters
// and digits; a clicked joiner character selects the joined run around it,
// matching the terminal default double-click behavior (pi getWordSelection).
func wordRangeAt(line string, col int) (wordRange, bool) {
	segments := lineSegments(line)
	idx := -1
	for i, seg := range segments {
		if col >= seg.start && col < seg.end {
			idx = i
			break
		}
	}
	if idx < 0 {
		return wordRange{}, false
	}
	// pi canJoin: both segments selectable and at least one is a joiner.
	joinable := func(seg textSegment) bool { return seg.wordLike || seg.joiner }
	start, end := segments[idx].start, segments[idx].end
	for i := idx; i > 0 && joinable(segments[i-1]) && joinable(segments[i]); i-- {
		start = segments[i-1].start
	}
	for i := idx; i < len(segments)-1 && joinable(segments[i]) && joinable(segments[i+1]); i++ {
		end = segments[i+1].end
	}
	if !joinable(segments[idx]) {
		return wordRange{}, false
	}
	return wordRange{start: start, end: end}, true
}

// isWordSegment reports whether a grapheme segment is a word character
// (letter or digit); punctuation and spaces are not word-like.
func isWordSegment(text string) bool {
	for _, r := range text {
		if !isWordRune(r) {
			return false
		}
	}
	return len(text) > 0
}

func isWordRune(r rune) bool {
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	return false
}

// wordSelectionAt returns the word range of a rendered transcript/history
// line under the visible column col (escapes are stripped before measuring).
func (s *session) wordSelectionAt(line string, col int) (wordRange, bool) {
	return wordRangeAt(textwidth.StripANSI(line), col)
}

// advanceClickCount applies the pi click-count rule: a click continues the
// previous gesture only inside the click window, on the same line and on the
// same word (pi getClickCount); the count cycles 1 -> 2 -> 3 -> 1.
func (s *session) advanceClickCount(now time.Time, row int, history bool, word wordRange, hasWord bool) int {
	count := 1
	prev := s.mouseClick
	if hasWord && !prev.at.IsZero() && now.Sub(prev.at) <= mouseClickWindow &&
		prev.row == row && prev.history == history && prev.start == word.start && prev.end == word.end {
		count = prev.count%3 + 1
	}
	if hasWord {
		s.mouseClick = mouseClickState{at: now, count: count, row: row, history: history, start: word.start, end: word.end}
	} else {
		s.mouseClick = mouseClickState{}
	}
	return count
}

// EOF: "selection_word.go"
