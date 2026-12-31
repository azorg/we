// File: "extensions_windows_test.go"

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/mcp"
)

// windowsIndexProvider is a minimal index provider for the MCP stdio probe.
type windowsIndexProvider struct{}

// Decl returns the provider declaration used by the stdio probe.
func (windowsIndexProvider) Decl() idxsvc.Decl {
	return idxsvc.Decl{
		ID:        "win",
		Contract:  idxsvc.ContractVersion,
		Languages: map[string][]string{"go": {"go"}},
		Kinds:     []string{"function"},
		Actions:   []string{"query", "status"},
	}
}

// Call answers one contract operation with a fixed probe record.
func (windowsIndexProvider) Call(_ context.Context, op string, params map[string]any) (json.RawMessage, error) {
	if op == "status" {
		return json.RawMessage(`{"status":"complete","state":"fresh","files":1,"records":1,"contract-version":1}`), nil
	}
	query, _ := params["query"].(string)
	raw, err := json.Marshal(map[string]any{
		"status":    idxsvc.StatusComplete,
		"records":   []idxsvc.Record{{Path: "probe.go", Start: 2, End: 2, Kind: "function", Name: query}},
		"truncated": false,
	})
	return raw, err
}

func TestWindowsLuaExtension(t *testing.T) {
	dir, err := ext.New(filepath.Join(t.TempDir(), "Мои расширения"), "greeting", "lua")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ext.LoadManifest(ext.ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	const script = "function invoke(name, args)\r\n  return name .. ': ' .. args.text\r\nend\r\n"
	if err := os.WriteFile(filepath.Join(dir, m.Entry), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	rt, err := ext.StartLua(dir, m, ext.LuaOptions{WorkDir: dir, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(t.Context(), "echo", map[string]any{"text": "Привет, мир!"})
	if err != nil {
		t.Fatal(err)
	}
	var got string
	if err := json.Unmarshal(raw, &got); err != nil || got != "echo: Привет, мир!" {
		t.Fatalf("Invoke returned %s, decode error: %v", raw, err)
	}
}

func TestWindowsMCPFixture(t *testing.T) {
	if len(os.Args) != 4 || os.Args[2] != "we-mcp-fixture" {
		t.Skip("child process only")
	}
	reg := idxsvc.NewRegistry(idxsvc.Options{})
	if err := reg.Add(windowsIndexProvider{}); err != nil {
		t.Fatal(err)
	}
	if err := idxsvc.ServeMCP(t.Context(), reg, "fixture", os.Stdin, os.Stdout); err != nil {
		t.Fatal(err)
	}
	os.Exit(0) // Keep the test runner's PASS line off the protocol stream.
}

func TestWindowsMCPStdio(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "Тест MCP")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.StartStdio(mcp.Server{
		Command: exe,
		Args:    []string{"-test.run=^TestWindowsMCPFixture$", "we-mcp-fixture", root},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	info, err := client.Initialize(ctx)
	if err != nil || info.ServerName != "we-idx" {
		t.Fatalf("Initialize: %+v, %v", info, err)
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name != "symbol" {
			continue
		}
		res, err := client.CallTool(ctx, tool.Name, map[string]any{"name": "Пример"})
		if err != nil || res.IsError || !strings.Contains(res.Text(), "probe.go:2") {
			t.Fatalf("CallTool: %+v, %v", res, err)
		}
		return
	}
	t.Fatal("symbol tool not advertised")
}

// EOF: "extensions_windows_test.go"
