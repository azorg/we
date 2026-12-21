// File: "testserver_test.go"

package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
)

const fakeWSGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

type fakeBiDi struct {
	ln net.Listener
	mu sync.Mutex

	tabs       []fakeTab
	active     string
	sessionErr string
	clicked    string
	typed      string
	closed     bool
}

type fakeTab struct {
	ID  string
	URL string
}

func startFakeBiDi(t *testing.T) *fakeBiDi {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeBiDi{ln: ln, tabs: []fakeTab{{ID: "tab-1", URL: "about:blank"}}, active: "tab-1"}
	go f.accept()
	t.Cleanup(func() { _ = ln.Close() })
	return f
}

func (f *fakeBiDi) port() int {
	return f.ln.Addr().(*net.TCPAddr).Port
}

func (f *fakeBiDi) accept() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.serve(conn)
	}
}

func (f *fakeBiDi) serve(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	key := req.Header.Get("Sec-WebSocket-Key")
	sum := sha1.Sum([]byte(key + fakeWSGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	if _, err := fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept); err != nil {
		return
	}
	for {
		payload, opcode, err := readClientFrame(br)
		if err != nil {
			return
		}
		switch opcode {
		case 0x8:
			_ = writeServerFrame(conn, 0x8, payload)
			return
		case 0x9:
			_ = writeServerFrame(conn, 0xA, payload)
			continue
		case 0x1:
		default:
			continue
		}
		resp := f.handle(payload)
		if resp == nil {
			continue
		}
		data, _ := json.Marshal(resp)
		if err := writeServerFrame(conn, 0x1, data); err != nil {
			return
		}
	}
}

func readClientFrame(br *bufio.Reader) ([]byte, byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(br, head[:]); err != nil {
		return nil, 0, err
	}
	opcode := head[0] & 0x0f
	masked := head[1]&0x80 != 0
	n := uint64(head[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return nil, 0, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return nil, 0, err
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(br, mask[:]); err != nil {
			return nil, 0, err
		}
	}
	payload := make([]byte, int(n))
	if _, err := io.ReadFull(br, payload); err != nil {
		return nil, 0, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return payload, opcode, nil
}

func writeServerFrame(w io.Writer, opcode byte, payload []byte) error {
	head := []byte{0x80 | opcode}
	n := len(payload)
	switch {
	case n < 126:
		head = append(head, byte(n))
	case n <= 0xffff:
		head = append(head, 126)
		head = binary.BigEndian.AppendUint16(head, uint16(n))
	default:
		head = append(head, 127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	if _, err := w.Write(head); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func (f *fakeBiDi) handle(payload []byte) map[string]any {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(payload, &req); err != nil || len(req.ID) == 0 {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ok := func(result any) map[string]any {
		return map[string]any{"type": "success", "id": req.ID, "result": result}
	}
	fail := func(code, msg string) map[string]any {
		return map[string]any{"type": "error", "id": req.ID, "error": code, "message": msg}
	}
	switch req.Method {
	case "session.new":
		if f.sessionErr != "" {
			return fail("session not created", f.sessionErr)
		}
		return ok(map[string]any{"sessionId": "fake-session", "capabilities": map[string]any{"browserVersion": "153.0-fake"}})
	case "session.end":
		f.closed = true
		return ok(map[string]any{})
	case "browsingContext.getTree":
		ctxs := make([]map[string]any, 0, len(f.tabs))
		for _, tab := range f.tabs {
			ctxs = append(ctxs, map[string]any{"context": tab.ID, "url": tab.URL, "parent": nil})
		}
		return ok(map[string]any{"contexts": ctxs})
	case "browsingContext.create":
		id := fmt.Sprintf("tab-%d", len(f.tabs)+1)
		f.tabs = append(f.tabs, fakeTab{ID: id, URL: "about:blank"})
		return ok(map[string]any{"context": id})
	case "browsingContext.navigate":
		var p struct {
			Context string `json:"context"`
			URL     string `json:"url"`
		}
		_ = json.Unmarshal(req.Params, &p)
		for i := range f.tabs {
			if f.tabs[i].ID == p.Context {
				f.tabs[i].URL = p.URL
				return ok(map[string]any{"navigation": "nav-1", "url": p.URL})
			}
		}
		return fail("no such frame", "unknown context "+p.Context)
	case "browsingContext.close":
		var p struct {
			Context string `json:"context"`
		}
		_ = json.Unmarshal(req.Params, &p)
		for i := range f.tabs {
			if f.tabs[i].ID == p.Context {
				f.tabs = append(f.tabs[:i], f.tabs[i+1:]...)
				return ok(map[string]any{})
			}
		}
		return fail("no such frame", "unknown context "+p.Context)
	case "browsingContext.captureScreenshot":
		return ok(map[string]any{"data": base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nfake"))})
	case "script.evaluate":
		var p struct {
			Expression string `json:"expression"`
		}
		_ = json.Unmarshal(req.Params, &p)
		value, err := f.eval(p.Expression)
		if err != nil {
			return ok(map[string]any{"result": map[string]any{"type": "string", "value": `{"ok":false,"error":"` + err.Error() + `"}`}})
		}
		return ok(map[string]any{"result": map[string]any{"type": "string", "value": value}})
	default:
		return fail("unknown method", req.Method)
	}
}

func (f *fakeBiDi) eval(expr string) (string, error) {
	wrap := func(raw string) string { return `{"ok":true,"value":` + raw + `}` }
	switch {
	case strings.Contains(expr, "const maxElements = 150"):
		return wrap(`{"title":"Example","url":"https://example.test/","text":"Hello world","elements":[{"tag":"button","role":"button","name":"Run","selector":"#btn"},{"tag":"input","role":"textbox","name":"Name","selector":"#name","type":"text"}]}`), nil
	case strings.Contains(expr, "el.click()"):
		f.clicked = "button"
		return wrap("true"), nil
	case strings.Contains(expr, "HTMLInputElement.prototype"):
		f.typed = "typed"
		return wrap("true"), nil
	case strings.Contains(expr, "!!document.querySelector"):
		return wrap("true"), nil
	case strings.Contains(expr, "document.title"):
		return wrap(`"Example"`), nil
	case strings.Contains(expr, "document.body.innerText"):
		return wrap(`"Hello body"`), nil
	case strings.Contains(expr, "1+1"):
		return wrap("2"), nil
	default:
		return wrap(`"ok"`), nil
	}
}

// EOF: "testserver_test.go"
