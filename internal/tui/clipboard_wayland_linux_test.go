// File: "clipboard_wayland_linux_test.go"

package tui

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func wlTestServer(t *testing.T, manager string, serve func(*wlClient)) clipboardBackend {
	t.Helper()
	dir, err := os.MkdirTemp("", "wl-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "wayland-1")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { _ = l.Close(); <-done })
	go func() {
		defer close(done)
		c, err := l.AcceptUnix()
		if err != nil {
			return
		}
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		w := &wlClient{UnixConn: c}
		defer w.close()
		if !wlExpect(t, w, 1, 1) || !wlExpect(t, w, 1, 0) {
			return
		}
		for i, name := range []string{"wl_seat", manager} {
			body := append(wlWords(uint32(i+10)), wlString(name)...)
			w.send(2, 0, append(body, wlWords(1)...), nil)
		}
		w.send(3, 0, wlWords(0), nil)
		serve(w)
	}()
	return waylandClipboard(clipboardPlatform{GOOS: "linux", Getenv: func(k string) string {
		return map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_RUNTIME_DIR": dir}[k]
	}})
}

func wlExpect(t *testing.T, w *wlClient, id, op uint32) bool {
	t.Helper()
	got, code, _, ok := w.event()
	if !ok || got != id || code != op {
		t.Errorf("request %d:%d, want %d:%d", got, code, id, op)
		return false
	}
	return true
}

func wlDeviceRequests(t *testing.T, w *wlClient) bool {
	if !wlExpect(t, w, 2, 0) {
		return false
	}
	if !wlExpect(t, w, 2, 0) {
		return false
	}
	return wlExpect(t, w, 5, 1)
}

func TestWaylandClipboardReceive(t *testing.T) {
	for _, tc := range []struct {
		name, manager, mime, data string
		image                     bool
	}{
		{"text", "zwlr_data_control_manager_v1", "text/plain;charset=utf-8", "hello λ\n", false},
		{"image", "ext_data_control_manager_v1", "image/png", "\x89PNG\x00", true},
		{"oversize", "zwlr_data_control_manager_v1", "text/plain", strings.Repeat("x", maxClipboardBytes+1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := wlTestServer(t, tc.manager, func(w *wlClient) {
				if !wlDeviceRequests(t, w) {
					return
				}
				display, request, callback, valid := w.event()
				if !valid || display != 1 || request != 0 || !bytes.Equal(callback, wlWords(7)) {
					t.Error("expected sync with next client ID 7")
					return
				}
				const offer = 0xff000001
				w.send(6, 0, wlWords(offer), nil)
				w.send(offer, 0, wlString("image/jpeg"), nil)
				w.send(offer, 0, wlString(tc.mime), nil)
				w.send(6, 1, wlWords(offer), nil)
				w.send(7, 0, wlWords(0), nil)
				id, op, body, ok := w.event()
				mime, _ := wlParseString(body)
				if !ok || id != offer || op != 0 || mime != tc.mime || len(w.fds) != 1 {
					t.Errorf("bad receive: %d:%d %q", id, op, mime)
					return
				}
				f := os.NewFile(uintptr(w.fds[0]), "transfer")
				w.fds = nil
				defer func() { _ = f.Close() }()
				if _, err := io.WriteString(f, tc.data); err != nil {
					t.Error(err)
				}
			})
			if tc.image {
				img := b.Image(t.Context())
				if img == nil || img.Mime != tc.mime || string(img.Data) != tc.data {
					t.Fatalf("image: %v", img)
				}
				return
			}
			text, ok := b.Read(t.Context())
			if len(tc.data) > maxClipboardBytes {
				if ok || text != "" {
					t.Fatal("accepted oversized text")
				}
			} else if !ok || text != tc.data {
				t.Fatal("text mismatch")
			}
		})
	}
}

func TestWaylandClipboardOwner(t *testing.T) {
	ready := make(chan struct{})
	done := make(chan struct{})
	b := wlTestServer(t, "ext_data_control_manager_v1", func(w *wlClient) {
		defer close(done)
		if !wlDeviceRequests(t, w) || !wlExpect(t, w, 5, 0) {
			return
		}
		for {
			id, op, _, ok := w.event()
			if !ok || op != 0 {
				t.Error("expected offer or selection")
				return
			}
			if id == 6 {
				break
			}
			if id != 7 {
				t.Error("bad source")
				return
			}
		}
		if !wlExpect(t, w, 1, 0) {
			return
		}
		w.send(8, 0, wlWords(0), nil)
		<-ready
		r, f, err := os.Pipe()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = r.Close() }()
		_ = r.SetReadDeadline(time.Now().Add(time.Second))
		w.send(7, 0, wlString("text/plain"), syscall.UnixRights(int(f.Fd())))
		_ = f.Close()
		data, err := io.ReadAll(r)
		if err != nil || string(data) != "copied" {
			t.Errorf("send: %q %v", data, err)
		}
		w.send(7, 1, nil, nil)
		var buf [1]byte
		if _, err := w.Read(buf[:]); err != io.EOF {
			t.Errorf("owner did not disconnect: %v", err)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	ok := b.Write(ctx, "copied")
	cancel()
	close(ready)
	if !ok {
		t.Fatal("write failed")
	}
	<-done
}

func TestWaylandClipboardUnavailable(t *testing.T) {
	if waylandClipboard(clipboardPlatform{}) != nil {
		t.Fatal("missing display")
	}
	b := wlTestServer(t, "wl_data_device_manager", func(w *wlClient) {})
	if _, ok := b.Read(t.Context()); ok {
		t.Fatal("unsupported manager")
	}
}

func TestWaylandClipboardCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b := wlTestServer(t, wlExt, func(w *wlClient) {
		if !wlDeviceRequests(t, w) || !wlExpect(t, w, 1, 0) {
			return
		}
		cancel()
		var buf [1]byte
		if _, err := w.Read(buf[:]); err != io.EOF {
			t.Errorf("cancel did not disconnect: %v", err)
		}
	})
	if _, ok := b.Read(ctx); ok {
		t.Error("cancelled read succeeded")
	}
	if b.Write(t.Context(), strings.Repeat("x", maxClipboardBytes+1)) {
		t.Error("oversized write succeeded")
	}
}

func TestWaylandClipboardStalledTransfer(t *testing.T) {
	r, f, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	fd, err := syscall.Dup(int(f.Fd()))
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	// No reader drains the pipe until the writer's deadline expires.
	done := make(chan struct{})
	go func() {
		defer close(done)
		wlTransfer(fd, wlString("text/plain"), strings.Repeat("x", maxClipboardBytes), time.Now().Add(50*time.Millisecond))
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("blocked clipboard writer")
	}
	if err := r.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := io.Copy(io.Discard, r); err != nil || n == 0 {
		t.Fatalf("expected data followed by EOF: %d bytes, %v", n, err)
	}
}

// EOF: "clipboard_wayland_linux_test.go"
