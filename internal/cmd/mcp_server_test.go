//go:build we_firefox_mcp

// File: "mcp_server_test.go"

package cmd

import (
	"os"
	"strings"
	"testing"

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

// EOF: "mcp_server_test.go"
