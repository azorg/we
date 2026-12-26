// File: "lua_http_test.go"

package ext

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const httpProbeScript = `
local server = nil
function invoke(name, args)
  if name == "start" then
    server = we.http.serve({
      host = args.host or "127.0.0.1",
      port = args.port or 0,
      token = args.token or "",
      tls = args.tls,
      routes = {
        ["GET /health"] = function(req)
          return {status = 200, headers = {["X-Probe"] = "yes", ["Content-Type"] = "text/plain"},
            body = "ok:" .. req.method .. ":" .. req.path .. ":" .. req.query .. ":" .. (req.headers["x-custom"] or "")}
        end,
        ["POST /hook"] = function(req) return {status = 201, body = req.body} end,
        ["GET /error"] = function(req) error("private detail") end,
        ["GET /bad-response"] = function(req) return "nope" end,
        ["GET /id"] = function(req)
          return {status = 200, body = req.request_id .. "|" .. req.route .. "|" .. ctx.request_id .. "|" .. ctx.route}
        end,
      },
    })
    return {url = server:url(), port = server:port()}
  elseif name == "stop" then
    return server:stop()
  end
end
`

func TestLuaHTTPServe(t *testing.T) {
	dir, m := makeLuaExt(t, httpProbeScript)
	m.Permissions = map[string]any{"listen": true}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "start", map[string]any{"token": "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	var start map[string]any
	if err := json.Unmarshal(raw, &start); err != nil {
		t.Fatal(err)
	}
	base, _ := start["url"].(string)
	if !strings.HasPrefix(base, "http://127.0.0.1:") || start["port"].(float64) <= 0 {
		t.Fatalf("server start = %#v", start)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	do := func(method, path, token, body string, headers map[string]string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp, string(data)
	}
	if resp, _ := do("GET", "/health", "", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", resp.StatusCode)
	}
	if resp, _ := do("GET", "/health", "wrong", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d", resp.StatusCode)
	}
	resp, body := do("GET", "/health?x=1", "s3cret", "", map[string]string{"X-Custom": "hi"})
	if resp.StatusCode != 200 || resp.Header.Get("X-Probe") != "yes" || body != "ok:GET:/health:x=1:hi" {
		t.Fatalf("health = %d %q %q", resp.StatusCode, resp.Header.Get("X-Probe"), body)
	}
	if resp, body := do("POST", "/hook", "s3cret", "ping", nil); resp.StatusCode != 201 || body != "ping" {
		t.Fatalf("hook = %d %q", resp.StatusCode, body)
	}
	if resp, _ := do("GET", "/hook", "s3cret", "", nil); resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "POST" {
		t.Fatalf("method not allowed = %d allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}
	if resp, _ := do("GET", "/missing", "s3cret", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing status = %d", resp.StatusCode)
	}
	if resp, body := do("GET", "/error", "s3cret", "", nil); resp.StatusCode != http.StatusInternalServerError || strings.Contains(body, "private detail") {
		t.Fatalf("handler error = %d %q", resp.StatusCode, body)
	}
	if resp, _ := do("GET", "/bad-response", "s3cret", "", nil); resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("bad response status = %d", resp.StatusCode)
	}
	resp, body = do("GET", "/id?x=1", "s3cret", "", nil)
	id := resp.Header.Get("X-Request-ID")
	parts := strings.Split(body, "|")
	if resp.StatusCode != 200 || !strings.HasPrefix(id, "req-") || len(parts) != 4 ||
		parts[0] != id || parts[1] != "/id" || parts[2] != id || parts[3] != "/id" {
		t.Fatalf("request id response = %d header=%q body=%q", resp.StatusCode, id, body)
	}
	if resp, _ := do("POST", "/hook", "s3cret", strings.Repeat("x", httpMaxRequestBytes+1), nil); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d", resp.StatusCode)
	}
	stopped, err := rt.Invoke(context.Background(), "stop", nil)
	if err != nil || string(stopped) != "true" {
		t.Fatalf("stop = %s err=%v", stopped, err)
	}
	if _, err := client.Get(base + "/health"); err == nil {
		t.Fatal("server still accepts requests after stop")
	}
}

func TestLuaHTTPServePermissions(t *testing.T) {
	dir, m := makeLuaExt(t, httpProbeScript)
	m.Permissions = map[string]any{}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if _, err := rt.Invoke(context.Background(), "start", map[string]any{}); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("no-listen error = %v", err)
	}

	dir2, m2 := makeLuaExt(t, httpProbeScript)
	m2.Permissions = map[string]any{"listen": true}
	rt2, err := StartLua(dir2, m2, LuaOptions{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "start", map[string]any{"host": "0.0.0.0"}); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("wildcard host error = %v", err)
	}

	dir3, m3 := makeLuaExt(t, httpProbeScript)
	m3.Permissions = map[string]any{"listen": []any{"127.0.0.1:0"}}
	rt3, err := StartLua(dir3, m3, LuaOptions{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt3.Close()
	if _, err := rt3.Invoke(context.Background(), "start", map[string]any{"port": 0}); err != nil {
		t.Fatalf("listed listen failed: %v", err)
	}
	if _, err := rt3.Invoke(context.Background(), "start", map[string]any{"port": 12345}); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("unlisted port error = %v", err)
	}
	if _, err := rt3.Invoke(context.Background(), "stop", nil); err != nil {
		t.Fatal(err)
	}
}

func TestLuaHTTPServeShutdownAndTLS(t *testing.T) {
	certPEM, keyPEM := testSelfSignedCert(t)
	dir, m := makeLuaExt(t, httpProbeScript)
	m.Permissions = map[string]any{"listen": []any{"127.0.0.1:0"}}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := rt.Invoke(context.Background(), "start", map[string]any{
		"port": 0,
		"tls":  map[string]any{"cert": string(certPEM), "key": string(keyPEM)},
	})
	if err != nil {
		t.Fatal(err)
	}
	var start map[string]any
	if err := json.Unmarshal(raw, &start); err != nil {
		t.Fatal(err)
	}
	base, _ := start["url"].(string)
	if !strings.HasPrefix(base, "https://127.0.0.1:") {
		t.Fatalf("tls url = %q", base)
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Get(base + "/health")
	if err != nil {
		t.Fatalf("https request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("https status = %d", resp.StatusCode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	if err := rt.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := (&http.Client{Timeout: time.Second}).Get(strings.Replace(base, "https://", "http://", 1) + "/health"); err == nil {
		t.Fatal("server still accepts requests after Shutdown")
	}
}

func testSelfSignedCert(t *testing.T) ([]byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}

func TestValidateListenPermission(t *testing.T) {
	base := Manifest{
		Name: "listencheck", Version: "1.0.0", APIVersion: "1", Runtime: "lua",
		Description: "listen validation", Entry: "main.lua",
	}
	valid := []any{true, false, []any{"127.0.0.1:0", "0.0.0.0:8080", "[::1]:9000"}}
	for _, value := range valid {
		m := base
		m.Permissions = map[string]any{"listen": value}
		if ds := Validate(m); len(ds) != 0 {
			t.Errorf("listen %#v diagnostics = %+v", value, ds)
		}
	}
	invalid := []any{"127.0.0.1:0", []any{"127.0.0.1"}, []any{"*:80"}, []any{"127.0.0.1:99999"}, []any{1}}
	for _, value := range invalid {
		m := base
		m.Permissions = map[string]any{"listen": value}
		if ds := Validate(m); len(ds) == 0 {
			t.Errorf("listen %#v accepted", value)
		}
	}
}

type gatedLuaHTTPBody struct {
	started chan struct{}
	resume  chan struct{}
}

func (b gatedLuaHTTPBody) Read([]byte) (int, error) {
	close(b.started)
	<-b.resume
	return 0, io.EOF
}

func (b gatedLuaHTTPBody) Close() error { return nil }

func TestLuaHTTPCallbacksRejectStaleVM(t *testing.T) {
	for _, action := range []string{"reload", "unload", "stop"} {
		t.Run(action, func(t *testing.T) {
			dir, m := makeLuaExt(t, `
local timer = we.session.timer
local server
local function handler()
  assert(timer.after(60000, function() end))
  return {status=200, body="ran"}
end
function invoke(name)
  if name == "start" then
    server = we.http.serve({routes={["POST /http"]=handler}, ws={["/ws"]=handler}})
    return true
  elseif name == "stop" then
    return server:stop()
  end
  return handler().body
end`)
			m.Permissions["listen"] = true
			m.Permissions[luaTimerPermission] = true
			h := timerTestHost()
			defer h.Close()
			h.SetScope("session", "branch", dir, true)
			h.SetGrant(m.Name, true)
			r := startTimerTest(t, h, dir, m, LuaOptions{})
			defer r.Close()
			if raw, err := r.Invoke(t.Context(), "start", nil); err != nil || string(raw) != "true" {
				t.Fatalf("server start: %s %v", raw, err)
			}
			var old *luaHTTPServer
			for s := range r.httpServers {
				old = s
			}
			if old == nil {
				t.Fatal("missing server")
			}
			// Hold a matched HTTP request in body IO and a captured WS event at
			// the dispatch boundary, then release both only after cutover.
			body := gatedLuaHTTPBody{make(chan struct{}), make(chan struct{})}
			req := httptest.NewRequest(http.MethodPost, "/http", body)
			resp := httptest.NewRecorder()
			httpDone := make(chan struct{})
			go func() {
				defer close(httpDone)
				old.ServeHTTP(resp, req)
			}()
			wsReady := make(chan struct{})
			wsDone := make(chan error, 1)
			go func() {
				handler := old.wsRoutes["/ws"]
				close(wsReady)
				<-body.resume
				var connTable *lua.LTable
				wsDone <- old.wsCallEvent("message", handler, &luaWSSession{}, &connTable, nil)
			}()
			<-body.started
			<-wsReady
			var cutoverErr error
			switch action {
			case "reload":
				cutoverErr = r.Reload(t.Context())
			case "unload":
				r.Close()
			case "stop":
				_, cutoverErr = r.Invoke(t.Context(), "stop", nil)
			}
			close(body.resume)
			<-httpDone
			wsErr := <-wsDone
			if cutoverErr != nil {
				t.Fatal(cutoverErr)
			}
			if live, ready := timerCounts(h.scheduler); live != 0 || ready != 0 || resp.Code != http.StatusServiceUnavailable || wsErr == nil {
				t.Fatalf("stale dispatch: jobs=%d ready=%d HTTP=%d WS=%v", live, ready, resp.Code, wsErr)
			}
			if len(r.httpServers) != 0 || len(old.wsConns) != 0 {
				t.Fatal("stopped server or WebSocket retained")
			}
			if action == "reload" {
				if out, err := r.Invoke(t.Context(), "fresh", nil); err != nil || string(out) != `"ran"` {
					t.Fatalf("fresh VM lost timer authority: %s %v", out, err)
				}
			}
		})
	}
}

// EOF: "lua_http_test.go"
