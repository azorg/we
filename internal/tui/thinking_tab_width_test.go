// File: "thinking_tab_width_test.go"

package tui

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
)

// terminalTabStops mirrors terminal behaviour: a literal tab advances the
// cursor to the next 8-column tab stop, unlike markdown.RuneWidth which
// counts it as 4 cells (BUG 0050).
type terminalTabStops struct {
	cols  int
	rows  int
	cells [][]rune
	cx    int
	cy    int
}

func newTerminalTabStops(cols, rows int) *terminalTabStops {
	cells := make([][]rune, rows)
	for y := range cells {
		cells[y] = []rune(strings.Repeat(" ", cols))
	}
	return &terminalTabStops{cols: cols, rows: rows, cells: cells}
}

func (ts *terminalTabStops) line(y int) string {
	if y < 0 || y >= ts.rows {
		return ""
	}
	return string(ts.cells[y])
}

func (ts *terminalTabStops) feed(data string) {
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRuneInString(data[i:])
		i += size
		switch {
		case r == '\x1b':
			if i < len(data) && data[i] == '[' {
				start := i + 1
				j := start
				for j < len(data) && !(data[j] >= '@' && data[j] <= '~') {
					j++
				}
				if j >= len(data) {
					return
				}
				params := data[start:j]
				final := data[j]
				i = j + 1
				ts.csi(params, final)
			} else if i < len(data) && data[i] == ']' {
				i++
				for i < len(data) {
					if data[i] == '\x07' {
						i++
						break
					}
					if data[i] == '\x1b' && i+1 < len(data) && data[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			}
		case r == '\r':
			ts.cx = 0
		case r == '\n':
			if ts.cy < ts.rows-1 {
				ts.cy++
			}
		case r == '\t':
			next := (ts.cx/8 + 1) * 8
			if next >= ts.cols {
				next = ts.cols - 1
			}
			ts.cx = next
		case r < 0x20:
			// Other control characters do not print.
		default:
			if ts.cx >= ts.cols {
				ts.cx = 0
				if ts.cy < ts.rows-1 {
					ts.cy++
				}
			}
			ts.cells[ts.cy][ts.cx] = r
			ts.cx++
		}
	}
}

func (ts *terminalTabStops) csi(params string, final byte) {
	clean := strings.TrimPrefix(params, "?")
	nums := []int{0, 0}
	if clean != "" {
		parts := strings.Split(clean, ";")
		for k := 0; k < len(parts) && k < 2; k++ {
			n := 0
			for _, ch := range parts[k] {
				if ch >= '0' && ch <= '9' {
					n = n*10 + int(ch-'0')
				}
			}
			nums[k] = n
		}
	}
	switch final {
	case 'H', 'f':
		row, col := nums[0], nums[1]
		if row < 1 {
			row = 1
		}
		if col < 1 {
			col = 1
		}
		ts.cy = row - 1
		ts.cx = col - 1
	case 'K':
		if nums[0] == 2 && ts.cy >= 0 && ts.cy < ts.rows {
			ts.cells[ts.cy] = []rune(strings.Repeat(" ", ts.cols))
		}
	}
}

func newTabBugSession(f *os.File) *session {
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = false
	lines := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		lines = append(lines, "transcript line")
	}
	return &session{
		out: f, rawMode: true, colors: false, cfg: cfg,
		mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp/we-tab-ws"},
		transcript:     lines,
		streamThinking: "first line\n\tif len(args) == 0 {\n\t\ts.closeConfigMenu()\n",
	}
}

func TestThinkingTabRowDoesNotSpillOntoRuleRow(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := newTabBugSession(f)
	const cols, rows = 121, 30
	s.renderRawAt(f, nil, cols, rows)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	ts := newTerminalTabStops(cols, rows)
	ts.feed(string(data))
	rule := strings.Repeat("─", cols)
	ruleRows := 0
	for y := 0; y < rows; y++ {
		if ts.line(y) == rule {
			ruleRows++
		}
	}
	if ruleRows != 2 {
		for y := 0; y < rows; y++ {
			if strings.ContainsRune(ts.line(y), '─') {
				t.Errorf("row %d rule line = %q", y, ts.line(y))
			}
		}
		t.Fatalf("clean rule rows = %d, want 2 (top and bottom editor rules)", ruleRows)
	}
}

func TestFitTerminalRowExpandsTabsAndClamps(t *testing.T) {
	got := fitTerminalRow("ab\tcd", 40)
	if strings.ContainsRune(got, '\t') {
		t.Fatalf("fitTerminalRow kept a literal tab: %q", got)
	}
	if got != "ab    cd" {
		t.Errorf("fitTerminalRow tab expansion = %q, want %q", got, "ab    cd")
	}
	long := fitTerminalRow(strings.Repeat("x", 50), 21)
	if w := len([]rune(long)); w != 21 {
		t.Errorf("fitTerminalRow clamp width = %d, want 21", w)
	}
}

// EOF: "thinking_tab_width_test.go"
