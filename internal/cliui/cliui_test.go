// File: "cliui_test.go"

package cliui

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestReadLinePromptTrimAndEOF(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("first\r\nsecond\nlast"))
	var out bytes.Buffer
	line, err := ReadLine(r, "> ", &out)
	if err != nil || line != "first" || out.String() != "> " {
		t.Fatalf("ReadLine first = %q err=%v out=%q", line, err, out.String())
	}
	line, err = ReadLine(r, "", &out)
	if err != nil || line != "second" {
		t.Fatalf("ReadLine second = %q err=%v", line, err)
	}
	line, err = ReadLine(r, "", &out)
	if err != nil || line != "last" {
		t.Fatalf("ReadLine last = %q err=%v", line, err)
	}
	if _, err := ReadLine(r, "", &out); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadLine EOF err=%v", err)
	}
}

func TestReadSecretNonTTYFallback(t *testing.T) {
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pr.Close() }()
	if _, err := pw.WriteString("secret-value\n"); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	var out bytes.Buffer
	got, err := ReadSecret(pr, &out, "key: ")
	if err != nil || got != "secret-value" {
		t.Fatalf("ReadSecret = %q err=%v", got, err)
	}
	if out.String() != "key: " {
		t.Fatalf("ReadSecret prompt = %q", out.String())
	}
}

// failingPromptWriter returns an error from every write.
type failingPromptWriter struct{}

// Write implements io.Writer and always fails.
func (failingPromptWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// TestReadSecretReturnsPromptWriteError is the TD-023 regression for D-022:
// a prompt that cannot be written is reported instead of being swallowed.
func TestReadSecretReturnsPromptWriteError(t *testing.T) {
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pr.Close() }()
	if _, err := pw.WriteString("secret-value\n"); err != nil {
		t.Fatal(err)
	}
	if err := pw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSecret(pr, failingPromptWriter{}, "key: "); err == nil {
		t.Fatal("ReadSecret swallowed the prompt write error")
	}
}

func TestHistoryNavigationAndLimit(t *testing.T) {
	h := NewHistory(2)
	h.Add("")
	h.Add("one")
	h.Add("one")
	h.Add("two")
	h.Add("three")
	if got := h.Entries(); !reflect.DeepEqual(got, []string{"two", "three"}) {
		t.Fatalf("History entries = %v", got)
	}
	got, ok := h.Prev("draft")
	if !ok || got != "three" {
		t.Fatalf("Prev 1 = %q ok=%v", got, ok)
	}
	got, ok = h.Prev("ignored")
	if !ok || got != "two" {
		t.Fatalf("Prev 2 = %q ok=%v", got, ok)
	}
	if got, ok = h.Prev("ignored"); ok || got != "two" {
		t.Fatalf("Prev at oldest = %q ok=%v", got, ok)
	}
	got, ok = h.Next()
	if !ok || got != "three" {
		t.Fatalf("Next = %q ok=%v", got, ok)
	}
	got, ok = h.Next()
	if !ok || got != "draft" {
		t.Fatalf("Next to draft = %q ok=%v", got, ok)
	}
	if got, ok = h.Next(); ok {
		t.Fatalf("Next after reset = %q ok=%v", got, ok)
	}
}

func TestTerminalFallbackOnRegularFile(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "cliui-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if IsTerminal(f) {
		t.Errorf("regular file reported as terminal")
	}
	if w, h := TermSize(f); w != 80 || h != 24 {
		t.Errorf("TermSize fallback = %dx%d, want 80x24", w, h)
	}
}

// EOF: "cliui_test.go"
