// File: "lineedit.go"

package cliui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/pkg/textwidth"
)

// ErrInterrupted is returned when line input is cancelled with Ctrl+C.
var ErrInterrupted = errors.New("cliui: input interrupted")

// LineCompleter completes the current input line at the rune cursor position.
// It returns the updated line, cursor and whether a completion was applied.
type LineCompleter func(line string, cursor int) (string, int, bool)

type lineEditor struct {
	prompt   string
	out      io.Writer
	buf      []rune
	cursor   int
	history  LineHistory
	complete LineCompleter
	choices  func(string, int) []string
	menu     []string
	selected int
	rows     int
	menuRows int

	// cols is the terminal width used for wrapped-line redraws (0 uses the
	// safe fallback width); curRow/endRow track the rendered rows relative to
	// the first prompt line so redraw clears the previous wrapped render.
	cols   int
	curRow int
	curCol int
	endRow int
}

func (e *lineEditor) widthCols() int {
	if e.cols > 0 {
		return e.cols
	}
	return DefaultTermCols
}

func (e *lineEditor) cellWidth(s string) int {
	return textwidth.Width(s)
}

func (e *lineEditor) cursorCells() int {
	cursor := e.cursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(e.buf) {
		cursor = len(e.buf)
	}
	return e.cellWidth(e.prompt) + e.cellWidth(lineDisplay(string(e.buf[:cursor])))
}

func (e *lineEditor) totalCells() int {
	return e.cellWidth(e.prompt) + e.cellWidth(lineDisplay(string(e.buf)))
}

func (e *lineEditor) positionFor(cells, cols int) (row, col int) {
	if cells <= 0 {
		return 0, 0
	}
	if cells%cols == 0 {
		return cells/cols - 1, cols - 1
	}
	return cells / cols, cells % cols
}

// lineDisplay escapes terminal controls without changing the editable value.
func lineDisplay(s string) string {
	if strings.IndexFunc(s, unicode.IsControl) < 0 {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) {
			q := strconv.QuoteRune(r)
			b.WriteString(q[1 : len(q)-1])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (e *lineEditor) drawChoices(b *strings.Builder, endRow int) int {
	n := min(6, len(e.menu))
	if e.rows > 0 {
		n = min(n, max(0, e.rows-endRow-1))
	}
	if n == 0 || e.widthCols() <= 2 {
		// Never intercept history keys or accept an invisible choice.
		e.menu = nil
		return 0
	}
	start := max(0, e.selected-n+1)
	for i := start; i < start+n; i++ {
		marker := "  "
		if i == e.selected {
			marker = "> "
		}
		b.WriteString("\r\n")
		b.WriteString(textwidth.Truncate(marker+lineDisplay(e.menu[i]), e.widthCols()))
	}
	return n
}

func (e *lineEditor) redraw() error {
	if e.out == nil {
		return nil
	}
	cols := e.widthCols()
	var b strings.Builder
	b.WriteString("\r")
	if e.curRow > 0 {
		fmt.Fprintf(&b, "\x1b[%dA", e.curRow)
	}
	b.WriteString("\x1b[J")
	b.WriteString(e.prompt)
	b.WriteString(lineDisplay(string(e.buf)))
	total := e.totalCells()
	endRow := 0
	if total > 0 {
		endRow = (total - 1) / cols
	}
	cursorRow, cursorCol := e.positionFor(e.cursorCells(), cols)
	e.menuRows = e.drawChoices(&b, endRow)
	b.WriteString("\r")
	renderEnd := endRow + e.menuRows
	switch {
	case renderEnd > cursorRow:
		fmt.Fprintf(&b, "\x1b[%dA", renderEnd-cursorRow)
	case renderEnd < cursorRow:
		fmt.Fprintf(&b, "\x1b[%dB", cursorRow-renderEnd)
	}
	if cursorCol > 0 {
		fmt.Fprintf(&b, "\x1b[%dC", cursorCol)
	}
	e.curRow, e.curCol, e.endRow = cursorRow, cursorCol, endRow
	_, err := io.WriteString(e.out, b.String())
	return err
}

func (e *lineEditor) finishLine() error {
	if e.out == nil {
		return nil
	}
	var b strings.Builder
	b.WriteString("\r")
	if e.endRow > e.curRow {
		fmt.Fprintf(&b, "\x1b[%dB", e.endRow-e.curRow)
	}
	b.WriteString("\r\n")
	if e.menuRows > 0 {
		b.WriteString("\x1b[J")
	}
	_, err := io.WriteString(e.out, b.String())
	return err
}

func (e *lineEditor) insert(r rune) {
	if e.cursor < 0 {
		e.cursor = 0
	}
	if e.cursor > len(e.buf) {
		e.cursor = len(e.buf)
	}
	e.buf = append(e.buf, 0)
	copy(e.buf[e.cursor+1:], e.buf[e.cursor:])
	e.buf[e.cursor] = r
	e.cursor++
}

func (e *lineEditor) backspace() {
	if e.cursor <= 0 || len(e.buf) == 0 {
		return
	}
	if e.cursor > len(e.buf) {
		e.cursor = len(e.buf)
	}
	start := textwidth.Previous(e.buf, e.cursor)
	e.buf = append(e.buf[:start], e.buf[e.cursor:]...)
	e.cursor = start
}

func (e *lineEditor) deleteForward() {
	if e.cursor < 0 || e.cursor >= len(e.buf) {
		return
	}
	e.buf = append(e.buf[:e.cursor], e.buf[textwidth.Following(e.buf, e.cursor):]...)
}

func (e *lineEditor) deleteWordBefore() {
	i := e.cursor
	for i > 0 && unicode.IsSpace(e.buf[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(e.buf[i-1]) {
		i--
	}
	e.buf = append(e.buf[:i], e.buf[e.cursor:]...)
	e.cursor = i
}

func (e *lineEditor) setLine(line string) {
	e.buf = []rune(line)
	e.cursor = len(e.buf)
}

// handleKey applies one editing key. For a printable key, key is the rune
// itself; special keys use names such as "enter", "tab", "up", "ctrl+c".
func (e *lineEditor) handleKey(key string) (line string, submit bool, err error) {
	if len(e.menu) > 0 {
		switch key {
		case "shift+tab":
			return "", false, nil
		case "pageup", "pagedown":
			step := max(1, e.menuRows)
			if key == "pageup" {
				step = -step
			}
			e.selected = min(len(e.menu)-1, max(0, e.selected+step))
			return "", false, nil
		case "up", "down":
			if key == "up" {
				e.selected = (max(0, e.selected) + len(e.menu) - 1) % len(e.menu)
			} else {
				e.selected = (e.selected + 1) % len(e.menu)
			}
			return "", false, nil
		case "tab":
			if e.selected >= 0 {
				value := e.menu[e.selected]
				e.menu = nil
				suffix := string(e.buf[e.cursor:])
				if strings.HasSuffix(value, suffix) {
					tail := len(e.buf) - e.cursor
					e.setLine(value)
					e.cursor -= tail
				}
				return "", false, nil
			}
		}
		e.menu = nil
	}
	switch key {
	case "enter":
		line = string(e.buf)
		if e.history != nil {
			e.history.Add(line)
		}
		return line, true, nil
	case "ctrl+c":
		return "", false, ErrInterrupted
	case "ctrl+d":
		if len(e.buf) == 0 {
			return "", false, io.EOF
		}
		e.deleteForward()
		return "", false, nil
	case "backspace":
		e.backspace()
		return "", false, nil
	case "delete":
		e.deleteForward()
		return "", false, nil
	case "left":
		if e.cursor > 0 {
			e.cursor = textwidth.Previous(e.buf, e.cursor)
		}
		return "", false, nil
	case "right":
		if e.cursor < len(e.buf) {
			e.cursor = textwidth.Following(e.buf, e.cursor)
		}
		return "", false, nil
	case "home", "ctrl+a":
		e.cursor = 0
		return "", false, nil
	case "end", "ctrl+e":
		e.cursor = len(e.buf)
		return "", false, nil
	case "ctrl+u":
		if e.cursor > len(e.buf) {
			e.cursor = len(e.buf)
		}
		e.buf = append([]rune(nil), e.buf[e.cursor:]...)
		e.cursor = 0
		return "", false, nil
	case "ctrl+k":
		if e.cursor < 0 {
			e.cursor = 0
		}
		if e.cursor < len(e.buf) {
			e.buf = e.buf[:e.cursor]
		}
		return "", false, nil
	case "ctrl+w":
		e.deleteWordBefore()
		return "", false, nil
	case "up":
		if e.history != nil {
			if prev, _ := e.history.Prev(string(e.buf)); prev != "" {
				e.setLine(prev)
			}
		}
		return "", false, nil
	case "down":
		if e.history != nil {
			var next string
			var ok bool
			if nextFor, hasNextFor := e.history.(interface {
				NextFor(string) (string, bool)
			}); hasNextFor {
				next, ok = nextFor.NextFor(string(e.buf))
			} else {
				next, ok = e.history.Next()
			}
			if ok {
				e.setLine(next)
			}
		}
		return "", false, nil
	case "tab":
		if e.complete != nil {
			if updated, cursor, ok := e.complete(string(e.buf), e.cursor); ok {
				e.buf = []rune(updated)
				if cursor < 0 {
					cursor = 0
				}
				if cursor > len(e.buf) {
					cursor = len(e.buf)
				}
				e.cursor = cursor
			}
		}
		if e.choices != nil {
			if values := e.choices(string(e.buf), e.cursor); len(values) > 1 {
				e.menu, e.selected = values, -1
			}
		}
		return "", false, nil
	case "escape":
		return "", false, nil
	}
	if utf8.RuneCountInString(key) == 1 {
		r, _ := utf8.DecodeRuneInString(key)
		if !unicode.IsControl(r) {
			e.insert(r)
		}
	}
	return "", false, nil
}

// ReadInteractiveLine reads one line using a raw terminal line editor with
// cursor movement, history, TAB completion and Ctrl+C cancellation. On
// non-terminal or unsupported input it falls back to ReadLine.
func ReadInteractiveLine(f *os.File, r *bufio.Reader, out io.Writer, prompt string, history LineHistory, complete LineCompleter) (string, error) {
	return ReadInteractiveLineWithChoices(f, r, out, prompt, history, complete, nil)
}

// ReadInteractiveLineWithChoices adds an optional menu after ordinary Tab
// completion. Choices are full lines preserving the suffix at the rune cursor.
// Up/Down select, Tab accepts, Escape dismisses and Enter submits the buffer.
func ReadInteractiveLineWithChoices(f *os.File, r *bufio.Reader, out io.Writer, prompt string, history LineHistory, complete LineCompleter, choices func(string, int) []string) (string, error) {
	if f == nil {
		return "", errors.New("cliui: nil input")
	}
	if r == nil {
		return "", errors.New("cliui: nil reader")
	}
	if out == nil {
		out = io.Discard
	}
	restore, err := MakeRaw(f)
	if err != nil || !IsTerminal(f) {
		if restore != nil {
			restore()
		}
		return ReadLine(r, prompt, out)
	}
	defer restore()
	cols, rows := TermSize(f)
	ed := &lineEditor{prompt: prompt, out: out, history: history, complete: complete, choices: choices, cols: cols, rows: rows}
	if err := ed.redraw(); err != nil {
		return "", err
	}
	for {
		key, ok, kerr := readInteractiveKey(r, f.Fd())
		if kerr != nil {
			if errors.Is(kerr, io.EOF) {
				if err := ed.finishLine(); err != nil {
					return "", err
				}
				if len(ed.buf) == 0 {
					return "", io.EOF
				}
				return string(ed.buf), nil
			}
			return "", kerr
		}
		if !ok {
			continue
		}
		line, submit, herr := ed.handleKey(key)
		if herr != nil {
			if errors.Is(herr, ErrInterrupted) || errors.Is(herr, io.EOF) {
				if err := ed.finishLine(); err != nil {
					return "", err
				}
			}
			return "", herr
		}
		if submit {
			if err := ed.finishLine(); err != nil {
				return "", err
			}
			return line, nil
		}
		if err := ed.redraw(); err != nil {
			return "", err
		}
	}
}

func readInteractiveKey(r *bufio.Reader, fd uintptr) (string, bool, error) {
	b, err := r.ReadByte()
	if err != nil {
		return "", false, err
	}
	switch b {
	case '\r', '\n':
		return "enter", true, nil
	case 0x7f, 0x08:
		return "backspace", true, nil
	case '\t':
		return "tab", true, nil
	case 0x03:
		return "ctrl+c", true, nil
	case 0x04:
		return "ctrl+d", true, nil
	case 0x01:
		return "ctrl+a", true, nil
	case 0x05:
		return "ctrl+e", true, nil
	case 0x0b:
		return "ctrl+k", true, nil
	case 0x15:
		return "ctrl+u", true, nil
	case 0x17:
		return "ctrl+w", true, nil
	case 0x1b:
		b2, ok, err := ReadByteTimeout(r, fd, escapeSequenceTimeout)
		if err != nil || !ok {
			return "escape", true, nil
		}
		if b2 != '[' && b2 != 'O' {
			_ = r.UnreadByte()
			return "escape", true, nil
		}
		b3, ok, err := ReadByteTimeout(r, fd, escapeSequenceTimeout)
		if err != nil || !ok {
			return "escape", true, nil
		}
		switch b3 {
		case 'A':
			return "up", true, nil
		case 'B':
			return "down", true, nil
		case 'C':
			return "right", true, nil
		case 'D':
			return "left", true, nil
		case 'H':
			return "home", true, nil
		case 'F':
			return "end", true, nil
		case 'Z':
			return "shift+tab", true, nil
		case '3', '5', '6':
			if b4, ok, _ := ReadByteTimeout(r, fd, escapeSequenceTimeout); ok && b4 == '~' {
				if b3 == '5' {
					return "pageup", true, nil
				}
				if b3 == '6' {
					return "pagedown", true, nil
				}
				return "delete", true, nil
			}
		case '1', '7':
			if b4, ok, _ := ReadByteTimeout(r, fd, escapeSequenceTimeout); ok && b4 == '~' {
				if b3 == '1' {
					return "home", true, nil
				}
				return "end", true, nil
			}
		}
		return "escape", true, nil
	}
	if b < 0x20 {
		return "", false, nil
	}
	if b < 0x80 {
		return string(rune(b)), true, nil
	}
	n := 1
	switch {
	case b&0xE0 == 0xC0:
		n = 2
	case b&0xF0 == 0xE0:
		n = 3
	case b&0xF8 == 0xF0:
		n = 4
	}
	raw := []byte{b}
	for len(raw) < n {
		nb, err := r.ReadByte()
		if err != nil {
			break
		}
		raw = append(raw, nb)
	}
	r0, _ := utf8.DecodeRune(raw)
	if r0 == utf8.RuneError {
		return "", false, nil
	}
	return string(r0), true, nil
}

// EOF: "lineedit.go"
