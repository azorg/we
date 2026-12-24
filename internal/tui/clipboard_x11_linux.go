// File: "clipboard_x11_linux.go"

package tui

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

type x11Backend struct {
	number, auth string
	screen       int
}

func x11Clipboard(p clipboardPlatform) clipboardBackend {
	display := strings.TrimPrefix(p.env("DISPLAY"), "unix")
	if !strings.HasPrefix(display, ":") {
		return nil
	}
	n, s, hasScreen := strings.Cut(display[1:], ".")
	num, err := strconv.ParseUint(n, 10, 16)
	if err != nil {
		return nil
	}
	var screen uint64
	if hasScreen {
		screen, err = strconv.ParseUint(s, 10, 8)
		if err != nil {
			return nil
		}
	}
	auth := p.env("XAUTHORITY")
	if auth == "" && filepath.IsAbs(p.env("HOME")) {
		auth = filepath.Join(p.env("HOME"), ".Xauthority")
	}
	return x11Backend{strconv.Itoa(int(num)), auth, int(screen)}
}

const x11AuthName = "MIT-MAGIC-COOKIE-1"

func x11Cookie(b []byte, host, number string) []byte {
	for len(b) >= 2 {
		family := binary.BigEndian.Uint16(b)
		b = b[2:]
		var fields [4][]byte
		for i := range fields {
			if len(b) < 2 {
				return nil
			}
			n := int(binary.BigEndian.Uint16(b))
			b = b[2:]
			if n > len(b) {
				return nil
			}
			fields[i], b = b[:n], b[n:]
		}
		local := family == 256 && string(fields[0]) == host || family == 65535
		if local && (len(fields[1]) == 0 || string(fields[1]) == number) &&
			string(fields[2]) == x11AuthName && len(fields[3]) == 16 {
			return fields[3]
		}
	}
	return nil
}

func (b x11Backend) cookie() []byte {
	if !filepath.IsAbs(b.auth) {
		return nil
	}
	f, err := os.OpenFile(b.auth, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil
	}
	host, err := os.Hostname()
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return nil
	}
	defer clear(data)
	return bytes.Clone(x11Cookie(data, host, b.number))
}

// Verify local display ownership before exchanging credentials or clipboard data.
func clipboardTrustedPeer(c *net.UnixConn) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	trusted := false
	err = raw.Control(func(fd uintptr) {
		u, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		// #nosec G115 -- effective UID fits in the X11 uint32 UID
		trusted = e == nil && (u.Uid == 0 || u.Uid == uint32(os.Geteuid()))
	})
	return err == nil && trusted
}

var x11LE = binary.LittleEndian

const (
	x11Primary        = 1
	x11Atom           = 4
	x11String         = 31
	x11PropertyChange = 1 << 22
)

type x11Client struct {
	net.Conn
	window, clipboard, utf8, targets, incr uint32
	chunk                                  int
}

func x11Words(words ...uint32) []byte {
	b := make([]byte, 0, len(words)*4)
	for _, v := range words {
		b = x11LE.AppendUint32(b, v)
	}
	return b
}

// Core protocol requests use four-byte units, including the header.
func (x *x11Client) send(op, arg byte, body []byte) bool {
	size := (len(body) + 7) &^ 3
	if size > 65535*4 {
		return false
	}
	b := make([]byte, size)
	b[0], b[1] = op, arg
	// #nosec G115 -- X11 property size is bounded by the clipboard limit
	x11LE.PutUint16(b[2:], uint16(size/4))
	copy(b[4:], body)
	_, err := x.Write(b)
	return err == nil
}

func (x *x11Client) packet() []byte {
	b := make([]byte, 32)
	if _, err := io.ReadFull(x, b); err != nil {
		return nil
	}
	return b
}

func (x *x11Client) reply() []byte {
	for {
		b := x.packet()
		if b == nil {
			return nil
		}
		switch b[0] & 127 {
		case 1:
			return b
		case 28:
			continue
		default:
			return nil
		}
	}
}

func (x *x11Client) intern(name string) uint32 {
	// #nosec G115 -- X11 window/atom name length is bounded
	if !x.send(16, 0, append(x11Words(uint32(len(name))), name...)) {
		return 0
	}
	if b := x.reply(); b != nil {
		return x11LE.Uint32(b[8:])
	}
	return 0
}

func (b x11Backend) connect(ctx context.Context) (*x11Client, func() bool) {
	if ctx.Err() != nil {
		return nil, nil
	}
	path := filepath.Join("/tmp", ".X11-unix", "X"+b.number)
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", "@"+path)
	if err != nil {
		c, err = d.DialContext(ctx, "unix", path)
	}
	if err != nil {
		return nil, nil
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	deadline, _ := ctx.Deadline()
	x := &x11Client{Conn: c}
	if c.SetDeadline(deadline) != nil || !clipboardTrustedPeer(c.(*net.UnixConn)) || !x.setup(b) {
		stop()
		_ = c.Close()
		return nil, nil
	}
	return x, stop
}

func (x *x11Client) setup(b x11Backend) bool {
	hello := x11Words('l'|11<<16, 0, 0)
	if cookie := b.cookie(); cookie != nil {
		// #nosec G115 -- X11 auth name/cookie length is bounded to 255 bytes
		hello[6], hello[8] = byte(len(x11AuthName)), byte(len(cookie))
		hello = append(hello, x11AuthName...)
		hello = append(hello, 0, 0) // Pad the 18-byte authorization name.
		hello = append(hello, cookie...)
		clear(cookie)
	}
	_, err := x.Write(hello)
	clear(hello)
	if err != nil {
		return false
	}
	var h [8]byte
	if _, err := io.ReadFull(x, h[:]); err != nil || h[0] != 1 {
		return false
	}
	data := make([]byte, int(x11LE.Uint16(h[6:]))*4)
	if _, err := io.ReadFull(x, data); err != nil || len(data) < 32 || int(data[20]) <= b.screen {
		return false
	}
	x.window = x11LE.Uint32(data[4:])
	x.chunk = min(64<<10, int(x11LE.Uint16(data[18:]))*4-24)
	if x.window == 0 || x.chunk < 1024 {
		return false
	}
	// Skip vendor string, pixmap formats and preceding screens' depth/visual lists.
	off := 32 + (int(x11LE.Uint16(data[16:]))+3)&^3 + int(data[21])*8
	for i := 0; i < b.screen; i++ {
		if off+40 > len(data) {
			return false
		}
		depths := data[off+39]
		off += 40
		for range depths {
			if off+8 > len(data) {
				return false
			}
			off += 8 + 24*int(x11LE.Uint16(data[off+2:]))
		}
	}
	if off+40 > len(data) {
		return false
	}
	root := x11LE.Uint32(data[off:])
	// Unmapped InputOnly window with PropertyChangeMask for INCR.
	if !x.send(1, 0, x11Words(x.window, root, 0, 0x10001, 2<<16, 0, 1<<11, x11PropertyChange)) {
		return false
	}
	x.clipboard = x.intern("CLIPBOARD")
	x.utf8 = x.intern("UTF8_STRING")
	x.targets = x.intern("TARGETS")
	x.incr = x.intern("INCR")
	return x.clipboard != 0 && x.utf8 != 0 && x.targets != 0 && x.incr != 0
}

func (x *x11Client) owner(sel uint32) uint32 {
	if x.send(23, 0, x11Words(sel)) {
		if b := x.reply(); b != nil {
			return x11LE.Uint32(b[8:])
		}
	}
	return 0
}

func (x *x11Client) selection() uint32 {
	if x.owner(x.clipboard) != 0 {
		return x.clipboard
	}
	return x11Primary
}

// Use the target atom as the result property. GetProperty(delete=true)
// acknowledges each INCR block, including the initial length hint.
func (x *x11Client) convert(sel, target uint32, limit int) ([]byte, bool) {
	if target == 0 || !x.send(24, 0, x11Words(x.window, sel, target, target, 0)) {
		return nil, false
	}
	for {
		e := x.packet()
		if e == nil {
			return nil, false
		}
		if e[0] == 28 {
			continue
		}
		if e[0]&127 != 31 || x11LE.Uint32(e[8:]) != x.window ||
			x11LE.Uint32(e[12:]) != sel || x11LE.Uint32(e[16:]) != target {
			return nil, false
		}
		if target == x.utf8 && x11LE.Uint32(e[20:]) == 0 {
			return x.convert(sel, x11String, limit)
		}
		if x11LE.Uint32(e[20:]) != target {
			return nil, false
		}
		break
	}
	var data []byte
	for part := 0; part < 4096; part++ {
		if part > 0 {
			for {
				e := x.packet()
				if e == nil || e[0] != 28 {
					return nil, false
				}
				if e[16] == 0 && x11LE.Uint32(e[8:]) == target {
					break
				}
			}
		}
		// #nosec G115 -- X11 INCR limit is bounded; word count fits uint32
		if !x.send(20, 1, x11Words(x.window, target, 0, 0, uint32((limit+3)/4))) {
			return nil, false
		}
		r := x.reply()
		if r == nil || x11LE.Uint32(r[12:]) != 0 {
			return nil, false
		}
		typ := x11LE.Uint32(r[8:])
		units := x11LE.Uint32(r[4:])
		items := x11LE.Uint32(r[16:])
		if part == 0 && typ == x.incr {
			var hint [4]byte
			if r[1] != 32 || units != 1 || items != 1 {
				return nil, false
			}
			// #nosec G115 -- X11 property limit is bounded and fits uint32
			if _, err := io.ReadFull(x, hint[:]); err != nil || x11LE.Uint32(hint[:]) > uint32(limit) {
				return nil, false
			}
			continue
		}
		if target == x.targets {
			if typ != x11Atom || r[1] != 32 || items != units {
				return nil, false
			}
			items *= 4
		} else if typ != target || r[1] != 8 {
			return nil, false
		}
		// #nosec G115 -- X11 item count is bounded by the clipboard limit
		if items > uint32(limit-len(data)) || units != (items+3)/4 {
			return nil, false
		}
		chunk := make([]byte, units*4)
		if _, err := io.ReadFull(x, chunk); err != nil {
			return nil, false
		}
		data = append(data, chunk[:items]...)
		if part == 0 || items == 0 {
			if target == x11String {
				var text bytes.Buffer
				for _, c := range data {
					text.WriteRune(rune(c))
					if text.Len() > limit {
						return nil, false
					}
				}
				return text.Bytes(), true
			}
			return data, true
		}
	}
	return nil, false
}

func (b x11Backend) Read(ctx context.Context) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, clipboardTextTimeout)
	defer cancel()
	x, stop := b.connect(ctx)
	if x == nil {
		return "", false
	}
	defer func() { _ = x.Close() }()
	defer stop()
	sel := x.selection()
	data, ok := x.convert(sel, x.utf8, maxClipboardBytes)
	if !ok || !utf8.Valid(data) {
		return "", false
	}
	return string(data), true
}

func (b x11Backend) Image(ctx context.Context) *clipboardImage {
	ctx, cancel := context.WithTimeout(ctx, clipboardImageTimeout)
	defer cancel()
	x, stop := b.connect(ctx)
	if x == nil {
		return nil
	}
	defer func() { _ = x.Close() }()
	defer stop()
	sel := x.selection()
	list, ok := x.convert(sel, x.targets, maxClipboardAuxBytes)
	if !ok {
		return nil
	}
	for _, mime := range supportedClipboardImageMimes {
		atom := x.intern(mime)
		for i := 0; i < len(list); i += 4 {
			if x11LE.Uint32(list[i:]) == atom {
				data, ok := x.convert(sel, atom, maxClipboardImageBytes)
				if !ok || len(data) == 0 {
					return nil
				}
				return &clipboardImage{Data: data, Mime: mime}
			}
		}
	}
	return nil
}

func (b x11Backend) Write(ctx context.Context, text string) bool {
	if len(text) > maxClipboardBytes || !utf8.ValidString(text) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, clipboardWriteTimeout)
	defer cancel()
	x, stop := b.connect(ctx)
	if x == nil {
		return false
	}
	defer stop()
	if !x.send(22, 0, x11Words(x.window, x11Primary, 0)) ||
		!x.send(22, 0, x11Words(x.window, x.clipboard, 0)) ||
		x.owner(x.clipboard) != x.window || !stop() || ctx.Err() != nil || x.SetDeadline(time.Time{}) != nil {
		_ = x.Close()
		return false
	}
	// The server sends SelectionClear on replacement. The copy action's
	// context must not cancel the owner after ownership has been confirmed.
	go func() {
		defer guardPanic()
		x.serve(text)
	}()
	return true
}

func (x *x11Client) change(window, property, typ uint32, format byte, data []byte) bool {
	// #nosec G115 -- X11 format is 8/16/32 and data length is bounded
	header := x11Words(window, property, typ, uint32(format), uint32(len(data)/int(format/8)))
	return x.send(18, 0, append(header, data...))
}

type x11Transfer struct {
	property, target uint32
	data             []byte
	until            time.Time
}

func (x *x11Client) serve(text string) {
	defer func() { _ = x.Close() }()
	raw := []byte(text)
	latin := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 255 {
			r = '?'
		}
		latin = append(latin, byte(r))
	}
	owned := map[uint32]bool{x.clipboard: true, x11Primary: true}
	transfers := make(map[uint32]x11Transfer)
	for len(owned) > 0 || len(transfers) > 0 {
		var deadline time.Time
		for w, tr := range transfers {
			if time.Now().After(tr.until) {
				delete(transfers, w)
				if x.SetWriteDeadline(time.Now().Add(clipboardWriteTimeout)) != nil || !x.send(2, 0, x11Words(w, 1<<11, 0)) {
					return
				}
				continue
			}
			if deadline.IsZero() || tr.until.Before(deadline) {
				deadline = tr.until
			}
		}
		if len(owned)+len(transfers) == 0 || x.SetReadDeadline(deadline) != nil {
			return
		}
		var e [32]byte
		if n, err := io.ReadFull(x, e[:]); err != nil {
			if n == 0 && os.IsTimeout(err) {
				continue
			}
			return
		}
		if x.SetWriteDeadline(time.Now().Add(clipboardWriteTimeout)) != nil {
			return
		}
		// SelectionRequest and SelectionClear are generated by the server.
		if e[0]&128 != 0 {
			continue
		}
		switch e[0] {
		case 29: // SelectionClear
			delete(owned, x11LE.Uint32(e[12:]))
		case 28: // PropertyNotify: a deletion requests the next block.
			w := x11LE.Uint32(e[4:])
			tr, ok := transfers[w]
			if !ok || e[16] != 1 || tr.property != x11LE.Uint32(e[8:]) {
				continue
			}
			n := min(len(tr.data), x.chunk)
			if !x.change(w, tr.property, tr.target, 8, tr.data[:n]) {
				return
			}
			if n == 0 {
				delete(transfers, w)
				if !x.send(2, 0, x11Words(w, 1<<11, 0)) {
					return
				}
			} else {
				tr.data = tr.data[n:]
				transfers[w] = tr
			}
		case 30: // SelectionRequest
			w, sel, target, prop := x11LE.Uint32(e[12:]), x11LE.Uint32(e[16:]), x11LE.Uint32(e[20:]), x11LE.Uint32(e[24:])
			if prop == 0 {
				prop = target
			}
			var data []byte
			typ, format := target, byte(8)
			switch target {
			case x.targets:
				typ, format = x11Atom, 32
				data = x11Words(x.targets, x.utf8, x11String)
			case x.utf8:
				data = raw
			case x11String:
				data = latin
			default:
				prop = 0
			}
			if _, busy := transfers[w]; !owned[sel] || busy || w == x.window {
				prop = 0
			}
			if prop != 0 && len(data) > x.chunk {
				if len(transfers) >= 16 {
					prop = 0
				} else {
					transfers[w] = x11Transfer{prop, target, data, time.Now().Add(clipboardImageTimeout)}
					if !x.send(2, 0, x11Words(w, 1<<11, x11PropertyChange)) {
						return
					}
					// #nosec G115 -- X11 INCR property length is bounded by the clipboard limit
					typ, format, data = x.incr, 32, x11Words(uint32(len(data)))
				}
			}
			if prop != 0 && !x.change(w, prop, typ, format, data) {
				return
			}
			// SendEvent, SelectionNotify (property None reports refusal).
			if !x.send(25, 0, x11Words(w, 0, 31, x11LE.Uint32(e[4:]), w, sel, target, prop, 0, 0)) {
				return
			}
		case 0: // A requestor can disappear between any two requests.
			if e[1] != 3 {
				return
			}
		default:
			return
		}
	}
}

// EOF: "clipboard_x11_linux.go"
