// File: "clipboard_backend_test.go"

package tui

import (
	"context"
	"testing"
)

func TestClipboardDesktopFallback(t *testing.T) {
	for _, key := range []string{"DISPLAY", "WAYLAND_DISPLAY"} {
		p := clipPlatformWith("linux", map[string]string{key: ":77", "TERM": "xterm-256color"}, t.TempDir(), &clipStub{})
		res, text, err := clipCopyResult(t, p, "desktop")
		if err != nil || res.Native || !res.OSC52 || text != "desktop" {
			t.Errorf("%s: %+v, %v", key, res, err)
		}
	}
}

type testNativeClipboard struct{ text string }

func (b *testNativeClipboard) Write(_ context.Context, text string) bool { b.text = text; return true }
func (b *testNativeClipboard) Read(context.Context) (string, bool)       { return b.text, true }
func (b *testNativeClipboard) Image(context.Context) *clipboardImage {
	return &clipboardImage{Mime: "image/png", Data: []byte("image")}
}

func TestClipboardNativeFirst(t *testing.T) {
	stub := &clipStub{}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":77"}, t.TempDir(), stub)
	p.native = &testNativeClipboard{}
	res, emitted, err := clipCopyResult(t, p, "Привет")
	if err != nil || !res.Native || emitted != "" {
		t.Fatalf("copy: %+v %v", res, err)
	}
	if got, ok := readClipboardText(t.Context(), p); !ok || got != "Привет" {
		t.Fatal("native text lost")
	}
	if img := readClipboardImage(t.Context(), p); img == nil || string(img.Data) != "image" {
		t.Fatal("native image lost")
	}
	if len(stub.argv()) != 0 {
		t.Fatal("unexpected external utility")
	}
}

// EOF: "clipboard_backend_test.go"
