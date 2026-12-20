// File: "mcp_server_test.go"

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

func TestMcpServerHelpAndUsage(t *testing.T) {
	code, out, errOut := runMain(t, "mcp-server", "--help")
	if code != 0 || errOut != "" {
		t.Fatalf("mcp-server --help: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"we mcp-server firefox", "Description:", "browser_snapshot", "WebDriver BiDi", "--port", "Examples:"} {
		if !strings.Contains(out, want) {
			t.Errorf("mcp-server --help missing %q: %s", want, out)
		}
	}
	assertHelpLineWidth(t, "mcp-server --help", out, 80)
	code, out, errOut = runMain(t, "help", "mcp-server")
	if code != 0 || !strings.Contains(out, "we mcp-server firefox") {
		t.Fatalf("help mcp-server: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "mcp-server", "firefox", "-h")
	if code != 0 || !strings.Contains(out, "Usage:") || !strings.Contains(out, "-port") {
		t.Fatalf("mcp-server firefox -h: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMain(t, "mcp-server")
	if code != 2 || !strings.Contains(errOut, "usage:") {
		t.Fatalf("mcp-server without name: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "mcp-server", "nope")
	if code != 2 || !strings.Contains(errOut, "unknown built-in server") {
		t.Fatalf("mcp-server nope: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "mcp-server", "firefox", "--headless", "--visible")
	if code != 2 || !strings.Contains(errOut, "cannot be combined") {
		t.Fatalf("headless+visible: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "mcp-server", "firefox", "--port", "70000")
	if code != 2 || !strings.Contains(errOut, "--port") {
		t.Fatalf("bad port: code=%d err=%q", code, errOut)
	}
}

func TestConfigMCPAddBuiltinFirefox(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	code, out, errOut := runMain(t, "config", "mcp", "add", "--builtin", "firefox", "--exposure", "direct")
	if code != 0 {
		t.Fatalf("add builtin: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := mcp.Load(mcp.GlobalPath(agentDir))
	if err != nil {
		t.Fatal(err)
	}
	srv, ok := cfg.Servers["firefox"]
	if !ok {
		t.Fatalf("firefox server missing: %+v", cfg.Servers)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if srv.Command != exe || len(srv.Args) != 2 || srv.Args[0] != "mcp-server" || srv.Args[1] != "firefox" {
		t.Fatalf("builtin server = %+v, want command=%q args=[mcp-server firefox]", srv, exe)
	}
	code, _, errOut = runMain(t, "config", "mcp", "add", "bad", "--builtin", "nope")
	if code != 2 || !strings.Contains(errOut, "unknown built-in server") {
		t.Fatalf("unknown builtin: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "config", "mcp", "add", "bad", "--builtin", "firefox", "--command", "x")
	if code != 2 || !strings.Contains(errOut, "cannot be combined") {
		t.Fatalf("builtin+command: code=%d err=%q", code, errOut)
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

// EOF: "mcp_server_test.go"
