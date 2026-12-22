// File: "selection.go"

package tui

import (
	"context"
	"strings"

	"github.com/azorg/we/pkg/textwidth"
)

type textSelection struct {
	active bool
	drag   bool
	anchor int
	alines int
	acol   int
	head   int
	hline  int
	hcol   int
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

func (s *session) startSelection(x, y int) {
	line, col, ok := s.screenToTranscriptCell(x, y)
	if !ok {
		s.clearSelection()
		return
	}
	s.selection = textSelection{active: true, drag: true, anchor: line, alines: line, acol: col, head: line, hline: line, hcol: col}
}

func (s *session) extendSelection(x, y int) {
	if !s.selection.active || !s.selection.drag {
		return
	}
	line, col, ok := s.screenToTranscriptCell(x, y)
	if !ok {
		return
	}
	s.selection.hline = line
	s.selection.hcol = col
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

func (s *session) selectedText() string {
	l1, c1, l2, c2, ok := s.selectionRange()
	if !ok || len(s.renderedAll) == 0 {
		return ""
	}
	if l1 < 0 {
		l1 = 0
	}
	if l2 >= len(s.renderedAll) {
		l2 = len(s.renderedAll) - 1
	}
	if l1 > l2 {
		return ""
	}
	var parts []string
	for line := l1; line <= l2; line++ {
		var part strings.Builder
		col := 0
		for text := s.renderedAll[line]; len(text) > 0; {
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
		parts = append(parts, strings.TrimRight(part.String(), " "))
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

func base64Encode(data []byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var b strings.Builder
	for i := 0; i < len(data); i += 3 {
		var n uint32
		rem := len(data) - i
		n = uint32(data[i]) << 16
		if rem > 1 {
			n |= uint32(data[i+1]) << 8
		}
		if rem > 2 {
			n |= uint32(data[i+2])
		}
		b.WriteByte(alphabet[(n>>18)&63])
		b.WriteByte(alphabet[(n>>12)&63])
		if rem > 1 {
			b.WriteByte(alphabet[(n>>6)&63])
		} else {
			b.WriteByte('=')
		}
		if rem > 2 {
			b.WriteByte(alphabet[n&63])
		} else {
			b.WriteByte('=')
		}
	}
	return b.String()
}

// EOF: "selection.go"
