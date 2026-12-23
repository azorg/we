// File: "clipboard_x11_linux_test.go"

package tui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestX11LocalOnly(t *testing.T) {
	for _, display := range []string{"", "localhost:10.0", "tcp/host:1", ":-1", ":1/2", ":3.", ":1.2.3", ":99999999999"} {
		if x11Clipboard(clipPlatform("linux", map[string]string{"DISPLAY": display}, "")) != nil {
			t.Errorf("accepted %q", display)
		}
	}
	b := x11Clipboard(clipPlatform("linux", map[string]string{"DISPLAY": "unix:61732.0"}, ""))
	if b == nil {
		t.Fatal("local display rejected")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := b.Read(ctx); ok || b.Image(ctx) != nil || b.Write(ctx, "test") || b.Write(t.Context(), strings.Repeat("a", maxClipboardBytes+1)) {
		t.Fatal("cancelled or oversized operation succeeded")
	}
}

func x11TestAuth(host, number string, cookie []byte) []byte {
	b := []byte{1, 0}
	for _, field := range [][]byte{[]byte(host), []byte(number), []byte("MIT-MAGIC-COOKIE-1"), cookie} {
		b = binary.BigEndian.AppendUint16(b, uint16(len(field)))
		b = append(b, field...)
	}
	return b
}

func TestX11Authority(t *testing.T) {
	cookie := make([]byte, 16)
	rand.Read(cookie)
	b := x11TestAuth("host", "23", cookie)
	for i := 0; i < len(b); i++ {
		if x11Cookie(b[:i], "host", "23") != nil {
			t.Fatal("accepted truncated entry")
		}
	}
	if x11Cookie(b, "other", "23") != nil || x11Cookie(b, "host", "2") != nil || x11Cookie(x11TestAuth("host", "23", cookie[:15]), "host", "23") != nil {
		t.Fatal("accepted mismatched entry")
	}
	if !bytes.Equal(x11Cookie(append(x11TestAuth("host", "2", cookie), b...), "host", "23"), cookie) {
		t.Fatal("missing cookie")
	}
}

func TestX11RejectMalformedProperty(t *testing.T) {
	const target = 42
	for _, reply := range [][]byte{
		x11Words(1|8<<8, 0xffffffff, target, 0, 0xffffffff, 0, 0, 0),
		x11Words(1|8<<8, 1, target, 1, 4, 0, 0, 0),
		x11Words(1|32<<8, 1, target, 0, 1, 0, 0, 0),
		x11Words(1|32<<8, 1, 43, 0, 1, 0, 0, 0, 1025),
	} {
		client, server := net.Pipe()
		_ = client.SetDeadline(time.Now().Add(time.Second))
		x := x11Client{Conn: client, window: 10, incr: 43}
		go func() {
			defer func() { _ = server.Close() }()
			_, _ = io.CopyN(io.Discard, server, 24)
			_, _ = server.Write(x11Words(31, 0, 10, x11Primary, target, target, 0, 0))
			_, _ = io.CopyN(io.Discard, server, 24)
			_, _ = server.Write(reply)
		}()
		_, ok := x.convert(x11Primary, target, 1024)
		_ = client.Close()
		if ok {
			t.Fatal("accepted invalid property")
		}
	}
}

// Never inherit DISPLAY. Wait for our own server to report its display number.
func TestX11Xvfb(t *testing.T) {
	path, err := exec.LookPath("Xvfb")
	if err != nil {
		t.Skip("Xvfb not installed")
	}
	n := fmt.Sprint(10000 + os.Getpid()%50000)
	host, _ := os.Hostname()
	cookie := make([]byte, 16)
	rand.Read(cookie)
	auth := filepath.Join(t.TempDir(), "auth")
	if err := os.WriteFile(auth, x11TestAuth(host, n, cookie), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, ":"+n, "-nolisten", "tcp", "-noreset", "-auth", auth, "-displayfd", "1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	ready := make([]byte, len(n)+1)
	if _, err := io.ReadFull(out, ready); err != nil || string(ready) != n+"\n" {
		t.Fatal("Xvfb not ready")
	}
	p := clipPlatform("linux", map[string]string{"DISPLAY": ":" + n, "XAUTHORITY": auth}, "")
	b := x11Clipboard(p)
	if _, ok := b.Read(ctx); ok || b.Image(ctx) != nil {
		t.Fatal("unexpected selection")
	}
	t.Run("session-no-utilities", func(t *testing.T) {
		clipboardEnvIsolate(t)
		t.Setenv("PATH", t.TempDir())
		t.Setenv("DISPLAY", ":"+n)
		t.Setenv("XAUTHORITY", auth)
		s, out := clipboardTestSession(t)
		s.rawMode = true
		s.lastResp = "native ✓"
		if msg := s.handleCopy(); msg != "copied last assistant message" || strings.Contains(out.String(), "\x1b]52;") {
			t.Fatalf("copy failed: %s", msg)
		}
		if got := readClipboardPaste(ctx, s.clipboardEnv()); got.Kind != clipboardPasteText || got.Text != s.lastResp {
			t.Fatal("native paste failed")
		}
	})
	if !b.Write(ctx, "café") {
		t.Fatal("cannot write Latin-1 sample")
	}
	x, stop := b.(x11Backend).connect(ctx)
	if x == nil {
		t.Fatal("cannot connect")
	}
	if _, ok := x.convert(x11Primary, x.incr, 1024); ok {
		t.Fatal("unsupported target accepted")
	}
	if !x.send(22, 0, x11Words(0, x.clipboard, 0)) || x.owner(x.clipboard) != 0 {
		t.Fatal("cannot clear CLIPBOARD")
	}
	if got, ok := b.Read(ctx); !ok || got != "café" {
		t.Fatal("PRIMARY fallback failed")
	}
	data, ok := x.convert(x11Primary, x11String, maxClipboardBytes)
	stop()
	_ = x.Close()
	if !ok || string(data) != "café" {
		t.Fatal("STRING conversion failed")
	}
	large := strings.Repeat("Go привет!", 50000)
	for _, s := range []string{"", "αβγ", large} {
		if !b.Write(ctx, s) {
			t.Fatal("cannot take selection")
		}
		if got, ok := b.Read(ctx); !ok || got != s {
			t.Fatalf("text mismatch: got %d, want %d", len(got), len(s))
		}
	}
	t.Run("xclip", func(t *testing.T) {
		path, err := exec.LookPath("xclip")
		if err != nil {
			t.Skip("xclip not installed")
		}
		clip := func(args ...string) *exec.Cmd {
			c := exec.CommandContext(ctx, path, args...)
			c.Env = []string{"DISPLAY=:" + n, "XAUTHORITY=" + auth}
			return c
		}
		for _, sel := range []string{"clipboard", "primary"} {
			got, err := clip("-selection", sel, "-out").Output()
			if err != nil || string(got) != large {
				t.Fatalf("%s: %d bytes, %v", sel, len(got), err)
			}
		}
		data := bytes.Repeat([]byte{0, 1, 255}, 300000)
		owner := clip("-selection", "clipboard", "-quiet", "-in", "-t", "image/png")
		owner.Stdin = bytes.NewReader(data)
		if err := owner.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = owner.Process.Kill(); _ = owner.Wait() }()
		for range 50 {
			if img := b.Image(ctx); img != nil {
				if img.Mime != "image/png" || !bytes.Equal(img.Data, data) {
					t.Fatal("image mismatch")
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("image unavailable")
	})
}

// EOF: "clipboard_x11_linux_test.go"
