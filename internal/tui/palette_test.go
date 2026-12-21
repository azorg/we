// File: "palette_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestPaletteQueryAndParse(t *testing.T) {
	q := PaletteQuery()
	for _, want := range []string{"\x1b]10;?", "\x1b]11;?", "\x1b]4;0;?", "\x1b]4;15;?", "\x1b]2031;?", "\x1b[c"} {
		if !strings.Contains(q, want) {
			t.Errorf("query missing %q", want)
		}
	}
	reply := "\x1b]10;rgb:ffff/ffff/ffff\x1b\\\x1b]11;rgb:1010/1010/1010\x07\x1b]4;1;rgb:cdcd/0000/0000\x1b\\\x1b]2031;dark\x1b\\\x1b[?62;c"
	pal := ParsePaletteResponses(reply + "\x1b]11;rgb:ffff/ffff/ffff\x1b\\")
	if !pal.Detected || pal.Dark {
		t.Fatalf("palette = %+v", pal)
	}
	if pal.Foreground != "38;2;255;255;255" || pal.Background != "48;2;255;255;255" || pal.ANSI[1] != "38;2;205;0;0" {
		t.Fatalf("palette colors = %+v", pal)
	}
	if got := ResolveAutomaticTheme("auto", pal); got != "light" {
		t.Errorf("auto theme on light = %q", got)
	}
	dark := ParsePaletteResponses("\x1b]11;rgb:0000/0000/0000\x1b\\")
	if !dark.Dark || ResolveAutomaticTheme("automatic", TerminalPalette{}) != "dark" {
		t.Errorf("dark parse = %+v", dark)
	}
	if got := ResolveAutomaticTheme("pi", pal); got != "pi" {
		t.Errorf("explicit theme changed = %q", got)
	}
}

// EOF: "palette_test.go"
