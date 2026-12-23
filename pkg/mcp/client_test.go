// File: "client_test.go"

package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// TestHelperMCPProcess is a fake MCP stdio server invoked by tests.
func TestHelperMCPProcess(t *testing.T) {
	if os.Getenv("WE_MCP_HELPER") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	w := os.Stdout
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue // notification
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "serverInfo": map[string]any{"name": "fake", "version": "1.0"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{
				{"name": "echo", "description": "echo text", "inputSchema": map[string]any{"type": "object"}},
			}}
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			text := fmt.Sprint(p.Arguments["text"])
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": p.Name + ":" + text}}}
		default:
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32601,"message":"method not found"}}`+"\n", req.ID)
			continue
		}
		data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(req.ID), "result": result})
		_, _ = w.Write(append(data, '\n'))
	}
	os.Exit(0)
}

func TestStdioClientInitializeListCall(t *testing.T) {
	srv := Server{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestHelperMCPProcess"},
		Env:     map[string]string{"WE_MCP_HELPER": "1"},
	}
	c, err := StartClient(srv)
	if err != nil || c == nil {
		t.Fatalf("StartClient (stdio) = %v, %v; want non-nil client and no error", c, err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	ctx := context.Background()
	info, err := c.Initialize(ctx)
	if err != nil || info.ServerName != "fake" || info.ProtocolVersion != "2024-11-05" {
		t.Fatalf("Initialize = %+v err=%v", info, err)
	}
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("ListTools = %+v err=%v", tools, err)
	}
	res, err := c.CallTool(ctx, "echo", map[string]any{"text": "hello"})
	if err != nil || res.IsError || res.Text() != "echo:hello" {
		t.Fatalf("CallTool = %+v err=%v", res, err)
	}
}

func TestStartClientStartupError(t *testing.T) {
	for _, tc := range []struct {
		name   string
		server Server
	}{
		{name: "stdio", server: Server{}},
		{name: "http", server: Server{URL: "ws://example.test/mcp"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := StartClient(tc.server)
			if client != nil || err == nil {
				t.Errorf("StartClient = %#v, %v; want nil Client and a startup error", client, err)
			}
		})
	}
}

// EOF: "client_test.go"

func TestHTTPClientInitializeListCall(t *testing.T) {
	var mu sync.Mutex
	var sessionSeen []string
	var authSeen []string
	initialized := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		mu.Lock()
		authSeen = append(authSeen, r.Header.Get("Authorization"))
		sessionSeen = append(sessionSeen, r.Header.Get("Mcp-Session-Id"))
		mu.Unlock()
		if len(req.ID) == 0 || string(req.ID) == "null" {
			if req.Method == "notifications/initialized" {
				mu.Lock()
				initialized = true
				mu.Unlock()
			}
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "initialize" {
			w.Header().Set("Mcp-Session-Id", "sess-1")
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "serverInfo": map[string]any{"name": "httpmock", "version": "1.0"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{"name": "echo", "description": "echo"}}}
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": p.Name + ":" + fmt.Sprint(p.Arguments["text"])}}}
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(req.ID), "result": result}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()
	c, err := StartHTTP(Server{URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer token"}})
	if err != nil {
		t.Fatalf("StartHTTP: %v", err)
	}
	defer func() { _ = c.Close() }()
	ctx := context.Background()
	info, err := c.Initialize(ctx)
	if err != nil || info.ServerName != "httpmock" || info.ProtocolVersion != "2024-11-05" {
		t.Fatalf("Initialize = %+v err=%v", info, err)
	}
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("ListTools = %+v err=%v", tools, err)
	}
	res, err := c.CallTool(ctx, "echo", map[string]any{"text": "hi"})
	if err != nil || res.Text() != "echo:hi" {
		t.Fatalf("CallTool = %+v err=%v", res, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !initialized {
		t.Errorf("notifications/initialized not sent")
	}
	if len(sessionSeen) < 4 || sessionSeen[0] != "" || sessionSeen[len(sessionSeen)-1] != "sess-1" {
		t.Errorf("session header sequence = %v", sessionSeen)
	}
	for _, a := range authSeen {
		if a != "Bearer token" {
			t.Errorf("authorization header = %q", a)
		}
	}
}

func TestHTTPClientSSEAndStatusError(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &req)
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("secret-leak-should-not-appear"))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n")
		_, _ = fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":{\"tools\":[{\"name\":\"sse-tool\"}]}}\n\n", string(req.ID))
	}))
	defer srv.Close()
	c, err := StartHTTP(Server{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.ListTools(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected HTTP 401 error, got %v", err)
	}
	if _, err := c.ListTools(context.Background()); err != nil {
		t.Fatalf("SSE ListTools: %v", err)
	}
}
