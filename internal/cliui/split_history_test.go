// File: "split_history_test.go"

package cliui

import (
	"bufio"
	"bytes"
	"os"
	"reflect"
	"testing"
)

// TestSplitHistoryRoutesSlashAndPrompt verifies that slash commands and other
// lines live in independent histories and that navigation follows the kind of
// the current line without mixing streams.
func TestSplitHistoryRoutesSlashAndPrompt(t *testing.T) {
	h := NewSplitHistory(10)
	h.Add("prompt one")
	h.Add("/help")
	h.Add("prompt two")
	h.Add("/help keys")

	if want := []string{"prompt one", "prompt two"}; !reflect.DeepEqual(h.Prompt().Entries(), want) {
		t.Fatalf("prompt entries = %#v, want %#v", h.Prompt().Entries(), want)
	}
	if want := []string{"/help", "/help keys"}; !reflect.DeepEqual(h.Command().Entries(), want) {
		t.Fatalf("command entries = %#v, want %#v", h.Command().Entries(), want)
	}

	if got, ok := h.Prev(""); !ok || got != "prompt two" {
		t.Fatalf("Prev prompt 1 = %q ok=%v", got, ok)
	}
	if got, ok := h.Prev(""); !ok || got != "prompt one" {
		t.Fatalf("Prev prompt 2 = %q ok=%v", got, ok)
	}
	if got, ok := h.Prev(""); ok || got != "prompt one" {
		t.Fatalf("Prev prompt at oldest = %q ok=%v", got, ok)
	}

	if got, ok := h.Prev("/"); !ok || got != "/help keys" {
		t.Fatalf("Prev command 1 = %q ok=%v", got, ok)
	}
	if got, ok := h.Prev("/"); !ok || got != "/help" {
		t.Fatalf("Prev command 2 = %q ok=%v", got, ok)
	}
	if got, ok := h.Next(); !ok || got != "/help keys" {
		t.Fatalf("Next command = %q ok=%v", got, ok)
	}
	if got, ok := h.Next(); !ok || got != "/" {
		t.Fatalf("Next command draft = %q ok=%v", got, ok)
	}
	if got, ok := h.Next(); ok {
		t.Fatalf("Next after reset = %q ok=%v", got, ok)
	}

	// Switching back to the prompt stream starts from the newest entry because
	// the stream switch reset prompt browsing.
	if got, ok := h.Prev(""); !ok || got != "prompt two" {
		t.Fatalf("Prev prompt after switch = %q ok=%v", got, ok)
	}
}

// TestSplitHistoryNeverMixesStreams verifies that an empty stream does not
// fall back to the other stream.
func TestSplitHistoryNeverMixesStreams(t *testing.T) {
	h := NewSplitHistory(10)
	h.Add("prompt one")
	if got, ok := h.Prev("/"); ok || got != "" {
		t.Fatalf("Prev command with empty command history = %q ok=%v", got, ok)
	}

	h = NewSplitHistory(10)
	h.Add("/help")
	if got, ok := h.Prev(""); ok || got != "" {
		t.Fatalf("Prev prompt with empty prompt history = %q ok=%v", got, ok)
	}
}

// TestSplitHistoryLimitAndDedup verifies per-stream limits, consecutive
// duplicate suppression and empty-line handling.
func TestSplitHistoryLimitAndDedup(t *testing.T) {
	h := NewSplitHistory(2)
	h.Add("")
	h.Add("   ")
	h.Add("p1")
	h.Add("p2")
	h.Add("p2")
	h.Add("p3")
	h.Add("/c1")
	h.Add("/c2")
	h.Add("/c2")
	h.Add("p3")

	if want := []string{"p2", "p3"}; !reflect.DeepEqual(h.Prompt().Entries(), want) {
		t.Fatalf("prompt entries = %#v, want %#v", h.Prompt().Entries(), want)
	}
	if want := []string{"/c1", "/c2"}; !reflect.DeepEqual(h.Command().Entries(), want) {
		t.Fatalf("command entries = %#v, want %#v", h.Command().Entries(), want)
	}
}

// TestLineEditorSplitHistoryRecall verifies the interactive line editor recalls
// prompts from an empty buffer and commands after a slash prefix.
func TestLineEditorSplitHistoryRecall(t *testing.T) {
	var out bytes.Buffer
	ed := &lineEditor{prompt: "> ", out: &out, history: NewSplitHistory(10)}
	typeLine := func(line string) string {
		t.Helper()
		ed.setLine("")
		for _, r := range line {
			if _, submit, err := ed.handleKey(string(r)); submit || err != nil {
				t.Fatalf("insert %q submit=%v err=%v", r, submit, err)
			}
		}
		got, submit, err := ed.handleKey("enter")
		if err != nil || !submit {
			t.Fatalf("enter submit=%v err=%v", submit, err)
		}
		return got
	}
	if got := typeLine("hello prompt"); got != "hello prompt" {
		t.Fatalf("prompt submit = %q", got)
	}
	if got := typeLine("/help"); got != "/help" {
		t.Fatalf("command submit = %q", got)
	}

	ed.setLine("")
	_, _, _ = ed.handleKey("up")
	if got := string(ed.buf); got != "hello prompt" {
		t.Fatalf("empty Up = %q, want hello prompt", got)
	}
	_, _, _ = ed.handleKey("down")
	if got := string(ed.buf); got != "" {
		t.Fatalf("Down draft = %q, want empty", got)
	}

	ed.setLine("/")
	_, _, _ = ed.handleKey("up")
	if got := string(ed.buf); got != "/help" {
		t.Fatalf("slash Up = %q, want /help", got)
	}
	_, _, _ = ed.handleKey("down")
	if got := string(ed.buf); got != "/" {
		t.Fatalf("slash Down draft = %q, want slash", got)
	}
}

// TestReadInteractiveLineSplitHistoryFallback verifies the non-TTY fallback
// path stays unchanged when a split history is passed.
func TestReadInteractiveLineSplitHistoryFallback(t *testing.T) {
	path := t.TempDir() + "/input.txt"
	if err := os.WriteFile(path, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var out bytes.Buffer
	line, err := ReadInteractiveLine(f, bufio.NewReader(f), &out, "> ", NewSplitHistory(10), nil)
	if err != nil || line != "hello" || out.String() != "> " {
		t.Fatalf("line = %q err=%v out=%q", line, err, out.String())
	}
}

// TestSplitHistoryNextForUsesCurrentLineKind verifies that Down follows the
// stream of the current line and never advances prompt history for a slash
// line (or command history for a prompt line).
func TestSplitHistoryNextForUsesCurrentLineKind(t *testing.T) {
	h := NewSplitHistory(10)
	h.Add("prompt one")
	h.Add("prompt two")
	h.Add("/help")
	h.Add("/help keys")

	if got, ok := h.Prev(""); !ok || got != "prompt two" {
		t.Fatalf("Prev prompt = %q ok=%v", got, ok)
	}
	if got, ok := h.NextFor("/"); ok || got != "" {
		t.Fatalf("NextFor slash after prompt browsing = %q ok=%v, want no movement", got, ok)
	}
	if got, ok := h.Prev("/"); !ok || got != "/help keys" {
		t.Fatalf("Prev command after slash switch = %q ok=%v", got, ok)
	}
	if got, ok := h.NextFor("plain"); ok || got != "" {
		t.Fatalf("NextFor prompt after command browsing = %q ok=%v, want no movement", got, ok)
	}
	if got, ok := h.Prev("/"); !ok || got != "/help keys" {
		t.Fatalf("Prev command must restart after stream reset = %q ok=%v", got, ok)
	}
	if got, ok := h.Prev("/"); !ok || got != "/help" {
		t.Fatalf("Prev older command = %q ok=%v", got, ok)
	}
	if got, ok := h.NextFor("/"); !ok || got != "/help keys" {
		t.Fatalf("NextFor slash command = %q ok=%v, want /help keys", got, ok)
	}
	if got, ok := h.NextFor("/"); !ok || got != "/" {
		t.Fatalf("NextFor slash draft = %q ok=%v, want draft", got, ok)
	}
}

// TestLineEditorSlashDownDoesNotAdvancePromptHistory verifies the interactive
// line editor keeps a slash line intact when prompt history was browsed before
// and Down is pressed after switching the line to a command.
func TestLineEditorSlashDownDoesNotAdvancePromptHistory(t *testing.T) {
	var out bytes.Buffer
	ed := &lineEditor{prompt: "> ", out: &out, history: NewSplitHistory(10)}
	h := ed.history.(*SplitHistory)
	h.Add("prompt one")
	h.Add("prompt two")
	h.Add("/help")
	h.Add("/help keys")

	ed.setLine("")
	_, _, _ = ed.handleKey("up")
	if got := string(ed.buf); got != "prompt two" {
		t.Fatalf("empty Up = %q, want prompt two", got)
	}
	ed.setLine("/")
	_, _, _ = ed.handleKey("down")
	if got := string(ed.buf); got != "/" {
		t.Fatalf("slash Down after prompt browsing = %q, want slash preserved", got)
	}
	_, _, _ = ed.handleKey("up")
	if got := string(ed.buf); got != "/help keys" {
		t.Fatalf("slash Up after prompt browsing = %q, want /help keys", got)
	}
	_, _, _ = ed.handleKey("down")
	if got := string(ed.buf); got != "/" {
		t.Fatalf("slash Down draft = %q, want slash", got)
	}
}

// EOF: "split_history_test.go"
