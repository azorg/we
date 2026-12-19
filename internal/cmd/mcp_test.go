// File: "mcp_test.go"

package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func Test_Main_MCPConfigCommands(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "mcp", "add", "local", "--command", "mcp-server", "--arg", "--stdio", "--env", "API_KEY=super-secret", "--cwd", ws)
	if code != 0 || !strings.Contains(out, "mcp server added: local") {
		t.Fatalf("add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "add", "remote", "--url", "https://mcp.example/v1", "--exposure", "deferred", "--header", "Authorization=Bearer super-secret-2", "--disabled")
	if code != 0 {
		t.Fatalf("add remote: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "list")
	if code != 0 || !strings.Contains(out, "local") || !strings.Contains(out, "remote") || !strings.Contains(out, "disabled") {
		t.Fatalf("list: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, "super-secret") {
		t.Errorf("list leaked secret values: %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "list", "--json", "--project", ws)
	if code != 0 || strings.Contains(out, "super-secret") {
		t.Fatalf("list json: code=%d out=%q err=%q", code, out, errOut)
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) != 2 {
		t.Errorf("list json decode: %v out=%q", err, out)
	}
	code, out, _ = runMainWithIO(t, "", "mcp", "disable", "local")
	if code != 0 || !strings.Contains(out, "disabled") {
		t.Errorf("disable: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "mcp", "enable", "remote")
	if code != 0 || !strings.Contains(out, "enabled") {
		t.Errorf("enable: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "mcp", "expose", "remote", "codemode")
	if code != 0 || !strings.Contains(out, "exposure: codemode") {
		t.Errorf("expose: code=%d out=%q", code, out)
	}
	// Project scope overrides user entry.
	code, _, errOut = runMainWithIO(t, "", "mcp", "add", "--scope", "project", "--project", ws, "local", "--command", "project-server")
	if code != 0 {
		t.Fatalf("project add: code=%d err=%q", code, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "mcp", "list", "--project", ws, "--json")
	if code != 0 || !strings.Contains(out, `"command": "project-server"`) {
		t.Errorf("project overlay not applied: %q", out)
	}
	code, out, _ = runMainWithIO(t, "", "mcp", "remove", "local")
	if code != 0 || !strings.Contains(out, "removed") {
		t.Errorf("remove: code=%d out=%q", code, out)
	}
	code, _, errOut = runMainWithIO(t, "", "mcp", "remove", "local")
	if code != 1 || !strings.Contains(errOut, "unknown server") {
		t.Errorf("remove missing: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "mcp", "add", "bad", "--exposure", "bogus")
	if code != 2 {
		t.Errorf("bad server: code=%d err=%q", code, errOut)
	}
	code, _, _ = runMainWithIO(t, "", "mcp", "login", "remote")
	if code != 1 {
		t.Errorf("login placeholder code=%d, want 1", code)
	}
	code, out, _ = runMainWithIO(t, "", "mcp", "logout", "remote")
	if code != 0 || !strings.Contains(out, "no stored OAuth") {
		t.Errorf("logout: code=%d out=%q", code, out)
	}
}

// EOF: "mcp_test.go"
