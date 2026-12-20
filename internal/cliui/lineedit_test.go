// File: "lineedit_test.go"

package cliui

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestLineEditorKeysHistoryCompletionCancel(t *testing.T) {
	var out bytes.Buffer
	hist := NewHistory(10)
	ed := &lineEditor{
		prompt:  "> ",
		out:     &out,
		history: hist,
		complete: func(line string, cursor int) (string, int, bool) {
			if line == "/thi" && cursor == 4 {
				return "/thinking ", 10, true
			}
			return "", 0, false
		},
	}
	for _, r := range "/thi" {
		if _, submit, err := ed.handleKey(string(r)); submit || err != nil {
			t.Fatalf("insert %q submit=%v err=%v", r, submit, err)
		}
	}
	if _, submit, err := ed.handleKey("tab"); submit || err != nil || string(ed.buf) != "/thinking " || ed.cursor != 10 {
		t.Fatalf("tab completion = %q cursor=%d submit=%v err=%v", string(ed.buf), ed.cursor, submit, err)
	}
	// Cursor movement and editing keys.
	ed.handleKey("left")
	ed.handleKey("backspace")
	if string(ed.buf) != "/thinkin " {
		t.Fatalf("left+backspace = %q", string(ed.buf))
	}
	ed.handleKey("home")
	ed.handleKey("delete")
	if string(ed.buf) != "thinkin " {
		t.Fatalf("home+delete = %q", string(ed.buf))
	}
	ed.handleKey("end")
	ed.handleKey("ctrl+u")
	if string(ed.buf) != "" {
		t.Fatalf("ctrl+u = %q", string(ed.buf))
	}
	ed.setLine("one two")
	ed.handleKey("ctrl+w")
	if string(ed.buf) != "one " {
		t.Fatalf("ctrl+w = %q", string(ed.buf))
	}
	ed.handleKey("left")
	ed.handleKey("ctrl+k")
	if string(ed.buf) != "one" {
		t.Fatalf("ctrl+k = %q", string(ed.buf))
	}
	line, submit, err := ed.handleKey("enter")
	if err != nil || !submit || line != "one" {
		t.Fatalf("enter = %q submit=%v err=%v", line, submit, err)
	}
	// History recall and draft restore.
	ed.setLine("")
	ed.handleKey("up")
	if string(ed.buf) != "one" {
		t.Fatalf("history up = %q", string(ed.buf))
	}
	ed.handleKey("down")
	if string(ed.buf) != "" {
		t.Fatalf("history down draft = %q", string(ed.buf))
	}
	if _, _, err := ed.handleKey("ctrl+c"); !errors.Is(err, ErrInterrupted) {
		t.Fatalf("ctrl+c err = %v", err)
	}
	empty := &lineEditor{out: &out}
	if _, _, err := empty.handleKey("ctrl+d"); !errors.Is(err, io.EOF) {
		t.Fatalf("ctrl+d empty err = %v", err)
	}
	ed.setLine("abc")
	ed.handleKey("home")
	ed.handleKey("ctrl+d")
	if string(ed.buf) != "bc" {
		t.Fatalf("ctrl+d non-empty = %q", string(ed.buf))
	}
}

func TestReadInteractiveKeySequences(t *testing.T) {
	raw := "\x1b[A\x1b[B\x1b[C\x1b[D\x1b[3~\t\r\x03\x04é"
	r := bufio.NewReader(strings.NewReader(raw))
	want := []string{"up", "down", "right", "left", "delete", "tab", "enter", "ctrl+c", "ctrl+d", "é"}
	for _, w := range want {
		key, ok, err := readInteractiveKey(r, 0)
		if err != nil || !ok || key != w {
			t.Fatalf("key = %q ok=%v err=%v, want %q", key, ok, err, w)
		}
	}
}

func TestReadInteractiveLineFallbackOnNonTTY(t *testing.T) {
	path := t.TempDir() + "/input.txt"
	if err := os.WriteFile(path, []byte("hello\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var out bytes.Buffer
	line, err := ReadInteractiveLine(f, r, &out, "> ", nil, nil)
	if err != nil || line != "hello" || out.String() != "> " {
		t.Fatalf("first = %q err=%v out=%q", line, err, out.String())
	}
	line, err = ReadInteractiveLine(f, r, &out, "", nil, nil)
	if err != nil || line != "world" {
		t.Fatalf("second = %q err=%v", line, err)
	}
}

// EOF: "lineedit_test.go"
