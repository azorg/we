// File: "selection.go"

package tui

import (
	"context"
	"strings"

	"github.com/azorg/we/pkg/markdown"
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
		runes := visibleLineRunes(s.renderedAll[line])
		start, end := 0, len(runes)
		if line == l1 && c1 > start {
			start = c1
		}
		if line == l2 && c2 < end {
			end = c2 + 1
		}
		if start < 0 {
			start = 0
		}
		if end > len(runes) {
			end = len(runes)
		}
		if start <= end && start < len(runes) {
			if start == 0 && line == l1 && c1 == 0 {
				parts = append(parts, strings.TrimRight(string(runes[:end]), " "))
			} else {
				parts = append(parts, strings.TrimRight(string(runes[start:end]), " "))
			}
		}
		if line == l2 {
			break
		}
	}
	return strings.TrimRight(strings.Join(parts, "\n"), "\n ")
}

func visibleLineRunes(s string) []rune {
	var out []rune
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			if i+1 < len(s) && s[i+1] == '[' {
				j := i + 2
				for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
					j++
				}
				if j < len(s) {
					i = j + 1
					continue
				}
			}
			if i+1 < len(s) && s[i+1] == ']' {
				end := -1
				for j := i + 2; j < len(s); j++ {
					if s[j] == 0x07 {
						end = j + 1
						break
					}
					if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
						end = j + 2
						break
					}
				}
				if end >= 0 {
					i = end
					continue
				}
			}
			i++
			continue
		}
		r := []rune(s[i:])[0]
		out = append(out, r)
		i += len(string(r))
	}
	return out
}

// linkAt returns the OSC 8 URL covering visible column col (1-based) in line.
func linkAt(line string, col int) string {
	if col < 1 {
		col = 1
	}
	visible := 0
	current := ""
	for i := 0; i < len(line); {
		if i+1 < len(line) && line[i] == 0x1b && line[i+1] == ']' {
			next := -1
			for j := i + 2; j < len(line); j++ {
				if line[j] == 0x07 {
					body := line[i+2 : j]
					if strings.HasPrefix(body, "8;;") {
						current = strings.TrimPrefix(body, "8;;")
					}
					next = j + 1
					break
				}
				if line[j] == 0x1b && j+1 < len(line) && line[j+1] == '\\' {
					body := line[i+2 : j]
					if strings.HasPrefix(body, "8;;") {
						current = strings.TrimPrefix(body, "8;;")
					}
					next = j + 2
					break
				}
			}
			if next >= 0 {
				i = next
				continue
			}
		}
		if i+1 < len(line) && line[i] == 0x1b && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && !(line[j] >= 0x40 && line[j] <= 0x7e) {
				j++
			}
			if j < len(line) {
				i = j + 1
				continue
			}
		}
		r := []rune(line[i:])[0]
		w := markdown.RuneWidth(r)
		if col > visible && col <= visible+w {
			return current
		}
		visible += w
		i += len(string(r))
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

// copyToClipboardResult writes text to the system clipboard: the native
// platform writer first (pbcopy, PowerShell Set-Clipboard, termux-clipboard-set,
// wl-copy, xclip, xsel), then OSC 52 for remote or headless sessions (pi
// copyToClipboard). The error carries the pi-style "Clipboard unavailable: ..."
// message when nothing worked.
func (s *session) copyToClipboardResult(text string) (clipboardCopyResult, error) {
	if text == "" {
		return clipboardCopyResult{}, nil
	}
	return copyToSystemClipboard(context.Background(), s.clipboardEnv(), text, s.emitOSC52)
}

func (s *session) selectedAt(line, col int) bool {
	l1, c1, l2, c2, ok := s.selectionRange()
	if !ok {
		return false
	}
	if line < l1 || line > l2 {
		return false
	}
	if line == l1 && col < c1 {
		return false
	}
	if line == l2 && col > c2 {
		return false
	}
	return true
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
		if skip := ansiSequenceLen(line, i); skip > 0 {
			b.WriteString(line[i : i+skip])
			i += skip
			continue
		}
		r := []rune(line[i:])[0]
		w := markdown.RuneWidth(r)
		want := s.selectedAt(lineIndex, vis)
		if lineIndex == l1 && vis < c1 {
			want = false
		}
		if lineIndex == l2 && vis > c2 {
			want = false
		}
		if want && !selected {
			b.WriteString("\x1b[7m")
			selected = true
		}
		if !want && selected {
			b.WriteString("\x1b[27m")
			selected = false
		}
		b.WriteRune(r)
		vis += w
		i += len(string(r))
	}
	if selected {
		b.WriteString("\x1b[27m")
	}
	return b.String()
}

func ansiSequenceLen(s string, i int) int {
	if i+1 >= len(s) || s[i] != 0x1b {
		return 0
	}
	if s[i+1] == '[' {
		j := i + 2
		for j < len(s) {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j - i + 1
			}
			j++
		}
	}
	if s[i+1] == ']' {
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j - i + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j - i + 2
			}
		}
	}
	return 0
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
