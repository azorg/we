// File: "lua_http.go"

package ext

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	lua "github.com/yuin/gopher-lua"
)

const (
	httpMaxRoutes        = 64
	httpMaxRequestBytes  = 1 << 20
	httpMaxResponseBytes = 1 << 20
	httpMaxHeaders       = 32
	httpReadHeader       = 5 * time.Second
	httpReadTimeout      = 10 * time.Second
	httpWriteTimeout     = 10 * time.Second
	httpIdleTimeout      = 30 * time.Second
	httpMaxHeaderBytes   = 64 << 10
	httpStopTimeout      = 2 * time.Second
	httpMaxWSRoutes      = 64
	httpWSMessageBytes   = 1 << 20
)

var httpRequestSeq atomic.Uint64

func newHTTPRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "req-" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("req-%x-%x", time.Now().UnixNano(), httpRequestSeq.Add(1))
}

type luaHTTPServer struct {
	rt     *LuaRuntime
	vm     *lua.LState // Immutable identity of the VM that owns the routes.
	srv    *http.Server
	ln     net.Listener
	scheme string
	addr   string
	token  string

	routes    map[string]lua.LValue // "METHOD\x00/path" -> handler
	anyRoutes map[string]lua.LValue // "/path" -> ANY handler
	wsRoutes  map[string]lua.LValue // "/path" -> websocket handler
	paths     map[string]map[string]bool

	wsSubprotocols []string
	wsCompression  websocket.CompressionMode

	ctx     context.Context
	cancel  context.CancelFunc
	wsMu    sync.Mutex
	stopped bool // Guarded by wsMu together with wsConns.
	wsConns map[*luaWSSession]struct{}
}

// callbackAvailable is called with rt.mu held, before touching Lua values.
func (hs *luaHTTPServer) callbackAvailable() bool {
	hs.wsMu.Lock()
	defer hs.wsMu.Unlock()
	return !hs.stopped && hs.vm == hs.rt.L
}

func (hs *luaHTTPServer) stop(graceful bool) {
	hs.wsMu.Lock()
	if hs.stopped {
		hs.wsMu.Unlock()
		return
	}
	hs.stopped = true
	conns := make([]*luaWSSession, 0, len(hs.wsConns))
	for c := range hs.wsConns {
		conns = append(conns, c)
	}
	hs.wsConns = nil
	hs.wsMu.Unlock()
	hs.cancel()
	for _, c := range conns {
		c.closeNow()
	}
	if graceful {
		ctx, cancel := context.WithTimeout(context.Background(), httpStopTimeout)
		if err := hs.srv.Shutdown(ctx); err != nil {
			_ = hs.srv.Close()
		}
		cancel()
	} else {
		_ = hs.srv.Close()
	}
	if hs.rt != nil {
		hs.rt.httpMu.Lock()
		delete(hs.rt.httpServers, hs)
		hs.rt.httpMu.Unlock()
	}
}

// closeHTTPServers stops every server owned by the runtime. Graceful shutdown
// is used before taking the VM lock so active handlers can finish.
func (r *LuaRuntime) closeHTTPServers(graceful bool) {
	r.httpMu.Lock()
	servers := make([]*luaHTTPServer, 0, len(r.httpServers))
	for s := range r.httpServers {
		servers = append(servers, s)
	}
	r.httpMu.Unlock()
	for _, s := range servers {
		s.stop(graceful)
	}
}

func validHTTPToken(value string) bool {
	if value == "" || len(value) > 4096 {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func validHTTPHeaderName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			continue
		}
		switch r {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		}
		return false
	}
	return true
}

func validHTTPHeaderValue(value string) bool {
	if len(value) > 8192 {
		return false
	}
	for _, r := range value {
		if r == '\t' {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func parseHTTPRoute(key string) (method, path string, err error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", "", errors.New("route key is empty")
	}
	idx := strings.IndexAny(key, " \t")
	if idx <= 0 {
		return "", "", errors.New("route must be 'METHOD /path'")
	}
	method = strings.ToUpper(strings.TrimSpace(key[:idx]))
	path = strings.TrimSpace(key[idx+1:])
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions, "ANY":
	default:
		return "", "", fmt.Errorf("unsupported method %q", method)
	}
	if !strings.HasPrefix(path, "/") || len(path) > 1024 || strings.ContainsAny(path, "?#\r\n\t ") {
		return "", "", errors.New("route path must start with '/' and contain no query or whitespace")
	}
	return method, path, nil
}

func listenLoopback(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func listenPermissionSpecs(value any) ([]string, bool) {
	switch v := value.(type) {
	case bool:
		return nil, v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	case []string:
		return append([]string(nil), v...), true
	default:
		return nil, false
	}
}

func validListenSpec(spec string) bool {
	host, portText, err := net.SplitHostPort(strings.TrimSpace(spec))
	if err != nil || host == "" || strings.ContainsAny(host, "* \t\r\n") {
		return false
	}
	port, err := strconv.Atoi(portText)
	return err == nil && port >= 0 && port <= 65535
}

func listenAllowed(perms map[string]any, host string, port int) bool {
	raw, ok := perms["listen"]
	if !ok || raw == nil {
		return false
	}
	if b, ok := raw.(bool); ok {
		return b && listenLoopback(host)
	}
	specs, ok := listenPermissionSpecs(raw)
	if !ok {
		return false
	}
	for _, spec := range specs {
		h, pText, err := net.SplitHostPort(spec)
		if err != nil {
			continue
		}
		p, err := strconv.Atoi(pText)
		if err != nil || !strings.EqualFold(strings.TrimSpace(h), strings.TrimSpace(host)) {
			continue
		}
		if p == 0 {
			if port == 0 {
				return true
			}
			continue
		}
		if p == port {
			return true
		}
	}
	return false
}

func (r *LuaRuntime) httpServe(L *lua.LState) int {
	if !permissionGranted(r.man.Permissions, "listen") {
		L.RaiseError("permission denied: http.serve")
		return 0
	}
	opts, ok := L.Get(1).(*lua.LTable)
	if !ok || L.Get(1) == lua.LNil {
		L.RaiseError("http.serve: options table is required")
		return 0
	}
	host := "127.0.0.1"
	if v := opts.RawGetString("host"); v != nil && v != lua.LNil {
		s, ok := v.(lua.LString)
		if !ok || strings.TrimSpace(string(s)) == "" || strings.ContainsAny(string(s), "* \t\r\n") {
			L.RaiseError("http.serve: invalid host")
			return 0
		}
		host = strings.TrimSpace(string(s))
	}
	port := 0
	if v := opts.RawGetString("port"); v != nil && v != lua.LNil {
		n, ok := v.(lua.LNumber)
		if !ok || float64(int(n)) != float64(n) || n < 0 || n > 65535 {
			L.RaiseError("http.serve: invalid port")
			return 0
		}
		port = int(n)
	}
	if !listenAllowed(r.man.Permissions, host, port) {
		L.RaiseError("permission denied: http.serve(%s:%d)", host, port)
		return 0
	}
	token := ""
	if v := opts.RawGetString("token"); v != nil && v != lua.LNil {
		s, ok := v.(lua.LString)
		if !ok || (string(s) != "" && !validHTTPToken(string(s))) {
			L.RaiseError("http.serve: invalid token")
			return 0
		}
		token = string(s)
	}
	wsCompression := websocket.CompressionDisabled
	if v := opts.RawGetString("ws_compression"); v != nil && v != lua.LNil {
		s, ok := v.(lua.LString)
		if !ok {
			L.RaiseError("http.serve: invalid ws_compression")
			return 0
		}
		switch strings.ToLower(strings.TrimSpace(string(s))) {
		case "", "off":
		case "context":
			wsCompression = websocket.CompressionContextTakeover
		case "no-context":
			wsCompression = websocket.CompressionNoContextTakeover
		default:
			L.RaiseError("http.serve: ws_compression must be off, context or no-context")
			return 0
		}
	}
	var wsSubprotocols []string
	if v := opts.RawGetString("ws_subprotocols"); v != nil && v != lua.LNil {
		tbl, ok := v.(*lua.LTable)
		if !ok {
			L.RaiseError("http.serve: ws_subprotocols must be an array")
			return 0
		}
		count := 0
		var subErr string
		tbl.ForEach(func(k, val lua.LValue) {
			if subErr != "" {
				return
			}
			count++
			if count > 16 {
				subErr = "too many ws subprotocols"
				return
			}
			ps, ok := val.(lua.LString)
			if !ok || !validWSProtocol(string(ps)) {
				subErr = "invalid ws subprotocol"
				return
			}
			wsSubprotocols = append(wsSubprotocols, strings.TrimSpace(string(ps)))
		})
		if subErr != "" {
			L.RaiseError("http.serve: %s", subErr)
			return 0
		}
	}
	routesTable, routesOK := opts.RawGetString("routes").(*lua.LTable)
	wsTable, wsOK := opts.RawGetString("ws").(*lua.LTable)
	hs := &luaHTTPServer{
		vm: r.L,
		rt: r, scheme: "http", token: token,
		wsSubprotocols: wsSubprotocols, wsCompression: wsCompression,
		routes: map[string]lua.LValue{}, anyRoutes: map[string]lua.LValue{},
		wsRoutes: map[string]lua.LValue{}, paths: map[string]map[string]bool{},
		wsConns: map[*luaWSSession]struct{}{},
	}
	count := 0
	wsCount := 0
	var routeErr string
	if routesOK {
		routesTable.ForEach(func(k, v lua.LValue) {
			if routeErr != "" {
				return
			}
			ks, ok := k.(lua.LString)
			if !ok {
				routeErr = "route key must be a string"
				return
			}
			if _, ok := v.(*lua.LFunction); !ok {
				routeErr = "route handler must be a function"
				return
			}
			method, path, err := parseHTTPRoute(string(ks))
			if err != nil {
				routeErr = err.Error()
				return
			}
			count++
			if count > httpMaxRoutes {
				routeErr = "too many routes"
				return
			}
			if method == "ANY" {
				if _, exists := hs.anyRoutes[path]; exists {
					routeErr = "duplicate route"
					return
				}
				hs.anyRoutes[path] = v
			} else {
				key := method + "\x00" + path
				if _, exists := hs.routes[key]; exists {
					routeErr = "duplicate route"
					return
				}
				hs.routes[key] = v
			}
			if hs.paths[path] == nil {
				hs.paths[path] = map[string]bool{}
			}
			hs.paths[path][method] = true
		})
	}
	if wsOK {
		wsTable.ForEach(func(k, v lua.LValue) {
			if routeErr != "" {
				return
			}
			ks, ok := k.(lua.LString)
			if !ok {
				routeErr = "ws route key must be a string"
				return
			}
			if _, ok := v.(*lua.LFunction); !ok {
				routeErr = "ws handler must be a function"
				return
			}
			path := strings.TrimSpace(string(ks))
			if !strings.HasPrefix(path, "/") || len(path) > 1024 || strings.ContainsAny(path, "?#\r\n\t ") {
				routeErr = "ws route path must start with '/' and contain no query or whitespace"
				return
			}
			if _, exists := hs.wsRoutes[path]; exists {
				routeErr = "duplicate ws route"
				return
			}
			if _, exists := hs.paths[path]; exists {
				routeErr = "ws route conflicts with HTTP route"
				return
			}
			wsCount++
			if wsCount > httpMaxWSRoutes {
				routeErr = "too many ws routes"
				return
			}
			hs.wsRoutes[path] = v
		})
	}
	if routeErr != "" {
		L.RaiseError("http.serve: %s", routeErr)
		return 0
	}
	if count == 0 && wsCount == 0 {
		L.RaiseError("http.serve: at least one route or ws route is required")
		return 0
	}
	var tlsConfig *tls.Config
	if v := opts.RawGetString("tls"); v != nil && v != lua.LNil {
		tbl, ok := v.(*lua.LTable)
		if !ok {
			L.RaiseError("http.serve: tls must be a table")
			return 0
		}
		cert, _ := tbl.RawGetString("cert").(lua.LString)
		key, _ := tbl.RawGetString("key").(lua.LString)
		if strings.TrimSpace(string(cert)) == "" || strings.TrimSpace(string(key)) == "" {
			L.RaiseError("http.serve: tls.cert and tls.key are required")
			return 0
		}
		pair, err := tls.X509KeyPair([]byte(cert), []byte(key))
		if err != nil {
			L.RaiseError("http.serve: invalid TLS certificate or key")
			return 0
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
		hs.scheme = "https"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		L.RaiseError("http.serve: listen: %v", err)
		return 0
	}
	hs.ln = ln
	hs.addr = ln.Addr().String()
	if tlsConfig != nil {
		hs.ln = tls.NewListener(ln, tlsConfig)
	}
	hs.ctx, hs.cancel = context.WithCancel(context.Background())
	hs.srv = &http.Server{
		Handler:           hs,
		ReadHeaderTimeout: httpReadHeader,
		ReadTimeout:       httpReadTimeout,
		WriteTimeout:      httpWriteTimeout,
		IdleTimeout:       httpIdleTimeout,
		MaxHeaderBytes:    httpMaxHeaderBytes,
	}
	r.httpMu.Lock()
	if r.httpServers == nil {
		r.httpServers = map[*luaHTTPServer]struct{}{}
	}
	r.httpServers[hs] = struct{}{}
	r.httpMu.Unlock()
	go func() { _ = hs.srv.Serve(hs.ln) }()

	L.Push(r.httpServerTable(hs))
	return 1
}

func (r *LuaRuntime) httpServerTable(hs *luaHTTPServer) *lua.LTable {
	L := r.L
	out := L.NewTable()
	out.RawSetString("url", L.NewFunction(func(L *lua.LState) int {
		hostPart := hs.addr
		if h, _, err := net.SplitHostPort(hs.addr); err == nil && (h == "0.0.0.0" || h == "::") {
			_, p, _ := net.SplitHostPort(hs.addr)
			hostPart = net.JoinHostPort("127.0.0.1", p)
		}
		L.Push(lua.LString(hs.scheme + "://" + hostPart))
		return 1
	}))
	out.RawSetString("port", L.NewFunction(func(L *lua.LState) int {
		_, p, err := net.SplitHostPort(hs.addr)
		if err != nil {
			L.Push(lua.LNumber(0))
			return 1
		}
		n, _ := strconv.Atoi(p)
		L.Push(lua.LNumber(n))
		return 1
	}))
	out.RawSetString("stop", L.NewFunction(func(L *lua.LState) int {
		hs.stop(false)
		L.Push(lua.LTrue)
		return 1
	}))
	r.fenceTimerFunctions(out, false, false)
	return out
}

func (hs *luaHTTPServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	requestID := newHTTPRequestID()
	w.Header().Set("X-Request-ID", requestID)
	if hs.token != "" {
		provided := req.Header.Get("Authorization")
		expected := "Bearer " + hs.token
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}
	if wsHandler, ok := hs.wsRoutes[req.URL.Path]; ok {
		if req.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		hs.serveWebSocket(w, req, wsHandler, requestID, req.URL.Path)
		return
	}
	handler, allow := hs.match(req.Method, req.URL.Path)
	if handler == nil {
		if len(allow) > 0 {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, httpMaxRequestBytes+1))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(body) > httpMaxRequestBytes {
		http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	timeout := hs.rt.opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()

	hs.rt.mu.Lock()
	defer hs.rt.mu.Unlock()
	if !hs.callbackAvailable() {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	hs.rt.bindTimerCall()
	defer hs.rt.clearTimerCall()
	oldRequestID, oldRoute := hs.rt.requestID, hs.rt.route
	hs.rt.requestID, hs.rt.route = requestID, req.URL.Path
	defer func() { hs.rt.requestID, hs.rt.route = oldRequestID, oldRoute }()
	hs.rt.updateCallContext()
	L := hs.rt.L
	reqTable := L.NewTable()
	reqTable.RawSetString("request_id", lua.LString(requestID))
	reqTable.RawSetString("route", lua.LString(req.URL.Path))
	reqTable.RawSetString("method", lua.LString(req.Method))
	reqTable.RawSetString("path", lua.LString(req.URL.Path))
	reqTable.RawSetString("query", lua.LString(req.URL.RawQuery))
	headers := L.NewTable()
	for name, values := range req.Header {
		headers.RawSetString(strings.ToLower(name), lua.LString(strings.Join(values, ", ")))
	}
	reqTable.RawSetString("headers", headers)
	reqTable.RawSetString("body", lua.LString(string(body)))
	v, err := hs.rt.callFunction(ctx, handler, []lua.LValue{reqTable}, 1)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	status, respHeaders, respBody, err := luaHTTPResponse(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	for name, value := range respHeaders {
		w.Header().Set(name, value)
	}
	w.WriteHeader(status)
	if req.Method != http.MethodHead {
		if _, err := io.WriteString(w, respBody); err != nil {
			// Response headers are already sent; the client is gone.
			return
		}
	}
}

type luaWSAdapter struct {
	c *websocket.Conn
}

func (a luaWSAdapter) Read(ctx context.Context) (bool, []byte, error) {
	typ, data, err := a.c.Read(ctx)
	return typ == websocket.MessageText, data, err
}

func (a luaWSAdapter) Write(ctx context.Context, text bool, data []byte) error {
	typ := websocket.MessageBinary
	if text {
		typ = websocket.MessageText
	}
	return a.c.Write(ctx, typ, data)
}

func (a luaWSAdapter) Close(code int, reason string) error {
	return a.c.Close(websocket.StatusCode(code), reason)
}

func (a luaWSAdapter) CloseNow() error { return a.c.CloseNow() }

func (a luaWSAdapter) Subprotocol() string { return a.c.Subprotocol() }

func wsRequestPayload(req *http.Request, requestID, route string) map[string]any {
	headers := make(map[string]any, len(req.Header))
	for name, values := range req.Header {
		headers[strings.ToLower(name)] = strings.Join(values, ", ")
	}
	return map[string]any{
		"method": req.Method, "path": req.URL.Path, "query": req.URL.RawQuery,
		"headers": headers, "request_id": requestID, "route": route,
	}
}

func (hs *luaHTTPServer) wsCallEvent(event string, handler lua.LValue, session *luaWSSession, connTable **lua.LTable, payload map[string]any) error {
	r := hs.rt
	r.mu.Lock()
	defer r.mu.Unlock()
	if !hs.callbackAvailable() {
		return errors.New("runtime unavailable")
	}
	r.bindTimerCall()
	defer r.clearTimerCall()
	if *connTable == nil {
		*connTable = session.table(false)
	}
	oldRequestID, oldRoute := r.requestID, r.route
	r.requestID, r.route = session.requestID, session.route
	defer func() { r.requestID, r.route = oldRequestID, oldRoute }()
	r.updateCallContext()
	var p = lua.LNil
	if payload != nil {
		p = goToLua(r.L, payload, 0)
	}
	timeout := r.opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	_, err := r.callFunction(ctx, handler, []lua.LValue{lua.LString(event), *connTable, p}, 0)
	return err
}

func (hs *luaHTTPServer) serveWebSocket(w http.ResponseWriter, req *http.Request, handler lua.LValue, requestID, route string) {
	wsConn, err := websocket.Accept(w, req, &websocket.AcceptOptions{
		Subprotocols:    hs.wsSubprotocols,
		CompressionMode: hs.wsCompression,
	})
	if err != nil {
		return
	}
	wsConn.SetReadLimit(httpWSMessageBytes)
	session := &luaWSSession{
		rt: hs.rt, conn: luaWSAdapter{c: wsConn}, maxBytes: httpWSMessageBytes,
		requestID: requestID, route: route,
	}
	hs.wsMu.Lock()
	if hs.stopped {
		hs.wsMu.Unlock()
		_ = wsConn.CloseNow()
		return
	}
	if hs.wsConns == nil {
		hs.wsConns = map[*luaWSSession]struct{}{}
	}
	hs.wsConns[session] = struct{}{}
	hs.wsMu.Unlock()
	defer func() {
		hs.wsMu.Lock()
		delete(hs.wsConns, session)
		hs.wsMu.Unlock()
		_ = wsConn.CloseNow()
	}()
	var connTable *lua.LTable
	if err := hs.wsCallEvent("open", handler, session, &connTable, wsRequestPayload(req, requestID, route)); err != nil {
		_ = wsConn.Close(websocket.StatusInternalError, "handler error")
		return
	}
	for {
		typ, data, err := wsConn.Read(hs.ctx)
		if err != nil {
			code := int(websocket.CloseStatus(err))
			if code < 1000 || code > 4999 {
				code = 1006
			}
			if hs.ctx.Err() != nil {
				return
			}
			_ = hs.wsCallEvent("close", handler, session, &connTable, map[string]any{"code": code, "reason": ""})
			return
		}
		msgType := "binary"
		if typ == websocket.MessageText {
			msgType = "text"
		}
		if err := hs.wsCallEvent("message", handler, session, &connTable, map[string]any{"type": msgType, "data": string(data)}); err != nil {
			_ = wsConn.Close(websocket.StatusInternalError, "handler error")
			_ = hs.wsCallEvent("close", handler, session, &connTable, map[string]any{"code": int(websocket.StatusInternalError), "reason": "handler error"})
			return
		}
	}
}

func validWSProtocol(protocol string) bool {
	protocol = strings.TrimSpace(protocol)
	if protocol == "" || len(protocol) > 64 || strings.ContainsAny(protocol, " \t\r\n,") {
		return false
	}
	for _, r := range protocol {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

func (hs *luaHTTPServer) match(method, path string) (lua.LValue, []string) {
	if h, ok := hs.routes[method+"\x00"+path]; ok {
		return h, nil
	}
	if h, ok := hs.anyRoutes[path]; ok {
		return h, nil
	}
	methods, ok := hs.paths[path]
	if !ok {
		return nil, nil
	}
	allow := make([]string, 0, len(methods))
	for m := range methods {
		if m == "ANY" {
			allow = append(allow, "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS")
			continue
		}
		allow = append(allow, m)
	}
	sort.Strings(allow)
	return nil, allow
}

func luaHTTPResponse(v lua.LValue) (int, map[string]string, string, error) {
	if v == nil || v == lua.LNil {
		return http.StatusOK, nil, "", nil
	}
	tbl, ok := v.(*lua.LTable)
	if !ok {
		return 0, nil, "", errors.New("response must be a table")
	}
	status := http.StatusOK
	if sv := tbl.RawGetString("status"); sv != nil && sv != lua.LNil {
		n, ok := sv.(lua.LNumber)
		if !ok || float64(int(n)) != float64(n) || n < 100 || n > 599 {
			return 0, nil, "", errors.New("invalid status")
		}
		status = int(n)
	}
	body := ""
	if bv := tbl.RawGetString("body"); bv != nil && bv != lua.LNil {
		s, ok := bv.(lua.LString)
		if !ok || len(string(s)) > httpMaxResponseBytes {
			return 0, nil, "", errors.New("invalid body")
		}
		body = string(s)
	}
	headers := map[string]string{}
	if hv := tbl.RawGetString("headers"); hv != nil && hv != lua.LNil {
		ht, ok := hv.(*lua.LTable)
		if !ok {
			return 0, nil, "", errors.New("headers must be a table")
		}
		count := 0
		var herr error
		ht.ForEach(func(k, val lua.LValue) {
			if herr != nil {
				return
			}
			ks, ok := k.(lua.LString)
			if !ok || !validHTTPHeaderName(string(ks)) {
				herr = errors.New("invalid header name")
				return
			}
			vs, ok := val.(lua.LString)
			if !ok || !validHTTPHeaderValue(string(vs)) {
				herr = errors.New("invalid header value")
				return
			}
			count++
			if count > httpMaxHeaders {
				herr = errors.New("too many headers")
				return
			}
			headers[string(ks)] = string(vs)
		})
		if herr != nil {
			return 0, nil, "", herr
		}
	}
	return status, headers, body, nil
}

// EOF: "lua_http.go"
