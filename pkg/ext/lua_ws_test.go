// File: "lua_ws_test.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestLuaWebSocketServer(t *testing.T) {
	script := `
local server = nil
local open_seen = false
local closed_code = 0
local selected = ""
function invoke(name, args)
  if name == "start" then
    server = we.http.serve({
      token = "tok",
      ws_subprotocols = {"chat", "json"},
      ws_compression = "context",
      routes = {
        ["GET /health"] = function(req) return {status = 200, body = "ok"} end,
      },
      ws = {
        ["/ws"] = function(event, conn, payload)
          if event == "open" then
            open_seen = payload.path == "/ws" and payload.method == "GET"
            selected = conn:subprotocol()
            we.logger.info("ws-event", {stage = "open"})
            conn:send("hello")
          elseif event == "message" then
            if payload.type == "text" then
              conn:send("echo:" .. payload.data)
            else
              conn:send(payload.data, {binary = true})
            end
          elseif event == "close" then
            closed_code = payload.code
          end
        end,
      },
    })
    return {url = server:url()}
  elseif name == "state" then
    return {open = open_seen, closed = closed_code, selected = selected}
  elseif name == "stop" then
    return server:stop()
  end
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"listen": true, "log": true}
	var logMu sync.Mutex
	var logRecords []map[string]any
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
		Log: func(level, msg string, fields map[string]any) error {
			logMu.Lock()
			defer logMu.Unlock()
			logRecords = append(logRecords, fields)
			return nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "start", nil)
	if err != nil {
		t.Fatal(err)
	}
	var start map[string]any
	if err := json.Unmarshal(raw, &start); err != nil {
		t.Fatal(err)
	}
	httpURL, _ := start["url"].(string)
	wsURL := strings.Replace(httpURL, "http://", "ws://", 1) + "/ws"

	// Rejected token before upgrade.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if c, _, err := websocket.Dial(ctx, wsURL, nil); err == nil {
		_ = c.CloseNow()
		cancel()
		t.Fatal("ws dial without token succeeded")
	}
	cancel()

	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader:      http.Header{"Authorization": {"Bearer tok"}},
		Subprotocols:    []string{"chat"},
		CompressionMode: websocket.CompressionContextTakeover,
	})
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()
	if conn.Subprotocol() != "chat" {
		t.Fatalf("subprotocol = %q", conn.Subprotocol())
	}
	conn.SetReadLimit(1 << 20)
	typ, data, err := conn.Read(ctx)
	if err != nil || typ != websocket.MessageText || string(data) != "hello" {
		t.Fatalf("hello = %v %q %v", typ, data, err)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	typ, data, err = conn.Read(ctx)
	if err != nil || typ != websocket.MessageText || string(data) != "echo:ping" {
		t.Fatalf("echo = %v %q %v", typ, data, err)
	}
	payload := []byte{0x00, 0xff, 0x01}
	if err := conn.Write(ctx, websocket.MessageBinary, payload); err != nil {
		t.Fatal(err)
	}
	typ, data, err = conn.Read(ctx)
	if err != nil || typ != websocket.MessageBinary || string(data) != string(payload) {
		t.Fatalf("binary echo = %v %q %v", typ, data, err)
	}
	big := strings.Repeat("compress-me-", 10000)
	if err := conn.Write(ctx, websocket.MessageText, []byte(big)); err != nil {
		t.Fatal(err)
	}
	typ, data, err = conn.Read(ctx)
	if err != nil || typ != websocket.MessageText || string(data) != "echo:"+big {
		t.Fatalf("compressed echo len=%d err=%v", len(data), err)
	}
	if err := conn.Close(websocket.StatusNormalClosure, "done"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		raw, err = rt.Invoke(context.Background(), "state", nil)
		if err != nil {
			t.Fatal(err)
		}
		var state map[string]any
		_ = json.Unmarshal(raw, &state)
		if state["open"] == true && state["selected"] == "chat" && state["closed"].(float64) == float64(websocket.StatusNormalClosure) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("state = %s", raw)
		}
		time.Sleep(10 * time.Millisecond)
	}
	logMu.Lock()
	defer logMu.Unlock()
	if len(logRecords) == 0 {
		t.Fatal("logger was not called")
	}
	fields := logRecords[0]
	if id, _ := fields["_we_request_id"].(string); id == "" {
		t.Fatalf("request_id missing: %#v", fields)
	}
	if route, _ := fields["_we_route"].(string); route != "/ws" {
		t.Fatalf("route = %#v", fields["_we_route"])
	}
}

type fakeWSConn struct {
	mu      sync.Mutex
	reads   chan fakeWSMessage
	writes  []fakeWSWrite
	closeNo bool
	closeC  int
	closeR  string
	sub     string
}

type fakeWSMessage struct {
	text bool
	data []byte
}

type fakeWSWrite struct {
	text bool
	data string
}

func newFakeWSConn(sub string) *fakeWSConn {
	return &fakeWSConn{reads: make(chan fakeWSMessage, 4), sub: sub}
}

func (f *fakeWSConn) Read(ctx context.Context) (bool, []byte, error) {
	select {
	case m := <-f.reads:
		return m.text, m.data, nil
	case <-ctx.Done():
		return false, nil, ctx.Err()
	}
}

func (f *fakeWSConn) Write(_ context.Context, text bool, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes = append(f.writes, fakeWSWrite{text: text, data: string(data)})
	return nil
}

func (f *fakeWSConn) Close(code int, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeC, f.closeR = code, reason
	return nil
}

func (f *fakeWSConn) CloseNow() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeNo = true
	return nil
}

func (f *fakeWSConn) Subprotocol() string { return f.sub }

func TestLuaWebSocketClient(t *testing.T) {
	script := `
local conn = nil
function invoke(name, args)
  if name == "connect" then
    conn = we.ws.connect(args.url, {
      headers = {Authorization = "Bearer x"},
      subprotocols = {"chat"},
      max_bytes = 16,
      timeout_ms = 500,
    })
    return {sub = conn:subprotocol()}
  elseif name == "send" then
    return conn:send(args.data, {binary = args.binary == true})
  elseif name == "recv" then
    local m = conn:receive({timeout_ms = 200})
    return m
  elseif name == "close" then
    return conn:close(1001, "bye")
  elseif name == "badurl" then
    return we.ws.connect("http://allowed.example/x")
  end
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"net": []any{"allowed.example"}}
	fake := newFakeWSConn("chat")
	var dialURL string
	var dialOpts map[string]any
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
		WSDial: func(_ context.Context, rawURL string, opts map[string]any) (WSConn, error) {
			dialURL, dialOpts = rawURL, opts
			return fake, nil
		},
		WSDialUnlisted: func(context.Context, string, map[string]any) (WSConn, error) {
			t.Fatal("unlisted dial called for static host")
			return nil, errors.New("unexpected")
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "connect", map[string]any{"url": "ws://allowed.example/app"})
	if err != nil {
		t.Fatal(err)
	}
	var connInfo map[string]any
	_ = json.Unmarshal(raw, &connInfo)
	if connInfo["sub"] != "chat" || dialURL != "ws://allowed.example/app" {
		t.Fatalf("connect = %s url=%q", raw, dialURL)
	}
	if dialOpts["max_bytes"] != float64(16) || dialOpts["timeout_ms"] != float64(500) {
		t.Fatalf("dial opts = %#v", dialOpts)
	}
	headers, _ := dialOpts["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer x" {
		t.Fatalf("headers = %#v", dialOpts["headers"])
	}
	if _, err := rt.Invoke(context.Background(), "send", map[string]any{"data": "hi"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Invoke(context.Background(), "send", map[string]any{"data": "bin", "binary": true}); err != nil {
		t.Fatal(err)
	}
	fake.reads <- fakeWSMessage{text: true, data: []byte("reply")}
	raw, err = rt.Invoke(context.Background(), "recv", nil)
	if err != nil {
		t.Fatal(err)
	}
	var msg map[string]any
	_ = json.Unmarshal(raw, &msg)
	if msg["type"] != "text" || msg["data"] != "reply" {
		t.Fatalf("recv = %s", raw)
	}
	fake.mu.Lock()
	if len(fake.writes) != 2 || !fake.writes[0].text || fake.writes[0].data != "hi" || fake.writes[1].text || fake.writes[1].data != "bin" {
		t.Fatalf("writes = %#v", fake.writes)
	}
	fake.mu.Unlock()
	fake.reads <- fakeWSMessage{text: false, data: []byte("12345678901234567")}
	if _, err := rt.Invoke(context.Background(), "recv", nil); err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("oversized recv error = %v", err)
	}
	if _, err := rt.Invoke(context.Background(), "send", map[string]any{"data": "12345678901234567"}); err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("oversized send error = %v", err)
	}
	if _, err := rt.Invoke(context.Background(), "close", nil); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	if fake.closeC != 1001 || fake.closeR != "bye" {
		t.Fatalf("close = %d %q", fake.closeC, fake.closeR)
	}
	fake.mu.Unlock()
	if _, err := rt.Invoke(context.Background(), "send", map[string]any{"data": "after"}); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("send after close error = %v", err)
	}
	if _, err := rt.Invoke(context.Background(), "badurl", nil); err == nil || !strings.Contains(err.Error(), "invalid ws/wss URL") {
		t.Fatalf("bad URL error = %v", err)
	}

	// Unlisted host with net-ask calls the confirmation capability.
	askDir, askMan := makeLuaExt(t, script)
	askMan.Permissions = map[string]any{"net": []any{"allowed.example"}, "net-ask": true}
	asked := 0
	askFake := newFakeWSConn("")
	rt2, err := StartLua(askDir, askMan, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
		WSDialUnlisted: func(context.Context, string, map[string]any) (WSConn, error) {
			asked++
			return askFake, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "connect", map[string]any{"url": "wss://other.example/app"}); err != nil {
		t.Fatal(err)
	}
	if asked != 1 {
		t.Fatalf("asked = %d", asked)
	}

	// Unlisted host without net-ask is denied.
	denyDir, denyMan := makeLuaExt(t, script)
	denyMan.Permissions = map[string]any{"net": []any{"allowed.example"}}
	rt3, err := StartLua(denyDir, denyMan, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
		WSDialUnlisted: func(context.Context, string, map[string]any) (WSConn, error) {
			t.Fatal("denied dial called")
			return nil, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt3.Close()
	if _, err := rt3.Invoke(context.Background(), "connect", map[string]any{"url": "ws://other.example/app"}); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("denied error = %v", err)
	}
}

func TestLuaHTTPServeWSSubprotocolOptions(t *testing.T) {
	script := `
local server
function invoke(name, args)
  server = we.http.serve({
    ws_compression = args.compression,
    ws_subprotocols = args.subprotocols,
    ws = {["/ws"] = function(event, conn, payload) end},
  })
  return true
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"listen": true}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	for _, opts := range []map[string]any{
		{"compression": "zstd"},
		{"subprotocols": []any{"bad protocol"}},
		{"subprotocols": []any{1}},
		{"subprotocols": "chat"},
	} {
		if _, err := rt.Invoke(context.Background(), "serve", opts); err == nil {
			t.Errorf("invalid ws options accepted: %#v", opts)
		}
	}
}

// EOF: "lua_ws_test.go"
