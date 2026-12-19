// File: "client_test.go"

package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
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
	c, err := StartStdio(srv)
	if err != nil {
		t.Fatalf("StartStdio: %v", err)
	}
	defer c.Close()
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

// EOF: "client_test.go"
