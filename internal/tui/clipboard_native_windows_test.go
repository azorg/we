// File: "clipboard_native_windows_test.go"

package tui

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestWindowsClipboardText(t *testing.T) {
	const text = "Hello, 世界 🌍\r\n"
	h := winClipboardTextBlock(text)
	if h == 0 {
		t.Fatal("could not allocate clipboard text")
	}
	defer winClipFree.Call(h)
	if got, ok := winClipboardDecode(winClipboardBytes(h, 256)); !ok || got != text {
		t.Fatalf("round trip: %q, %v", got, ok)
	}
	if winClipboardBytes(h, 1) != nil {
		t.Fatal("read oversized clipboard block")
	}
	if h := winClipboardTextBlock("a\x00b"); h != 0 {
		winClipFree.Call(h)
		t.Fatal("accepted embedded NUL")
	}
}

func TestWindowsClipboardDecode(t *testing.T) {
	for _, data := range [][]byte{nil, {0}, {'a', 0}, bytes.Repeat([]byte{0, 8}, maxClipboardBytes/3+1)} {
		if _, ok := winClipboardDecode(data); ok {
			t.Fatal("accepted unterminated text")
		}
	}
	if got, ok := winClipboardDecode([]byte{'a', 0, 0, 0, 'b', 0}); !ok || got != "a" {
		t.Fatal("failed to stop at terminator")
	}
	if _, ok := winClipboardDecode([]byte(strings.Repeat("\x00\x08", maxClipboardBytes/3+1) + "\x00\x00")); ok {
		t.Fatal("accepted oversized UTF-8 output")
	}
}

func TestWindowsClipboardPNG(t *testing.T) {
	if winClipboardPNG([]byte("not PNG")) != nil {
		t.Fatal("accepted invalid PNG signature")
	}
	data := []byte("\x89PNG\r\n\x1a\npayload")
	if img := winClipboardPNG(data); img == nil || img.Mime != "image/png" || !bytes.Equal(img.Data, data) {
		t.Fatal("lost PNG data or MIME type")
	}
}

func TestWindowsClipboardCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	b := nativeClipboard(clipboardPlatform{GOOS: "windows"})
	if b.Write(ctx, "test") || b.Image(ctx) != nil {
		t.Fatal("canceled clipboard operation succeeded")
	}
	if _, ok := b.Read(ctx); ok {
		t.Fatal("canceled clipboard read succeeded")
	}
}

// Run only on a disposable desktop: this replaces the clipboard contents.
func TestWindowsClipboardIsolatedRoundTrip(t *testing.T) {
	if os.Getenv("WE_TEST_ISOLATED_CLIPBOARD") != "1" {
		t.Skip("requires an isolated desktop")
	}
	b := nativeClipboard(clipboardPlatform{GOOS: "windows"})
	const value = "we: привет 🌍"
	if !b.Write(t.Context(), value) {
		t.Fatal("WinAPI clipboard write failed")
	}
	if got, ok := b.Read(t.Context()); !ok || got != value {
		t.Fatal("WinAPI clipboard round trip failed")
	}
}

// EOF: "clipboard_native_windows_test.go"
