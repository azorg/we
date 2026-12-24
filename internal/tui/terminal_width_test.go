// File: "terminal_width_test.go"

package tui

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/textwidth"
)

func widthReplies(widths []int) string {
	var b strings.Builder
	for _, w := range widths {
		fmt.Fprintf(&b, "\033[1;%dR", w+1)
	}
	return b.String()
}

func TestTerminalWidthProfileDetection(t *testing.T) {
	t.Cleanup(func() { textwidth.SetTerminalProfile(textwidth.TerminalProfile{}) })
	base := []int{1, 2, 1, 1, 2, 1, 2, 2, 2, 2, 2, 2, 0, 2, 1, 2, 2, 2}
	for _, tc := range []struct {
		name string
		set  func([]int)
		want textwidth.TerminalProfile
	}{
		{"standard", func(w []int) {}, textwidth.TerminalProfile{}},
		{"kitty", func(w []int) { w[10], w[16] = 4, 4 }, textwidth.TerminalProfile{AdditiveZWJ: true}},
		{"legacy", func(w []int) {
			w[4], w[6], w[10], w[12], w[13], w[16] = 1, 1, 4, 2, 4, 3
		}, textwidth.TerminalProfile{IgnoreVariationSelector16: true, AdditiveZWJ: true, AdditiveModifiers: true}},
		{"cterm", func(w []int) { w[4], w[6], w[10], w[13], w[16] = 1, 1, 4, 2, 3 }, textwidth.TerminalProfile{IgnoreVariationSelector16: true, AdditiveZWJ: true}},
		{"incomplete", func(w []int) { w[0] = 2 }, textwidth.TerminalProfile{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			widths := append([]int(nil), base...)
			tc.set(widths)
			got := parseTerminalWidthProfile(widthReplies(widths))
			if got != tc.want {
				t.Fatalf("profile = %+v, want %+v", got, tc.want)
			}
		})
	}
	if got := parseTerminalWidthProfile("partial"); got != (textwidth.TerminalProfile{}) {
		t.Fatalf("partial reply profile = %+v", got)
	}
	query := terminalWidthProbeQuery()
	if !strings.HasPrefix(query, "\033[?25l") || !strings.HasSuffix(query, "\033[?25h") || !strings.Contains(query, "⚠️\033[6n") {
		t.Fatalf("probe query = %q", query)
	}
}

func TestTerminalStartupAppliesWidthProfile(t *testing.T) {
	t.Cleanup(func() { textwidth.SetTerminalProfile(textwidth.TerminalProfile{}) })
	widths := []int{1, 2, 1, 1, 1, 1, 1, 2, 2, 2, 4, 2, 2, 4, 1, 2, 3, 2}
	dir := t.TempDir()
	in, err := os.CreateTemp(dir, "in")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.CreateTemp(dir, "out")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	reply := widthReplies(widths) + "\033[?62;c"
	if _, err := in.WriteString(reply); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	s := &session{rawIn: in, rawOut: out, rawReader: bufio.NewReader(in), themeName: "dark", noThemes: true}
	s.queryTerminalCapabilities()
	want := textwidth.TerminalProfile{IgnoreVariationSelector16: true, AdditiveZWJ: true, AdditiveModifiers: true}
	if got := textwidth.CurrentTerminalProfile(); got != want {
		t.Fatalf("profile = %+v, want %+v", got, want)
	}
	data, _ := os.ReadFile(out.Name())
	if !strings.HasPrefix(string(data), terminalWidthProbeQuery()) {
		t.Fatal("startup did not probe terminal widths")
	}
}

// EOF: "terminal_width_test.go"
