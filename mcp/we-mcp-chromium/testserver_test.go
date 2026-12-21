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

type fakeTab struct {
	ID    string
	URL   string
	Title string
}

type fakeCDP struct {
	ln net.Listener
	mu sync.Mutex

	tabs     []fakeTab
	bySess   map[string]string
	clicked  string
	typed    string
	closed   bool
	enabled  bool
	nextSess int

	// versionStatus overrides the HTTP status of the version endpoint.
	versionStatus int
}

func startFakeCDP(t *testing.T) *fakeCDP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeCDP{
		ln:     ln,
		tabs:   []fakeTab{{ID: "target-1", URL: "about:blank", Title: ""}},
		bySess: map[string]string{},
	}
	go f.accept()
	t.Cleanup(func() { _ = ln.Close() })
	return f
}

func (f *fakeCDP) port() int {
	return f.ln.Addr().(*net.TCPAddr).Port
}

func (f *fakeCDP) wsURL() string {
	return fmt.Sprintf("ws"+"://127.0.0.1:%d/devtools/browser/fake", f.port())
}

func (f *fakeCDP) accept() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.serve(conn)
	}
}

func (f *fakeCDP) close() {
	_ = f.ln.Close()
}

func (f *fakeCDP) markClosed() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeCDP) serve(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	bw := bufio.NewWriter(conn)
	writeJSON := func(status int, body any) {
		data, _ := json.Marshal(body)
		fmt.Fprintf(bw, "HTTP/1.1 %d %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n", status, http.StatusText(status), len(data))
		_, _ = bw.Write(data)
		_ = bw.Flush()
	}
	switch {
	case req.URL.Path == "/json/version":
		f.mu.Lock()
		status := f.versionStatus
		f.mu.Unlock()
		if status != 0 && status != http.StatusOK {
			writeJSON(status, map[string]any{"error": "version endpoint unavailable"})
			return
		}
		writeJSON(http.StatusOK, map[string]any{
			"Browser":              "156.0-fake",
			"Protocol-Version":     "1.3",
			"webSocketDebuggerUrl": f.wsURL(),
		})
		return
	case req.URL.Path == "/json/list":
		f.mu.Lock()
		list := make([]map[string]any, 0, len(f.tabs))
		for _, tab := range f.tabs {
			list = append(list, map[string]any{"id": tab.ID, "type": "page", "title": tab.Title, "url": tab.URL})
		}
		f.mu.Unlock()
		writeJSON(http.StatusOK, list)
		return
	case strings.HasPrefix(req.URL.Path, "/devtools/browser/"):
		key := req.Header.Get("Sec-WebSocket-Key")
		sum := sha1.Sum([]byte(key + fakeWSGUID))
		accept := base64.StdEncoding.EncodeToString(sum[:])
		if _, err := fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept); err != nil {
			return
		}
		f.serveWS(conn, br)
		return
	default:
		writeJSON(http.StatusNotFound, map[string]any{"error": "not found"})
	}
}

func (f *fakeCDP) serveWS(conn net.Conn, br *bufio.Reader) {
	defer f.markClosed()
	send := func(msg any) error {
		data, _ := json.Marshal(msg)
		return writeServerFrame(conn, 0x1, data)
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
		var req cdpRequest
		if err := json.Unmarshal(payload, &req); err != nil || len(req.ID) == 0 {
			continue
		}
		resp, loadSession := f.handle(&req)
		if resp != nil {
			if err := send(resp); err != nil {
				return
			}
		}
		if loadSession != "" {
			// Emit the load event after the navigate response so the client
			// observes it on its next read.
			if err := send(map[string]any{
				"method":    "Page.loadEventFired",
				"sessionId": loadSession,
				"params":    map[string]any{"timestamp": 1},
			}); err != nil {
				return
			}
		}
	}
}

func (f *fakeCDP) handle(req *cdpRequest) (map[string]any, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ok := func(result any) map[string]any {
		return map[string]any{"id": req.ID, "result": result}
	}
	fail := func(code int, msg string) map[string]any {
		return map[string]any{"id": req.ID, "error": map[string]any{"code": code, "message": msg}}
	}
	switch req.Method {
	case "Target.getTargets":
		infos := make([]map[string]any, 0, len(f.tabs))
		for _, tab := range f.tabs {
			infos = append(infos, map[string]any{"targetId": tab.ID, "type": "page", "title": tab.Title, "url": tab.URL})
		}
		return ok(map[string]any{"targetInfos": infos}), ""
	case "Target.createTarget":
		id := fmt.Sprintf("target-%d", len(f.tabs)+1)
		f.tabs = append(f.tabs, fakeTab{ID: id, URL: "about:blank"})
		return ok(map[string]any{"targetId": id}), ""
	case "Target.closeTarget":
		var p struct {
			TargetID string `json:"targetId"`
		}
		_ = json.Unmarshal(req.Params, &p)
		for i := range f.tabs {
			if f.tabs[i].ID == p.TargetID {
				f.tabs = append(f.tabs[:i], f.tabs[i+1:]...)
				return ok(map[string]any{"success": true}), ""
			}
		}
		return fail(-32000, "No target with given id found"), ""
	case "Target.attachToTarget":
		var p struct {
			TargetID string `json:"targetId"`
		}
		_ = json.Unmarshal(req.Params, &p)
		for _, tab := range f.tabs {
			if tab.ID == p.TargetID {
				f.nextSess++
				sid := fmt.Sprintf("sess-%d", f.nextSess)
				f.bySess[sid] = tab.ID
				return ok(map[string]any{"sessionId": sid}), ""
			}
		}
		return fail(-32000, "No target with given id found"), ""
	case "Page.enable":
		f.enabled = true
		return ok(map[string]any{}), ""
	case "Page.navigate":
		var p struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(req.Params, &p)
		targetID, found := f.bySess[req.SessionID]
		if !found {
			return fail(-32000, "session not found"), ""
		}
		for i := range f.tabs {
			if f.tabs[i].ID == targetID {
				f.tabs[i].URL = p.URL
				f.tabs[i].Title = "Example"
				return ok(map[string]any{"frameId": "frame-1"}), req.SessionID
			}
		}
		return fail(-32000, "No target with given id found"), ""
	case "Page.captureScreenshot":
		return ok(map[string]any{"data": base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nfake"))}), ""
	case "Runtime.evaluate":
		var p struct {
			Expression string `json:"expression"`
		}
		_ = json.Unmarshal(req.Params, &p)
		targetID := f.bySess[req.SessionID]
		value, evalErr := f.eval(targetID, p.Expression)
		if evalErr != nil {
			return ok(map[string]any{
				"result":           map[string]any{"type": "string", "value": `{"ok":false,"error":"` + evalErr.Error() + `"}`},
				"exceptionDetails": map[string]any{"text": evalErr.Error()},
			}), ""
		}
		return ok(map[string]any{"result": map[string]any{"type": "string", "value": value}}), ""
	default:
		return fail(-32601, "unknown method "+req.Method), ""
	}
}

type cdpRequest struct {
	ID        json.RawMessage `json:"id"`
	Method    string          `json:"method"`
	SessionID string          `json:"sessionId"`
	Params    json.RawMessage `json:"params"`
}

func (f *fakeCDP) eval(targetID, expr string) (string, error) {
	wrap := func(raw string) string { return `{"ok":true,"value":` + raw + `}` }
	// Called with f.mu held by handle.
	url := "about:blank"
	for _, tab := range f.tabs {
		if tab.ID == targetID {
			url = tab.URL
		}
	}
	switch {
	case strings.Contains(expr, "const maxElements = 150"):
		return wrap(`{"title":"Example","url":"about:blank","text":"Hello world","elements":[{"tag":"button","role":"button","name":"Run","selector":"#btn"},{"tag":"input","role":"textbox","name":"Name","selector":"#name","type":"text"}]}`), nil
	case strings.Contains(expr, "document.readyState"):
		return wrap(`{"r":"complete","u":` + quoteJSON(url) + `}`), nil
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
	case strings.Contains(expr, "1+1"):
		return wrap("2"), nil
	default:
		return wrap(`"ok"`), nil
	}
}

func quoteJSON(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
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
		n = uint64(binary.BigEndian.Uint64(b[:]))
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

// EOF: "testserver_test.go"
