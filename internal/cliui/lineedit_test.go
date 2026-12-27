// File: "lineedit_test.go"

package cliui

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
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
	_, _, _ = ed.handleKey("left")
	_, _, _ = ed.handleKey("backspace")
	if string(ed.buf) != "/thinkin " {
		t.Fatalf("left+backspace = %q", string(ed.buf))
	}
	_, _, _ = ed.handleKey("home")
	_, _, _ = ed.handleKey("delete")
	if string(ed.buf) != "thinkin " {
		t.Fatalf("home+delete = %q", string(ed.buf))
	}
	_, _, _ = ed.handleKey("end")
	_, _, _ = ed.handleKey("ctrl+u")
	if string(ed.buf) != "" {
		t.Fatalf("ctrl+u = %q", string(ed.buf))
	}
	ed.setLine("one two")
	_, _, _ = ed.handleKey("ctrl+w")
	if string(ed.buf) != "one " {
		t.Fatalf("ctrl+w = %q", string(ed.buf))
	}
	_, _, _ = ed.handleKey("left")
	_, _, _ = ed.handleKey("ctrl+k")
	if string(ed.buf) != "one" {
		t.Fatalf("ctrl+k = %q", string(ed.buf))
	}
	line, submit, err := ed.handleKey("enter")
	if err != nil || !submit || line != "one" {
		t.Fatalf("enter = %q submit=%v err=%v", line, submit, err)
	}
	// History recall and draft restore.
	ed.setLine("")
	_, _, _ = ed.handleKey("up")
	if string(ed.buf) != "one" {
		t.Fatalf("history up = %q", string(ed.buf))
	}
	_, _, _ = ed.handleKey("down")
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
	_, _, _ = ed.handleKey("home")
	_, _, _ = ed.handleKey("ctrl+d")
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
	defer func() { _ = f.Close() }()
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

func TestLineEditorWrappedPromptRedrawClearsPreviousRows(t *testing.T) {
	var out bytes.Buffer
	ed := &lineEditor{
		prompt: "Theme (catppuccin|cyberpunk|dark|dracula|gost|green-unix|gruvbox|light|nord|one-dark|one-half|pi|tokyo-night|youth) [dark]:",
		cols:   80,
		out:    &out,
	}
	if err := ed.redraw(); err != nil {
		t.Fatal(err)
	}
	if ed.endRow == 0 {
		t.Fatalf("expected wrapped prompt to occupy more than one row, endRow=%d", ed.endRow)
	}
	out.Reset()
	ed.buf = []rune("theme")
	ed.cursor = len(ed.buf)
	if err := ed.redraw(); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, fmt.Sprintf("\r\x1b[%dA\x1b[J", ed.endRow)) {
		t.Fatalf("wrapped redraw did not clear from the first prompt row: %q (endRow=%d)", got, ed.endRow)
	}
	if strings.Contains(got, "\r\x1b[K") {
		t.Fatalf("wrapped redraw still uses single-line clear: %q", got)
	}
	// Cursor movement within a wrapped buffer positions it on the earlier row.
	out.Reset()
	ed2 := &lineEditor{prompt: ">", cols: 10, out: &out}
	ed2.buf = []rune("abcdefghijkl")
	ed2.cursor = 2
	if err := ed2.redraw(); err != nil {
		t.Fatal(err)
	}
	got = out.String()
	if !strings.Contains(got, "\r\x1b[1A\x1b[3C") {
		t.Fatalf("cursor on first wrapped row not repositioned: %q", got)
	}
	out.Reset()
	if err := ed2.finishLine(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "\r\x1b[1B\r\n") {
		t.Fatalf("finishLine did not return to the last prompt row: %q", got)
	}
}

func TestLineEditorExplicitChoices(t *testing.T) {
	for _, tc := range []struct {
		keys   string
		want   string
		cursor int
	}{
		{"tab", "ёж界", 2},
		{"down tab", "ёжик界", 4},
		{"up tab", "ёжики界", 5},
		{"pagedown pagedown tab", "ёжики界", 5},
		{"up pageup shift+tab tab", "ёжик界", 4},
		{"down down up tab", "ёжик界", 4},
		{"up enter", "ёж界", 2},
		{"down escape tab", "ёж界", 2},
		{"down x tab", "ёжx界", 3},
	} {
		t.Run(tc.keys, func(t *testing.T) {
			h := NewHistory(5)
			h.Add("old")
			ed := lineEditor{history: h, complete: func(s string, pos int) (string, int, bool) {
				return "ёж界", 2, s == "ё界" && pos == 1
			}, choices: func(s string, pos int) []string {
				if s == "ёж界" && pos == 2 {
					return []string{"ёжик界", "ёжики界"}
				}
				return nil
			}}
			ed.setLine("ё界")
			ed.cursor = 1
			for _, key := range strings.Fields("tab " + tc.keys) {
				line, submit, err := ed.handleKey(key)
				if err != nil || submit != (key == "enter") || submit && line != tc.want {
					t.Fatalf("%s: line=%q submit=%v err=%v", key, line, submit, err)
				}
				if (key == "up" || key == "down") && string(ed.buf) != "ёж界" {
					t.Fatalf("%s changed input: %q", key, string(ed.buf))
				}
			}
			if string(ed.buf) != tc.want || ed.cursor != tc.cursor {
				t.Fatalf("got %q at %d, want %q at %d", string(ed.buf), ed.cursor, tc.want, tc.cursor)
			}
		})
	}
}

func TestLineEditorChoiceDisplay(t *testing.T) {
	var out bytes.Buffer
	const unsafeLine = "a\x1b[31m\n\u009b"
	ed := lineEditor{out: &out, choices: func(string, int) []string {
		return []string{unsafeLine, "another"}
	}}
	for _, key := range []string{"tab", "down", "tab"} {
		out.Reset()
		_, _, _ = ed.handleKey(key)
		if err := ed.redraw(); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		if strings.Contains(got, "\x1b[31m") || strings.ContainsAny(strings.ReplaceAll(got, "\r\n", ""), "\n\u009b") {
			t.Fatalf("unsafe output: %q", got)
		}
		if strings.Contains(got, "another") != (len(ed.buf) == 0) || !strings.Contains(got, "a") {
			t.Fatalf("unexpected menu after %s: %q", key, got)
		}
	}
	if string(ed.buf) != unsafeLine {
		t.Fatalf("escaped the value instead of the display: %q", string(ed.buf))
	}
}

func TestLineEditorMenuEscapeAndSubmit(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		var out bytes.Buffer
		ed := lineEditor{out: &out, rows: 2, cols: 8, choices: func(string, int) []string {
			return []string{"first", "second choice"}
		}}
		raw := "x\t\x1b[A"
		if cancel {
			raw += "\x1b"
		}
		r := bufio.NewReader(strings.NewReader(raw + "\r"))
		for {
			key, ok, err := readInteractiveKey(r, 0)
			if !ok || err != nil {
				t.Fatalf("read key: %q %v", key, err)
			}
			out.Reset()
			line, submit, err := ed.handleKey(key)
			if err != nil {
				t.Fatal(err)
			}
			if submit {
				if err := ed.finishLine(); err != nil || line != "x" || strings.Contains(out.String(), "\x1b[J") == cancel {
					t.Fatalf("finish: line=%q out=%q err=%v", line, out.String(), err)
				}
				break
			}
			if err := ed.redraw(); err != nil {
				t.Fatal(err)
			}
			if key == "up" && !strings.Contains(out.String(), "\r\n> second\r\x1b[1A") {
				t.Fatalf("selected row: %q", out.String())
			}
			if key == "escape" && len(ed.menu) != 0 {
				t.Fatal("escape left menu open")
			}
		}
	}
}

// EOF: "lineedit_test.go"
