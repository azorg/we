// File: "clipboard_wayland_linux.go"

package tui

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type wlClipboard string

func waylandClipboard(p clipboardPlatform) clipboardBackend {
	name := p.env("WAYLAND_DISPLAY")
	if name == "" {
		if p.env("XDG_SESSION_TYPE") != "wayland" {
			return nil
		}
		name = "wayland-0"
	}
	if !filepath.IsAbs(name) {
		dir := p.env("XDG_RUNTIME_DIR")
		if !filepath.IsAbs(dir) || filepath.Base(name) != name || name == "." || name == ".." {
			return nil
		}
		name = filepath.Join(dir, name)
	}
	return wlClipboard(name)
}

// Each operation gets a fresh display connection, so client IDs never need
// recycling. Both ext and wlr data-control have the same v1 wire layout.
const (
	wlDisplay = 1 + iota
	wlRegistry
	wlRegistryDone
	wlSeat
	wlManager
	wlDevice
	wlSource
	wlWriteDone
)

// Without a source, the read callback must take the next consecutive ID.
const wlReadDone = wlSource

const (
	wlExt = "ext_data_control_manager_v1"
	wlWlr = "zwlr_data_control_manager_v1"
)

var wlTextTypes = []string{"text/plain;charset=utf-8", "text/plain", "UTF8_STRING", "TEXT", "STRING"}

type wlClient struct {
	*net.UnixConn
	fds []int
}

func (w *wlClient) close() {
	_ = w.Close()
	for _, fd := range w.fds {
		_ = syscall.Close(fd)
	}
}

func wlWords(words ...uint32) []byte {
	b := make([]byte, 0, len(words)*4)
	for _, v := range words {
		b = binary.NativeEndian.AppendUint32(b, v)
	}
	return b
}

func wlString(s string) []byte {
	b := make([]byte, 4+((len(s)+4)&^3))
	// #nosec G115 -- clipboard payload length is bounded by the clipboard limit (uint32)
	binary.NativeEndian.PutUint32(b, uint32(len(s)+1))
	copy(b[4:], s)
	return b
}

func wlParseString(b []byte) (string, bool) {
	if len(b) < 4 {
		return "", false
	}
	n := binary.NativeEndian.Uint32(b)
	// #nosec G115 -- clipboard payload length is bounded by the clipboard limit (uint32)
	if n == 0 || n > uint32(len(b)-4) || b[3+n] != 0 || bytes.IndexByte(b[4:3+n], 0) >= 0 {
		return "", false
	}
	return string(b[4 : 3+n]), true
}

func (w *wlClient) send(id, op uint32, body, rights []byte) bool {
	size := len(body) + 8
	if size > 65535 {
		return false
	}
	msg := append(wlWords(id, uint32(size)<<16|op), body...)
	n, oob, err := w.WriteMsgUnix(msg, rights, nil)
	return err == nil && n == size && oob == len(rights)
}

// SCM_RIGHTS descriptors form a separate FIFO: they can arrive on any
// byte of the stream, including a preceding event or a split header.
func (w *wlClient) readFull(b []byte) bool {
	var control [256]byte
	for len(b) > 0 {
		n, oob, flags, _, err := w.ReadMsgUnix(b, control[:])
		if oob > 0 {
			msgs, e := syscall.ParseSocketControlMessage(control[:oob])
			if e != nil {
				return false
			}
			for i := range msgs {
				fds, e := syscall.ParseUnixRights(&msgs[i])
				if e == nil {
					w.fds = append(w.fds, fds...)
				}
			}
		}
		if err != nil || n == 0 || flags&syscall.MSG_CTRUNC != 0 || len(w.fds) > 64 {
			return false
		}
		b = b[n:]
	}
	return true
}

func (w *wlClient) event() (uint32, uint32, []byte, bool) {
	var h [8]byte
	if !w.readFull(h[:]) {
		return 0, 0, nil, false
	}
	id, word := binary.NativeEndian.Uint32(h[:]), binary.NativeEndian.Uint32(h[4:])
	size := word >> 16
	if size < 8 || size%4 != 0 {
		return 0, 0, nil, false
	}
	b := make([]byte, size-8)
	return id, word & 65535, b, w.readFull(b)
}

func (w *wlClient) sync(callback uint32, handle func(uint32, uint32, []byte) bool) bool {
	if !w.send(wlDisplay, 0, wlWords(callback), nil) {
		return false
	}
	for budget := 1 << 20; budget > 0; {
		id, op, b, ok := w.event()
		if !ok || id == 0 || id == wlDisplay && op == 0 {
			return false
		}
		if id == callback {
			return op == 0 && len(b) == 4
		}
		if !handle(id, op, b) {
			return false
		}
		budget -= 8 + len(b)
	}
	return false
}

func (w *wlClient) setup() bool {
	if !w.send(wlDisplay, 1, wlWords(wlRegistry), nil) {
		return false
	}
	var seat, manager uint32
	var iface string
	ok := w.sync(wlRegistryDone, func(id, op uint32, b []byte) bool {
		if id != wlRegistry || op != 0 {
			return true
		}
		if len(b) < 12 {
			return false
		}
		name := binary.NativeEndian.Uint32(b)
		kind, ok := wlParseString(b[4 : len(b)-4])
		if !ok {
			return false
		}
		switch kind {
		case "wl_seat":
			if seat == 0 {
				seat = name
			}
		case wlExt, wlWlr:
			if iface == "" || kind == wlExt {
				manager, iface = name, kind
			}
		}
		return true
	})
	bind := func(name uint32, kind string, id uint32) bool {
		b := append(wlWords(name), wlString(kind)...)
		return w.send(wlRegistry, 0, append(b, wlWords(1, id)...), nil)
	}
	return ok && seat != 0 && manager != 0 &&
		bind(seat, "wl_seat", wlSeat) && bind(manager, iface, wlManager) &&
		w.send(wlManager, 1, wlWords(wlDevice, wlSeat), nil)
}

func (c wlClipboard) connect(ctx context.Context) (*wlClient, func() bool) {
	conn, err := new(net.Dialer).DialContext(ctx, "unix", string(c))
	if err != nil {
		return nil, nil
	}
	w := &wlClient{UnixConn: conn.(*net.UnixConn)}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil || !clipboardTrustedPeer(w.UnixConn) || !w.setup() {
		stop()
		w.close()
		return nil, nil
	}
	return w, stop
}

func (c wlClipboard) Read(ctx context.Context) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, clipboardTextTimeout)
	defer cancel()
	b, mime := c.receive(ctx, false)
	return string(b), mime != ""
}

func (c wlClipboard) Image(ctx context.Context) *clipboardImage {
	ctx, cancel := context.WithTimeout(ctx, clipboardImageTimeout)
	defer cancel()
	b, mime := c.receive(ctx, true)
	if len(b) == 0 {
		return nil
	}
	return &clipboardImage{Data: b, Mime: baseClipboardMime(mime)}
}

func wlMime(types []string, image bool) string {
	if image {
		mime := preferredClipboardImageMime(types)
		if isSupportedClipboardImageMime(mime) {
			return mime
		}
		return ""
	}
	for _, want := range wlTextTypes {
		for _, mime := range types {
			if strings.EqualFold(want, mime) {
				return mime
			}
		}
	}
	for _, mime := range types {
		if baseClipboardMime(mime) == "text/plain" {
			return mime
		}
	}
	return ""
}

func (c wlClipboard) receive(ctx context.Context, image bool) ([]byte, string) {
	w, stop := c.connect(ctx)
	if w == nil {
		return nil, ""
	}
	defer stop()
	defer w.close()
	// A data_offer and its MIME events immediately precede selection or
	// primary_selection. Only the former is the regular clipboard.
	var pending, selection uint32
	var types []string
	var mime string
	ok := w.sync(wlReadDone, func(id, op uint32, b []byte) bool {
		switch id {
		case wlDevice:
			if len(b) != 4 {
				return false
			}
			offer := binary.NativeEndian.Uint32(b)
			switch op {
			case 0:
				pending, types = offer, nil
			case 1:
				selection, mime = offer, ""
				if offer != 0 && offer == pending {
					mime = wlMime(types, image)
				}
			case 3:
			default:
				return false
			}
		case pending:
			s, ok := wlParseString(b)
			if !ok || len(types) >= 512 {
				return false
			}
			types = append(types, s)
		}
		return true
	})
	if !ok || mime == "" {
		return nil, ""
	}
	r, f, err := os.Pipe()
	if err != nil {
		return nil, ""
	}
	defer func() { _ = r.Close() }()
	deadline, _ := ctx.Deadline()
	ok = w.send(selection, 0, wlString(mime), syscall.UnixRights(int(f.Fd())))
	_ = f.Close()
	if !ok || r.SetReadDeadline(deadline) != nil {
		return nil, ""
	}
	interrupt := context.AfterFunc(ctx, func() { _ = r.Close() })
	defer interrupt()
	limit := maxClipboardBytes
	if image {
		limit = maxClipboardImageBytes
	}
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil || ctx.Err() != nil || !image && len(data) > limit {
		return nil, ""
	}
	// Preserve the extra image byte for readClipboardPaste's size notice.
	return data, mime
}

func (c wlClipboard) Write(ctx context.Context, text string) bool {
	if len(text) > maxClipboardBytes {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, clipboardWriteTimeout)
	defer cancel()
	w, stop := c.connect(ctx)
	if w == nil {
		return false
	}
	defer stop()
	ok := w.send(wlManager, 0, wlWords(wlSource), nil)
	for _, mime := range wlTextTypes {
		ok = ok && w.send(wlSource, 0, wlString(mime), nil)
	}
	deadline, _ := ctx.Deadline()
	handle := func(id, op uint32, b []byte) bool {
		return w.ownerEvent(id, op, b, text, deadline)
	}
	if !ok || !w.send(wlDevice, 0, wlWords(wlSource), nil) ||
		!w.sync(wlWriteDone, handle) || !stop() || ctx.Err() != nil || w.SetDeadline(time.Time{}) != nil {
		w.close()
		return false
	}
	// Ownership outlives the copy action. Replacement cancels the source;
	// device removal, display errors and disconnects also end the loop.
	go func() {
		defer guardPanic()
		defer w.close()
		for {
			id, op, b, ok := w.event()
			if !ok || !w.ownerEvent(id, op, b, text, time.Now().Add(clipboardWriteTimeout)) {
				return
			}
		}
	}()
	return true
}

func (w *wlClient) ownerEvent(id, op uint32, b []byte, text string, deadline time.Time) bool {
	switch id {
	case wlDisplay:
		return op != 0
	case wlDevice:
		if op == 2 || len(b) != 4 {
			return false
		}
		if op == 1 || op == 3 {
			if offer := binary.NativeEndian.Uint32(b); offer != 0 {
				if w.SetWriteDeadline(deadline) != nil {
					return false
				}
				return w.send(offer, 1, nil, nil)
			}
		}
	case wlSource:
		if op != 0 || len(w.fds) == 0 {
			return false
		}
		fd := w.fds[0]
		w.fds = w.fds[1:]
		wlTransfer(fd, b, text, deadline)
	}
	return true
}

func wlTransfer(fd int, b []byte, text string, deadline time.Time) {
	if syscall.SetNonblock(fd, true) != nil {
		_ = syscall.Close(fd)
		return
	}
	f := os.NewFile(uintptr(fd), "wayland-clipboard")
	defer func() { _ = f.Close() }()
	mime, ok := wlParseString(b)
	if !ok || wlMime([]string{mime}, false) == "" {
		return
	}
	if f.SetWriteDeadline(deadline) == nil {
		if _, err := f.WriteString(text); err != nil {
			return // The requestor may close its pipe before the transfer finishes.
		}
	}
}

// EOF: "clipboard_wayland_linux.go"
