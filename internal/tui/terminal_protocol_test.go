// File: "terminal_protocol_test.go"

package tui

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

func TestTerminalCapabilitiesAndKeyboardProtocols(t *testing.T) {
	q := TerminalCapabilitiesQuery()
	for _, want := range []string{"\x1b[?u", "\x1b]10;?", "\x1b]11;?", "\x1b]4;15;?", "\x1b]2031;?", "\x1b[c"} {
		if !strings.Contains(q, want) {
			t.Errorf("capability query missing %q", want)
		}
	}
	if KeyProtocolEnable(true) != "\x1b[>7u" || KeyProtocolDisable(true) != "\x1b[<u" {
		t.Errorf("kitty protocol sequences wrong")
	}
	if KeyProtocolEnable(false) != "\x1b[>4;2m" || KeyProtocolDisable(false) != "\x1b[>4;0m" {
		t.Errorf("modifyOtherKeys fallback sequences wrong")
	}
	reply := "\x1b[?7u\x1b]11;rgb:1010/1010/1010\x1b\\\x1b]2031;dark\x1b\\\x1b[?62;c"
	pal, kitty := ParseTerminalCapabilities(reply)
	if !kitty || !pal.Detected || !pal.Dark || pal.Background != "48;2;16;16;16" {
		t.Fatalf("capabilities = %+v kitty=%v", pal, kitty)
	}
}

func TestParseEscapeKeySequenceKittyEventTypes(t *testing.T) {
	if got := parseEscapeKeySequence("97;5u"); got != "ctrl+a" {
		t.Errorf("ctrl+a = %q", got)
	}
	if got := parseEscapeKeySequence("97;5:2u"); got != "ctrl+a" {
		t.Errorf("kitty repeat = %q", got)
	}
	if got := parseEscapeKeySequence("97;1:3u"); got != "" {
		t.Errorf("kitty release should be ignored, got %q", got)
	}
	if got := parseEscapeKeySequence("27;5;97~"); got != "ctrl+a" {
		t.Errorf("modifyOtherKeys = %q", got)
	}
	if got := parseEscapeKeySequence("13;5u"); got != "ctrl+enter" {
		t.Errorf("kitty ctrl+enter = %q", got)
	}
	if got := parseEscapeKeySequence("27;5;13~"); got != "ctrl+enter" {
		t.Errorf("modifyOtherKeys ctrl+enter = %q", got)
	}
}

// TestLateKittyReplyEnablesKeyProtocol covers a capability reply that arrives
// after the startup query window (slow ssh, multiplexer): the protocol must be
// enabled then, so modified keys such as Ctrl+Enter still arrive, and a
// non-Kitty reply (DA1) must not switch the protocol on.
func TestLateKittyReplyEnablesKeyProtocol(t *testing.T) {
	s := &session{}
	s.dispatchEscape(context.Background(), "?62c", 0, nil)
	if s.kittyKeys {
		t.Fatal("DA1 reply must not enable the Kitty keyboard protocol")
	}
	s.dispatchEscape(context.Background(), "?7u", 0, nil)
	if !s.kittyKeys {
		t.Fatal("late Kitty reply must enable the keyboard protocol")
	}
}

// TestLateKittyReplyDisablesModifyOtherKeys covers a Kitty capability reply
// that arrives after the startup capability window: the modifyOtherKeys
// fallback enabled at startup must be switched off when the Kitty protocol is
// switched on, otherwise the terminal keeps the modified keyboard mode after
// the TUI exits (Ctrl+L and other Ctrl keys stop working in the shell).
func TestLateKittyReplyDisablesModifyOtherKeys(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "rawout")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{rawOut: f, modifyOtherKeys: true}
	s.enableLateKeyProtocol()
	if !s.kittyKeys || s.modifyOtherKeys {
		t.Fatalf("protocol state after late reply: kitty=%v modifyOtherKeys=%v, want true/false", s.kittyKeys, s.modifyOtherKeys)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	off := strings.Index(got, KeyProtocolDisable(false))
	on := strings.Index(got, KeyProtocolEnable(true))
	if off < 0 || on < 0 {
		t.Fatalf("late reply must disable modifyOtherKeys and enable Kitty, got %q", got)
	}
	if off > on {
		t.Fatalf("modifyOtherKeys must be disabled before Kitty is enabled, got %q", got)
	}
}

// TestKeyProtocolDisableCoversEveryEnabledProtocol checks that teardown resets
// each keyboard protocol the session enabled.
func TestKeyProtocolDisableCoversEveryEnabledProtocol(t *testing.T) {
	cases := []struct {
		name string
		s    *session
		want string
	}{
		{"none", &session{}, ""},
		{"kitty", &session{kittyKeys: true}, KeyProtocolDisable(true)},
		{"modifyOtherKeys", &session{modifyOtherKeys: true}, KeyProtocolDisable(false)},
		{"both", &session{kittyKeys: true, modifyOtherKeys: true}, KeyProtocolDisable(true) + KeyProtocolDisable(false)},
	}
	for _, tc := range cases {
		if got := tc.s.keyProtocolDisable(); got != tc.want {
			t.Errorf("%s: keyProtocolDisable() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSuspendNoopWithoutRawTerminal(t *testing.T) {
	s := &session{}
	s.suspendTerminal() // must not panic or stop the test process
}

func TestTerminalStartupNegotiatesExactlyOneKeyboardProtocol(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		kitty       bool
	}{
		{"kitty", "\x1b[?7u\x1b[?62;c", true},
		{"DA1 only", "\x1b[?62;c", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, err := os.CreateTemp(t.TempDir(), "input")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := in.Close(); err != nil {
					t.Error(err)
				}
			})
			out, err := os.CreateTemp(t.TempDir(), "output")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := out.Close(); err != nil {
					t.Error(err)
				}
			})
			if n, err := in.WriteString(tc.reply); err != nil || n != len(tc.reply) {
				t.Fatalf("write reply: %d bytes, err=%v", n, err)
			}
			if pos, err := in.Seek(0, io.SeekStart); err != nil || pos != 0 {
				t.Fatalf("rewind reply: pos=%d err=%v", pos, err)
			}
			s := &session{rawIn: in, rawOut: out, rawReader: bufio.NewReader(in), themeName: "automatic", noThemes: true}
			s.queryTerminalCapabilities()
			if s.kittyKeys != tc.kitty || s.modifyOtherKeys == tc.kitty || s.themeName != "dark" || s.theme.Name != "dark" {
				t.Fatalf("startup: kitty=%v fallback=%v theme=%q/%q", s.kittyKeys, s.modifyOtherKeys, s.themeName, s.theme.Name)
			}
			enable := KeyProtocolEnable(tc.kitty)
			if got := s.keyProtocolEnable(); got != enable {
				t.Errorf("resume sequence = %q, want %q", got, enable)
			}
			data, err := os.ReadFile(out.Name())
			if want := terminalWidthProbeQuery() + TerminalCapabilitiesQuery() + enable; err != nil || string(data) != want {
				t.Fatalf("terminal output = %q, err=%v; want %q", data, err, want)
			}
		})
	}
}

func TestLatePaletteReplyPreservesFollowingEditorInput(t *testing.T) {
	for _, tc := range []struct {
		name, terminator string
	}{{"BEL", "\x07"}, {"ST", "\x1b\\"}} {
		t.Run(tc.name, func(t *testing.T) {
			s := editorTestSession()
			s.noThemes = true
			s.themeName = "auto"
			s.lastFrame = []string{"before palette reply"}
			input := "]11;rgb:ffff/ffff/ffff" + tc.terminator + "x"
			s.rawReader = bufio.NewReader(strings.NewReader(input))
			if data, err := s.rawReader.Peek(len(input)); err != nil || string(data) != input {
				t.Fatalf("buffer input = %q, err=%v", data, err)
			}
			s.handleRawKey(context.Background(), 27, 0, nil)
			if !s.terminalPalette.Detected || s.terminalPalette.Dark || s.terminalPalette.Background != "48;2;255;255;255" || s.themeName != "light" || s.theme.Name != "light" || s.lastFrame != nil {
				t.Fatalf("late reply: palette=%+v theme=%q/%q frame=%q", s.terminalPalette, s.themeName, s.theme.Name, s.lastFrame)
			}
			if len(s.editBuffer) != 0 || s.cursor != 0 {
				t.Fatalf("palette reply reached editor: buffer=%q cursor=%d", string(s.editBuffer), s.cursor)
			}
			b, err := s.rawReader.ReadByte()
			if err != nil || b != 'x' {
				t.Fatalf("byte after reply = %q, err=%v; want x", b, err)
			}
			s.handleRawKey(context.Background(), b, 0, nil)
			if got := string(s.editBuffer); got != "x" || s.cursor != 1 {
				t.Fatalf("editor after reply = %q, cursor=%d", got, s.cursor)
			}
		})
	}
}

// EOF: "terminal_protocol_test.go"
