// File: "fuzz_test.go"

package cliui

import (
	"bytes"
	"testing"
)

func FuzzLineEditorHandleKey(f *testing.F) {
	for _, s := range []string{
		"", "a", "/config set config:theme dark", "tab", "enter", "backspace",
		"delete", "left", "right", "up", "down", "home", "end", "ctrl+u",
		"ctrl+k", "ctrl+w", "ctrl+c", "ctrl+d", "escape", "тест", "🙂", "\x1b[A",
	} {
		f.Add(s)
	}
	keys := []string{
		"backspace", "delete", "left", "right", "up", "down", "home", "end",
		"ctrl+u", "ctrl+k", "ctrl+w", "tab", "escape", "a", "é", "🙂",
	}
	f.Fuzz(func(t *testing.T, key string) {
		if len(key) > 64 {
			key = key[:64]
		}
		var out bytes.Buffer
		ed := &lineEditor{
			prompt:  "> ",
			out:     &out,
			history: NewHistory(8),
			cols:    80,
			complete: func(line string, cursor int) (string, int, bool) {
				if cursor < 0 || cursor > len([]rune(line)) {
					t.Fatalf("completer cursor out of range: line=%q cursor=%d", line, cursor)
				}
				if len(line) > 0 && line[0] == '/' {
					return line + "x", len([]rune(line)) + 1, true
				}
				return "", 0, false
			},
		}
		for i, b := range []byte(key) {
			if i >= 64 {
				break
			}
			k := keys[int(b)%len(keys)]
			_, submit, err := ed.handleKey(k)
			if err != nil || submit {
				break
			}
			if ed.cursor < 0 || ed.cursor > len(ed.buf) {
				t.Fatalf("cursor out of range after %q: cursor=%d len=%d", k, ed.cursor, len(ed.buf))
			}
		}
		if _, _, err := ed.handleKey(key); err != nil {
			// ErrInterrupted/EOF are valid outcomes for ctrl+c/ctrl+d keys.
			_ = err
		}
		if ed.cursor < 0 || ed.cursor > len(ed.buf) {
			t.Fatalf("cursor out of range after raw key: cursor=%d len=%d", ed.cursor, len(ed.buf))
		}
	})
}

// EOF: "fuzz_test.go"
