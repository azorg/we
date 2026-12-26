// File: "lua_ws.go"

package ext

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

// WSConn is one open WebSocket connection exposed to Lua client/server
// wrappers. Implementations are provided by the host for we.ws.connect and by
// the built-in HTTP server for ws routes.
type WSConn interface {
	// Read returns the next message, text=true for UTF-8 text frames.
	Read(ctx context.Context) (text bool, data []byte, err error)

	// Write sends one text or binary message.
	Write(ctx context.Context, text bool, data []byte) error

	// Close sends a close frame with code and reason and waits briefly.
	Close(code int, reason string) error

	// CloseNow closes the transport immediately without a close handshake.
	CloseNow() error

	// Subprotocol returns the negotiated subprotocol (empty when none).
	Subprotocol() string
}

// luaWSSession wraps one WebSocket connection shared by client handles and
// server ws route events. All Lua table methods run with the VM lock held.
type luaWSSession struct {
	rt        *LuaRuntime
	conn      WSConn
	maxBytes  int
	requestID string
	route     string

	mu     sync.Mutex
	closed bool
}

func wsMessageLimit(opts map[string]any) (int, error) {
	limit := DefaultMaxResultBytes
	raw, ok := opts["max_bytes"]
	if !ok || raw == nil {
		return limit, nil
	}
	var n int
	switch v := raw.(type) {
	case float64:
		if v != float64(int(v)) || v < 0 {
			return 0, errors.New("max_bytes must be a whole number")
		}
		n = int(v)
	case int:
		n = v
	case int64:
		n = int(v)
	default:
		return 0, errors.New("max_bytes must be a whole number")
	}
	if n < 1 || n > DefaultMaxResultBytes {
		return 0, fmt.Errorf("max_bytes must be 1..%d", DefaultMaxResultBytes)
	}
	return n, nil
}

func wsOptIntValue(raw lua.LValue) (int, bool, error) {
	if raw == nil || raw == lua.LNil {
		return 0, false, nil
	}
	num, ok := raw.(lua.LNumber)
	if !ok {
		return 0, false, errors.New("must be a whole number")
	}
	f := float64(num)
	n := int(f)
	if float64(n) != f || n < 0 {
		return 0, false, errors.New("must be a whole number")
	}
	return n, true, nil
}

func (s *luaWSSession) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *luaWSSession) markClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.closed = true
	return true
}

func (s *luaWSSession) closeNow() {
	s.mu.Lock()
	already := s.closed
	s.closed = true
	s.mu.Unlock()
	if !already && s.conn != nil {
		_ = s.conn.CloseNow()
	}
}

func (s *luaWSSession) callCtx(L *lua.LState, timeout time.Duration) (context.Context, context.CancelFunc) {
	base := L.Context()
	if base == nil {
		base = context.Background()
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if limit := s.rt.opts.Timeout; limit > 0 && timeout > limit {
		timeout = limit
	}
	return context.WithTimeout(base, timeout)
}

func validWSCloseCode(code int) bool {
	if code >= 1000 && code <= 1003 || code == 1007 || code == 1008 || code == 1009 || code == 1010 || code == 1011 || code == 1012 || code == 1013 || code == 1014 {
		return true
	}
	return code >= 3000 && code <= 4999
}

// wsSessionTable builds the Lua connection object. Client handles expose
// receive(); server handlers only send, close and subprotocol.
func (s *luaWSSession) table(withReceive bool) *lua.LTable {
	L := s.rt.L
	t := L.NewTable()
	t.RawSetString("send", L.NewFunction(func(L *lua.LState) int {
		data := L.CheckString(2)
		if len(data) > s.maxBytes {
			L.RaiseError("ws.send: message exceeds limit")
			return 0
		}
		text := true
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			opts, ok := L.Get(3).(*lua.LTable)
			if !ok {
				L.RaiseError("ws.send: options must be a table")
				return 0
			}
			if v := opts.RawGetString("binary"); v != nil && v != lua.LNil {
				b, ok := v.(lua.LBool)
				if !ok {
					L.RaiseError("ws.send: binary must be a boolean")
					return 0
				}
				text = !bool(b)
			}
		}
		if s.isClosed() {
			L.RaiseError("ws.send: connection closed")
			return 0
		}
		ctx, cancel := s.callCtx(L, s.rt.opts.Timeout)
		defer cancel()
		if err := s.conn.Write(ctx, text, []byte(data)); err != nil {
			L.RaiseError("ws.send: %v", err)
			return 0
		}
		L.Push(lua.LTrue)
		return 1
	}))
	if withReceive {
		t.RawSetString("receive", L.NewFunction(func(L *lua.LState) int {
			timeout := s.rt.opts.Timeout
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				opts, ok := L.Get(2).(*lua.LTable)
				if !ok {
					L.RaiseError("ws.receive: options must be a table")
					return 0
				}
				if ms, present, err := wsOptIntValue(opts.RawGetString("timeout_ms")); err != nil {
					L.RaiseError("ws.receive: timeout_ms must be a whole number")
					return 0
				} else if present {
					if ms < 1 {
						L.RaiseError("ws.receive: timeout_ms must be positive")
						return 0
					}
					timeout = time.Duration(ms) * time.Millisecond
				}
			}
			if s.isClosed() {
				L.RaiseError("ws.receive: connection closed")
				return 0
			}
			ctx, cancel := s.callCtx(L, timeout)
			defer cancel()
			text, data, err := s.conn.Read(ctx)
			if err != nil {
				L.RaiseError("ws.receive: %v", err)
				return 0
			}
			if len(data) > s.maxBytes {
				L.RaiseError("ws.receive: message exceeds limit")
				return 0
			}
			msgType := "binary"
			if text {
				msgType = "text"
			}
			out := L.NewTable()
			out.RawSetString("type", lua.LString(msgType))
			out.RawSetString("data", lua.LString(string(data)))
			L.Push(out)
			return 1
		}))
	} else {
		t.RawSetString("receive", L.NewFunction(func(L *lua.LState) int {
			L.RaiseError("ws.receive: unavailable on server connection")
			return 0
		}))
	}
	t.RawSetString("close", L.NewFunction(func(L *lua.LState) int {
		code := 1000
		if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
			n, present, err := wsOptIntValue(L.Get(2))
			if err != nil || !present || !validWSCloseCode(n) {
				L.RaiseError("ws.close: invalid close code")
				return 0
			}
			code = n
		}
		reason := ""
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			reason = L.CheckString(3)
		}
		if len(reason) > 123 || !utf8.ValidString(reason) {
			L.RaiseError("ws.close: invalid reason")
			return 0
		}
		if !s.markClosed() {
			L.Push(lua.LTrue)
			return 1
		}
		if err := s.conn.Close(code, reason); err != nil {
			_ = s.conn.CloseNow()
		}
		L.Push(lua.LTrue)
		return 1
	}))
	t.RawSetString("subprotocol", L.NewFunction(func(L *lua.LState) int {
		if s.conn == nil {
			L.Push(lua.LString(""))
			return 1
		}
		L.Push(lua.LString(s.conn.Subprotocol()))
		return 1
	}))
	s.rt.fenceTimerFunctions(t, false, false)
	return t
}

func (r *LuaRuntime) closeWSClientsNow() {
	r.wsMu.Lock()
	clients := make([]*luaWSSession, 0, len(r.wsClients))
	for c := range r.wsClients {
		clients = append(clients, c)
	}
	r.wsClients = map[*luaWSSession]struct{}{}
	r.wsMu.Unlock()
	for _, c := range clients {
		c.closeNow()
	}
}

// wsConnect implements we.ws.connect(url, opts?) and returns a client handle.
func (r *LuaRuntime) wsConnect(L *lua.LState) int {
	rawURL := strings.TrimSpace(L.CheckString(1))
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" || (u.Scheme != "ws" && u.Scheme != "wss") {
		L.RaiseError("ws.connect: invalid ws/wss URL")
		return 0
	}
	opts := map[string]any{}
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		tbl, ok := L.Get(2).(*lua.LTable)
		if !ok {
			L.RaiseError("ws.connect: options must be a table")
			return 0
		}
		opts = luaTableToMap(tbl)
	}
	limit, err := wsMessageLimit(opts)
	if err != nil {
		L.RaiseError("ws.connect: %v", err)
		return 0
	}
	call := r.opts.Capabilities.WSDial
	if !permissionAllowsHost(r.man.Permissions, "net", u.Hostname()) {
		if !permissionGranted(r.man.Permissions, "net-ask") || r.opts.Capabilities.WSDialUnlisted == nil {
			L.RaiseError("permission denied: ws.connect(%s)", u.Hostname())
			return 0
		}
		call = r.opts.Capabilities.WSDialUnlisted
	}
	if call == nil {
		L.RaiseError("ws.connect: unavailable")
		return 0
	}
	timeout := r.opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(r.L.Context(), timeout)
	defer cancel()
	conn, err := call(ctx, rawURL, opts)
	if err != nil {
		L.RaiseError("ws.connect: %v", err)
		return 0
	}
	if conn == nil {
		L.RaiseError("ws.connect: unavailable")
		return 0
	}
	session := &luaWSSession{rt: r, conn: conn, maxBytes: limit}
	r.wsMu.Lock()
	if r.wsClients == nil {
		r.wsClients = map[*luaWSSession]struct{}{}
	}
	r.wsClients[session] = struct{}{}
	r.wsMu.Unlock()
	L.Push(session.table(true))
	return 1
}

// EOF: "lua_ws.go"
