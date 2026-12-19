// File: "banner.go"

package version

import (
	"strings"
	"unicode/utf8"
)

// Brand SGR colors (256-color) used by the startup ASCII-art banner.
const (
	bannerGreen = "1;38;5;71"
	bannerRed   = "1;38;5;160"
	bannerCream = "38;5;230"
)

var (
	bannerW = []string{
		"██╗    ██╗",
		"██║    ██║",
		"██║ █╗ ██║",
		"██║███╗██║",
		"╚███╔███╔╝",
		" ╚══╝╚══╝ ",
	}
	bannerE = []string{
		"███████╗",
		"██╔════╝",
		"█████╗",
		"██╔══╝",
		"███████╗",
		"╚══════╝",
	}
)

func bannerPaint(text, sgr string, colors bool) string {
	if !colors || text == "" {
		return text
	}
	return "\x1b[" + sgr + "m" + text + "\x1b[0m"
}

// Banner returns the startup ASCII-art banner for we as display lines.
// The banner contains the block wordmark WE and the single-line motto
// "We Extend the commons". When colors is true, the wordmark uses the brand
// palette (green W, red E, cream motto) via SGR 256-color sequences;
// otherwise plain text without escapes is returned. The result matches
// icon/we-ascii.ans (colors) and icon/we-ascii.txt (plain).
func Banner(colors bool) []string {
	lines := make([]string, 0, len(bannerW)+2)
	maxW := 0
	for _, row := range bannerW {
		if n := utf8.RuneCountInString(strings.TrimRight(row, " ")); n > maxW {
			maxW = n
		}
	}
	for i := range bannerW {
		w := strings.TrimRight(bannerW[i], " ")
		e := strings.TrimRight(bannerE[i], " ")
		pad := strings.Repeat(" ", maxW-utf8.RuneCountInString(w))
		if colors {
			lines = append(lines, "   "+bannerPaint(w, bannerGreen, true)+pad+" "+bannerPaint(e, bannerRed, true))
		} else {
			lines = append(lines, strings.TrimRight("   "+w+pad+" "+e, " "))
		}
	}
	lines = append(lines, "")
	if colors {
		lines = append(lines, "  "+bannerPaint("We", bannerGreen, true)+" "+bannerPaint("Extend", bannerRed, true)+bannerPaint(" the commons", bannerCream, true))
	} else {
		lines = append(lines, "  We Extend the commons")
	}
	return lines
}

// EOF: "banner.go"
