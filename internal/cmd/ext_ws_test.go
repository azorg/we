// File: "ext_ws_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/azorg/we/internal/tools"
)

func TestHostWSDialAndNetAsk(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "")
	var mu sync.Mutex
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		mu.Unlock()
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			Subprotocols:    []string{"chat"},
			CompressionMode: websocket.CompressionContextTakeover,
		})
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		for {
			typ, data, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			if string(data) == "ping" {
				_ = conn.Write(context.Background(), websocket.MessageText, []byte("pong"))
			} else {
				_ = conn.Write(context.Background(), typ, data)
			}
		}
	}))
	defer srv.Close()
	wsBase := strings.Replace(srv.URL, "http://", "ws://", 1)

	script := `
function register()
  return {tools={{name="wsprobe", description="ws probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  local conn = we.ws.connect(args.url, {
    headers = {Authorization = "Bearer abc"},
    subprotocols = {"chat"},
    compression = "context",
    timeout_ms = 1000,
    max_bytes = 6400,
  })
  local sub = conn:subprotocol()
  conn:send("ping")
  local msg = conn:receive({timeout_ms = 1000})
  conn:send(string.rep("z", 5000))
  local big = conn:receive({timeout_ms = 1000})
  conn:close(1000, "done")
  return {type = msg.type, data = msg.data, sub = sub, big = #big.data}
end
`
	manifest := `name: wsprobe
version: 0.1.0
api_version: "1"
runtime: lua
description: websocket probe
entry: main.lua
permissions:
  net: [127.0.0.1]
`
	extDir := writeExtFiles(t, t.TempDir(), "wsprobe", manifest, script)
	host := newExtHost(t.TempDir(), false, 2*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, t.TempDir(), false, []string{extDir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, _ := reg.Get("wsprobe")
	input, _ := json.Marshal(map[string]any{"url": wsBase + "/app"})
	callRes, err := tool.Handler(context.Background(), t.TempDir(), input, tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("ws probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatal(err)
	}
	if out["data"] != "pong" || out["type"] != "text" || out["sub"] != "chat" || out["big"] != float64(5000) {
		t.Fatalf("ws result = %#v", out)
	}
	mu.Lock()
	auth := gotAuth
	mu.Unlock()
	if auth != "Bearer abc" {
		t.Fatalf("authorization header = %q", auth)
	}

	// Unlisted host with net-ask uses one interactive confirmation.
	askManifest := strings.Replace(manifest, "  net: [127.0.0.1]", "  net-ask: true", 1)
	askDir := writeExtFiles(t, t.TempDir(), "wsask", askManifest, script)
	ui := &netAskUI{allow: true}
	hostAsk := newExtHost(t.TempDir(), false, 2*time.Second, ui)
	regAsk := tools.NewRegistry()
	resAsk, err := registerExtensionToolsFullHost(regAsk, t.TempDir(), false, []string{askDir}, true, 2*time.Second, hostAsk)
	if err != nil {
		t.Fatal(err)
	}
	defer resAsk.cleanup()
	toolAsk, _ := regAsk.Get("wsprobe")
	for i := 0; i < 2; i++ {
		callRes, err := toolAsk.Handler(context.Background(), t.TempDir(), input, tools.StrictPolicy())
		if err != nil || callRes.IsError {
			t.Fatalf("ws ask call %d = %+v err=%v", i, callRes, err)
		}
	}
	ui.mu.Lock()
	prompts := len(ui.titles)
	title := ""
	if prompts > 0 {
		title = ui.titles[0]
	}
	ui.mu.Unlock()
	if prompts != 1 || !strings.Contains(title, "wsprobe") || !strings.Contains(title, "127.0.0.1") {
		t.Fatalf("prompts=%d title=%q", prompts, title)
	}

	// Denied confirmation fails the connection.
	denyUI := &netAskUI{allow: false}
	hostDeny := newExtHost(t.TempDir(), false, 2*time.Second, denyUI)
	regDeny := tools.NewRegistry()
	resDeny, err := registerExtensionToolsFullHost(regDeny, t.TempDir(), false, []string{askDir}, true, 2*time.Second, hostDeny)
	if err != nil {
		t.Fatal(err)
	}
	defer resDeny.cleanup()
	toolDeny, _ := regDeny.Get("wsprobe")
	denied, _ := toolDeny.Handler(context.Background(), t.TempDir(), input, tools.StrictPolicy())
	if !denied.IsError || !strings.Contains(denied.Output, "denied") {
		t.Fatalf("denied = %+v", denied)
	}
}

func TestHostWSDialTLSAndLimits(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		_, _, _ = conn.Read(context.Background())
		_ = conn.Write(context.Background(), websocket.MessageText, []byte(strings.Repeat("x", 100)))
	}))
	defer srv.Close()
	wsURL := strings.Replace(srv.URL, "https://", "wss://", 1)

	script := `
function register()
  return {tools={{name="wsprobe", description="ws probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  local conn = we.ws.connect(args.url, {
    timeout_ms = 1000,
    max_bytes = tonumber(args.max or "1024"),
    compression = args.compression or "off",
    tls = {insecure = args.insecure == true},
  })
  conn:send("go")
  local msg = conn:receive({timeout_ms = 1000})
  conn:close(1000, "")
  return {data = msg.data}
end
`
	manifest := `name: wstls
version: 0.1.0
api_version: "1"
runtime: lua
description: websocket tls probe
entry: main.lua
permissions:
  net: [127.0.0.1]
`
	extDir := writeExtFiles(t, t.TempDir(), "wstls", manifest, script)
	host := newExtHost(t.TempDir(), false, 2*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, t.TempDir(), false, []string{extDir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, _ := reg.Get("wsprobe")
	call := func(args map[string]any) (string, bool) {
		in, _ := json.Marshal(args)
		r, err := tool.Handler(context.Background(), t.TempDir(), in, tools.StrictPolicy())
		if err != nil {
			t.Fatal(err)
		}
		return r.Output, r.IsError
	}
	if out, isErr := call(map[string]any{"url": wsURL, "insecure": false}); !isErr {
		t.Fatalf("untrusted TLS accepted: %s", out)
	}
	if out, isErr := call(map[string]any{"url": wsURL, "insecure": true, "max": 10}); !isErr {
		t.Fatalf("oversized message accepted: %s", out)
	}
	if out, isErr := call(map[string]any{"url": wsURL, "insecure": true, "compression": "zstd"}); !isErr || !strings.Contains(out, "compression must be") {
		t.Fatalf("invalid compression = %s err=%v", out, isErr)
	}
	out, isErr := call(map[string]any{"url": wsURL, "insecure": true, "compression": "no-context", "max": 1024})
	if isErr || !strings.Contains(out, strings.Repeat("x", 100)) {
		t.Fatalf("TLS ws = %s err=%v", out, isErr)
	}
}

// EOF: "ext_ws_test.go"
