// File: "lifecycle_test.go"

package tui

import (
	"bufio"
	"io"
	"os"
	"testing"
)

// startupTermSequences returns ESC and the string-terminator (ESC + backslash)
// used by the OSC/APC capability replies.
func startupTermSequences() (string, string) {
	esc := "\x1b"
	return esc, esc + string(rune(92))
}

// startupQuerySession builds a file-backed raw session whose input is the
// given bytes, matching the other startup capability tests.
func startupQuerySession(t *testing.T, input string) *session {
	t.Helper()
	in, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close() })
	if _, err := in.WriteString(input); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	out, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = out.Close() })
	return &session{
		rawIn: in, rawOut: out, rawReader: bufio.NewReader(in),
		themeName: "dark", noThemes: true,
	}
}

// TestQueryTerminalCapabilitiesPreservesUserInput pins the startup query
// window: capability replies interleaved with typing must be consumed, while
// the typed bytes are pushed back for the editor in their original order.
func TestQueryTerminalCapabilitiesPreservesUserInput(t *testing.T) {
	esc, st := startupTermSequences()
	input := "h" + esc + "[1;1R" + "i" + esc + "]11;rgb:0000/0000/0000" + st +
		esc + "[?7u" + esc + "_Gi=1;OK" + st + esc + "[?62;22c"
	s := startupQuerySession(t, input)
	s.queryTerminalCapabilities()
	if !s.kittyKeys || !s.terminalPalette.Detected {
		t.Fatalf("capabilities not applied: kitty=%v palette=%+v", s.kittyKeys, s.terminalPalette)
	}
	rest, err := io.ReadAll(s.rawReader)
	if err != nil {
		t.Fatal(err)
	}
	if string(rest) != "hi" {
		t.Fatalf("remaining input = %q, want %q", rest, "hi")
	}
}

// TestQueryTerminalCapabilitiesPreservesInputWithoutDA1 pins the timeout path:
// user input typed while the terminal never answers the capability query must
// not be swallowed by the startup window.
func TestQueryTerminalCapabilitiesPreservesInputWithoutDA1(t *testing.T) {
	s := startupQuerySession(t, "abc")
	s.queryTerminalCapabilities()
	rest, err := io.ReadAll(s.rawReader)
	if err != nil {
		t.Fatal(err)
	}
	if string(rest) != "abc" {
		t.Fatalf("remaining input = %q, want %q", rest, "abc")
	}
}

// TestQueryTerminalCapabilitiesConsumesTerminalReplies verifies the other
// side of the split: complete capability replies must not be replayed into
// the editor or the event loop.
func TestQueryTerminalCapabilitiesConsumesTerminalReplies(t *testing.T) {
	esc, st := startupTermSequences()
	input := esc + "[1;1R" + esc + "]11;rgb:ffff/ffff/ffff" + st +
		esc + "[?7u" + esc + "_Gi=1;OK" + st + esc + "[?62;22c"
	s := startupQuerySession(t, input)
	s.queryTerminalCapabilities()
	rest, err := io.ReadAll(s.rawReader)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 0 {
		t.Fatalf("remaining input = %q, want empty", rest)
	}
}

// EOF: "lifecycle_test.go"
