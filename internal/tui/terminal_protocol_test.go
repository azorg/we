// File: "terminal_protocol_test.go"

package tui

import (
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

// EOF: "terminal_protocol_test.go"
