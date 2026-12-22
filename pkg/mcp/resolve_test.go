// File: "resolve_test.go"

package mcp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeTestExe(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestResolveCommandKeepsExplicitPaths(t *testing.T) {
	for _, cmd := range []string{"/bin/echo", "./we-mcp-tool", "sub/we-mcp-tool", ""} {
		if got := ResolveCommand(cmd); got != cmd {
			t.Fatalf("ResolveCommand(%q) = %q, want unchanged", cmd, got)
		}
	}
}

func TestResolveCommandPrefersPATH(t *testing.T) {
	pathDir := t.TempDir()
	writeTestExe(t, filepath.Join(pathDir, "we-mcp-pathtool"), "#!/bin/sh\nexit 0\n")
	writeTestExe(t, filepath.Join(t.TempDir(), "mcp", "we-mcp-pathtool"), "#!/bin/sh\nexit 0\n")
	agent := t.TempDir()
	writeTestExe(t, filepath.Join(agent, "mcp", "we-mcp-pathtool"), "#!/bin/sh\nexit 0\n")
	t.Setenv("PATH", pathDir)
	t.Setenv("WE_AGENT_DIR", agent)
	want := filepath.Join(pathDir, "we-mcp-pathtool")
	if got := ResolveCommand("we-mcp-pathtool"); got != want {
		t.Fatalf("ResolveCommand = %q, want %q", got, want)
	}
}

func TestResolveCommandUsesUserMCPDir(t *testing.T) {
	agent := t.TempDir()
	want := filepath.Join(agent, "mcp", "we-mcp-usertool")
	writeTestExe(t, want, "#!/bin/sh\nexit 0\n")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WE_AGENT_DIR", agent)
	if got := ResolveCommand("we-mcp-usertool"); got != want {
		t.Fatalf("ResolveCommand = %q, want %q", got, want)
	}
}

func TestResolveCommandIgnoresNonExecutable(t *testing.T) {
	agent := t.TempDir()
	path := filepath.Join(agent, "mcp", "we-mcp-noexe")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WE_AGENT_DIR", agent)
	if got := ResolveCommand("we-mcp-noexe"); got != "we-mcp-noexe" {
		t.Fatalf("ResolveCommand = %q, want unchanged name", got)
	}
	if got := ResolveCommand("we-mcp-missing"); got != "we-mcp-missing" {
		t.Fatalf("ResolveCommand = %q, want unchanged name", got)
	}
}

func TestMCPServerDirsIncludeSystemShare(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	dirs := mcpServerDirs()
	if len(dirs) != 2 {
		t.Fatalf("mcpServerDirs() = %v, want 2 entries", dirs)
	}
	if dirs[0] != filepath.Join(agent, "mcp") {
		t.Fatalf("user dir = %q, want %q", dirs[0], filepath.Join(agent, "mcp"))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Skipf("os.Executable: %v", err)
	}
	want := filepath.Join(filepath.Dir(exe), "..", "share", "we", "mcp")
	if dirs[1] != want {
		t.Fatalf("system dir = %q, want %q", dirs[1], want)
	}
}

func TestStartStdioResolvesUserMCPDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script server")
	}
	agent := t.TempDir()
	script := "#!/bin/sh\n" +
		"read line\n" +
		"printf '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2024-11-05\",\"serverInfo\":{\"name\":\"fake\",\"version\":\"1\"}}}\\n'\n" +
		"sleep 5\n"
	writeTestExe(t, filepath.Join(agent, "mcp", "we-mcp-fake"), script)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WE_AGENT_DIR", agent)
	client, err := StartStdio(Server{Command: "we-mcp-fake"})
	if err != nil {
		t.Fatalf("StartStdio: %v", err)
	}
	defer func() { _ = client.Close() }()
	info, err := client.Initialize(context.Background())
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if !strings.Contains(info.ServerName, "fake") {
		t.Fatalf("server name = %q, want fake", info.ServerName)
	}
}

// EOF: "resolve_test.go"
