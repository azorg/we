// File: "terminal_width.go"

package tui

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/azorg/we/pkg/textwidth"
)

var terminalWidthSamples = []string{
	"A", "界", "e\u0301", "⚠", "⚠\ufe0f", "🖥", "🖥\ufe0f", "✅",
	"👩", "💻", "👩\u200d💻", "👍", "🏽", "👍🏽", "🏳", "🌈", "🏳\ufe0f\u200d🌈", "🇯🇵",
}

var cursorPositionReplyRe = regexp.MustCompile("\\x1b\\[(\\d+);(\\d+)R")

// terminalWidthProbeQuery measures emoji control graphemes in the terminal.
func terminalWidthProbeQuery() string {
	var b strings.Builder
	b.WriteString("\x1b[?25l\x1b[2J\x1b[1;1H")
	for _, sample := range terminalWidthSamples {
		b.WriteString("\x1b[1;1H")
		b.WriteString(sample)
		b.WriteString("\x1b[6n")
	}
	b.WriteString("\x1b[2J\x1b[1;1H\x1b[?25h")
	return b.String()
}

// parseTerminalWidthProfile derives supported width behavior from cursor reports.
func parseTerminalWidthProfile(data string) textwidth.TerminalProfile {
	matches := cursorPositionReplyRe.FindAllStringSubmatch(data, len(terminalWidthSamples))
	if len(matches) < len(terminalWidthSamples) {
		return textwidth.TerminalProfile{}
	}
	widths := make([]int, len(matches))
	for i, m := range matches {
		col, err := strconv.Atoi(m[2])
		if err != nil {
			return textwidth.TerminalProfile{}
		}
		widths[i] = col - 1
	}
	for i, want := range map[int]int{0: 1, 1: 2, 2: 1, 3: 1, 5: 1, 7: 2, 8: 2, 9: 2, 11: 2, 14: 1, 15: 2, 17: 2} {
		if widths[i] != want {
			return textwidth.TerminalProfile{}
		}
	}
	var p textwidth.TerminalProfile
	switch {
	case widths[4] == 1 && widths[6] == 1:
		p.IgnoreVariationSelector16 = true
	case widths[4] == 2 && widths[6] == 2:
	default:
		return textwidth.TerminalProfile{}
	}
	switch {
	case widths[10] == 2:
	case widths[10] == widths[8]+widths[9]:
		p.AdditiveZWJ = true
	default:
		return textwidth.TerminalProfile{}
	}
	switch {
	case widths[13] == 2:
	case widths[12] > 0 && widths[13] == widths[11]+widths[12]:
		p.AdditiveModifiers = true
	default:
		return textwidth.TerminalProfile{}
	}
	if p.AdditiveZWJ {
		flagWidth := 2
		if p.IgnoreVariationSelector16 {
			flagWidth = 1
		}
		if widths[16] != flagWidth+widths[15] {
			return textwidth.TerminalProfile{}
		}
	}
	return p
}

// EOF: "terminal_width.go"
