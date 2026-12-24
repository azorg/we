// File: "clipboard_test.go"

package tui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// clipboardTestSession prepares an editor session with an isolated agent
// directory and an output buffer for OSC 52 capture.
func clipboardTestSession(t *testing.T) (*session, *bytes.Buffer) {
	t.Helper()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	var out bytes.Buffer
	s := editorTestSession()
	s.out = &out
	return s, &out
}

// clipboardEnvIsolate clears the clipboard-related environment so the host
// session (display, WSL, SSH, multiplexer markers) cannot leak into a test.
func clipboardEnvIsolate(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"DISPLAY", "WAYLAND_DISPLAY", "XDG_SESSION_TYPE", "TERMUX_VERSION",
		"WSL_DISTRO_NAME", "WSL_INTEROP", "WSLENV", "WT_SESSION",
		"SSH_CONNECTION", "SSH_CLIENT", "MOSH_CONNECTION", "WE_CLIPBOARD_OSC52",
	} {
		t.Setenv(key, "")
	}
}

// writeClipboardStub installs an executable shell stub for a clipboard tool.
func writeClipboardStub(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

const clipboardHint = "clipboard unavailable: use terminal paste (Ctrl+Shift+V)"

func TestClipboardPasteFromSystemUtility(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args.log")
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", "stub:0")
	t.Setenv("CLIPBOARD_ARGS_LOG", argsLog)
	writeClipboardStub(t, dir, "xclip", "#!/bin/sh\nprintf '%s' \"$*\" > \"$CLIPBOARD_ARGS_LOG\"\nprintf 'SYSTEM-CLIP'\n")
	s, _ := clipboardTestSession(t)
	ctx := context.Background()
	s.handleKeyName(ctx, "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "SYSTEM-CLIP" {
		t.Fatalf("Ctrl+V paste buffer = %q, want SYSTEM-CLIP", got)
	}
	if s.cursor != len([]rune("SYSTEM-CLIP")) {
		t.Errorf("cursor after paste = %d", s.cursor)
	}
	logged, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read args log: %v", err)
	}
	if got := string(logged); got != "-selection clipboard -out" {
		t.Errorf("xclip text args = %q, want -selection clipboard -out", got)
	}
	// Undo restores the editor; the action is rebindable (Alt+V).
	s.handleKeyName(ctx, "ctrl+z", 0, nil)
	if got := string(s.editBuffer); got != "" {
		t.Fatalf("undo after paste buffer = %q, want empty", got)
	}
	s.bindings.Bindings["app.input.paste"] = []string{"alt+v"}
	s.handleKeyName(ctx, "alt+v", 0, nil)
	if got := string(s.editBuffer); got != "SYSTEM-CLIP" {
		t.Fatalf("Alt+V paste buffer = %q, want SYSTEM-CLIP", got)
	}
}

func TestClipboardPasteWaylandUsesWlPaste(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args.log")
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("CLIPBOARD_ARGS_LOG", argsLog)
	writeClipboardStub(t, dir, "wl-paste", "#!/bin/sh\nprintf '%s' \"$*\" > \"$CLIPBOARD_ARGS_LOG\"\nprintf 'WAYLAND-CLIP'\n")
	s, _ := clipboardTestSession(t)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "WAYLAND-CLIP" {
		t.Fatalf("Wayland paste buffer = %q, want WAYLAND-CLIP", got)
	}
	logged, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read args log: %v", err)
	}
	if got := string(logged); got != "--no-newline --type text" {
		t.Errorf("wl-paste args = %q, want --no-newline --type text", got)
	}
}

func TestClipboardPasteXselFallback(t *testing.T) {
	dir := t.TempDir()
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", "stub:0")
	writeClipboardStub(t, dir, "xclip", "#!/bin/sh\nexit 1\n")
	writeClipboardStub(t, dir, "xsel", "#!/bin/sh\nprintf 'XSEL-CLIP'\n")
	s, _ := clipboardTestSession(t)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "XSEL-CLIP" {
		t.Fatalf("xsel fallback buffer = %q, want XSEL-CLIP", got)
	}
}

func TestClipboardPasteOSC52QueryAndLeftoverInput(t *testing.T) {
	dir := t.TempDir()
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	s, out := clipboardTestSession(t)
	reply := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("OSC-CLIP")) + "\x07"
	s.rawReader = bufio.NewReader(strings.NewReader("ab" + reply + "cd"))
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "OSC-CLIP" {
		t.Fatalf("OSC 52 paste buffer = %q, want OSC-CLIP", got)
	}
	if !strings.Contains(out.String(), "\x1b]52;c;?\x07") {
		t.Errorf("OSC 52 query missing from output: %q", out.String())
	}
	// User bytes before and after the terminal reply stay in the input queue.
	got := make([]byte, 0, 4)
	for i := 0; i < 4; i++ {
		b, ok, err := readInputByte(s.rawReader, 0, 10)
		if err != nil || !ok {
			t.Fatalf("pushed-back byte %d: ok=%v err=%v", i, ok, err)
		}
		got = append(got, b)
	}
	if string(got) != "abcd" {
		t.Fatalf("leftover input = %q, want abcd", string(got))
	}
}

func TestClipboardPasteOSC52StringTerminator(t *testing.T) {
	dir := t.TempDir()
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	s, _ := clipboardTestSession(t)
	reply := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("OSC-ST")) + "\x1b\\"
	s.rawReader = bufio.NewReader(strings.NewReader(reply))
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "OSC-ST" {
		t.Fatalf("OSC 52 ST paste buffer = %q, want OSC-ST", got)
	}
}

func TestClipboardPasteEmptyUtilityFallsBackToOSC52(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "xsel.log")
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", "stub:0")
	t.Setenv("CLIPBOARD_ARGS_LOG", argsLog)
	writeClipboardStub(t, dir, "xclip", "#!/bin/sh\nexit 0\n")
	writeClipboardStub(t, dir, "xsel", "#!/bin/sh\nprintf '%s' \"$*\" > \"$CLIPBOARD_ARGS_LOG\"\nprintf 'STALE-XSEL'\n")
	s, _ := clipboardTestSession(t)
	reply := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("FALLBACK")) + "\x07"
	s.rawReader = bufio.NewReader(strings.NewReader(reply))
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "FALLBACK" {
		t.Fatalf("empty utility fallback buffer = %q, want FALLBACK", got)
	}
	// An empty successful read means an empty clipboard: no stale fallback to
	// another clipboard backend.
	if _, err := os.Stat(argsLog); err == nil {
		t.Fatal("xsel consulted after a successful empty xclip read")
	}
}

func TestClipboardPasteLargePasteUsesAtomicMarker(t *testing.T) {
	dir := t.TempDir()
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", "stub:0")
	writeClipboardStub(t, dir, "xclip", "#!/bin/sh\nprintf 'l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\nl11\n'\n")
	s, _ := clipboardTestSession(t)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "[paste #1 11 lines]" {
		t.Fatalf("large paste buffer = %q, want marker", got)
	}
	expanded := s.expandPastes(string(s.editBuffer))
	want := "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\nl11\n"
	if expanded != want {
		t.Fatalf("expanded large paste = %q, want %q", expanded, want)
	}
}

func TestClipboardPasteBrokenUtilityShowsHint(t *testing.T) {
	dir := t.TempDir()
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", "stub:0")
	writeClipboardStub(t, dir, "xclip", "#!/bin/sh\nexit 1\n")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	s, out := clipboardTestSession(t)
	s.rawReader = bufio.NewReader(strings.NewReader(""))
	s.handleKeyName(context.Background(), "ctrl+v", r.Fd(), nil)
	if len(s.editBuffer) != 0 {
		t.Fatalf("broken utility inserted text: %q", string(s.editBuffer))
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), clipboardHint) {
		t.Fatalf("missing clipboard hint; transcript=%v out=%q", s.transcript, out.String())
	}
}

func TestClipboardPasteMissingUtilityShowsHint(t *testing.T) {
	dir := t.TempDir()
	clipboardEnvIsolate(t)
	t.Setenv("PATH", dir)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	s, _ := clipboardTestSession(t)
	s.rawReader = bufio.NewReader(strings.NewReader(""))
	s.handleKeyName(context.Background(), "ctrl+v", r.Fd(), nil)
	if len(s.editBuffer) != 0 {
		t.Fatalf("missing utility inserted text: %q", string(s.editBuffer))
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), clipboardHint) {
		t.Fatalf("missing clipboard hint; transcript=%v", s.transcript)
	}
}

// EOF: "clipboard_test.go"
