// File: "mcp_extension_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/mcp"
)

func TestBuiltinMCPServerNotInWe(t *testing.T) {
	if _, ok := builtinApplets()["mcp-server"]; ok {
		t.Fatal("built-in mcp-server applet must not be registered")
	}
	code, _, errOut := runMain(t, "help", "mcp-server")
	if code != 2 || !strings.Contains(errOut, "unknown command") {
		t.Fatalf("help mcp-server: code=%d err=%q", code, errOut)
	}
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	code, _, errOut = runMain(t, "config", "mcp", "add", "--builtin", "firefox")
	if code != 2 || !strings.Contains(errOut, "builtin") {
		t.Fatalf("config mcp add --builtin: code=%d err=%q", code, errOut)
	}
}

func writeMCPExtension(t *testing.T, root, name, serverName, command string, args []string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "name: " + name + "\nversion: 0.1.0\napi_version: \"1\"\nruntime: mcp\n" +
		"description:\n  en: test mcp extension\n  ru: тестовое mcp-расширение\nentry: mcp.yaml\npermissions: {}\nprovides: {}\n"
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := mcp.Config{Servers: map[string]mcp.Server{
		serverName: {Command: command, Args: args},
	}}
	if err := mcp.Save(filepath.Join(dir, "mcp.yaml"), cfg); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExtensionMCPConfigLoadingAndPrecedence(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeMCPExtension(t, filepath.Join(agentDir, "ext"), "firefox", "mock", "python3", []string{"user.py"})
	writeMCPExtension(t, filepath.Join(ws, ".we", "ext"), "proj", "proj", "python3", []string{"proj.py"})

	cfg, warnings, err := effectiveMCPForToolsTrustedOptions(ws, false, false)
	if err != nil {
		t.Fatalf("effective untrusted: %v (warnings=%v)", err, warnings)
	}
	if _, ok := cfg.Servers["mock"]; !ok {
		t.Fatalf("user extension MCP server missing: %+v warnings=%v", cfg.Servers, warnings)
	}
	if _, ok := cfg.Servers["proj"]; ok {
		t.Fatalf("untrusted project extension MCP server loaded: %+v", cfg.Servers)
	}
	cfg, _, err = effectiveMCPForToolsTrustedOptions(ws, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Servers["proj"]; !ok {
		t.Fatalf("trusted project extension MCP server missing: %+v", cfg.Servers)
	}
	cfg, _, err = effectiveMCPForToolsTrustedOptions(ws, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("--no-extensions still loaded extension MCP servers: %+v", cfg.Servers)
	}

	// Explicit user mcp.yaml overrides the extension-provided server.
	if err := mcp.Save(mcp.GlobalPath(agentDir), mcp.Config{Servers: map[string]mcp.Server{
		"mock": {Command: "override"},
	}}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = effectiveMCPForToolsTrustedOptions(ws, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Servers["mock"].Command != "override" {
		t.Fatalf("explicit config did not override extension: %+v", cfg.Servers["mock"])
	}

	if err := ext.SetEnabled(agentDir, "firefox", false); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = effectiveMCPForToolsTrustedOptions(ws, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Servers["mock"].Command != "override" {
		t.Fatalf("disabled extension changed explicit config: %+v", cfg.Servers["mock"])
	}
}

func TestRegisterMCPToolsFromExtension(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	script := writeMockMCPServer(t, agentDir, "extmcp")
	writeMCPExtension(t, filepath.Join(agentDir, "ext"), "firefox", "mock", "python3", []string{script, "ext"})
	reg := tools.NewRegistry()
	cleanup, warnings, err := registerMCPToolsWithOptions(reg, ws, false, false)
	if err != nil {
		t.Fatalf("register: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	tool, ok := reg.Get("mcp__mock__echo")
	if !ok {
		t.Fatalf("extension MCP tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	res, err := tool.Handler(context.Background(), ws, json.RawMessage(`{"text":"hi"}`), tools.StrictPolicy())
	if err != nil || res.IsError || res.Output != "ext:hi" {
		t.Fatalf("extension MCP call = %+v err=%v", res, err)
	}
	cleanup()
	reg = tools.NewRegistry()
	cleanup, warnings, err = registerMCPToolsWithOptions(reg, ws, false, true)
	if err != nil {
		t.Fatalf("register no-extensions: %v", err)
	}
	defer cleanup()
	if _, ok := reg.Get("mcp__mock__echo"); ok {
		t.Fatalf("--no-extensions registered extension MCP tool: %v warnings=%v", reg.SortedNames(), warnings)
	}
}

// EOF: "mcp_extension_test.go"
