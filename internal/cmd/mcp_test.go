// File: "mcp_test.go"

package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/mcp"
)

func Test_Main_MCPConfigCommands(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "config", "mcp", "add", "local", "--command", "mcp-server", "--arg", "--stdio", "--env", "API_KEY=super-secret", "--cwd", ws)
	if code != 0 || !strings.Contains(out, "mcp server added: local") {
		t.Fatalf("add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "add", "remote", "--url", "https://mcp.example/v1", "--exposure", "deferred", "--header", "Authorization=Bearer super-secret-2", "--disabled")
	if code != 0 {
		t.Fatalf("add remote: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "list")
	if code != 0 || !strings.Contains(out, "local") || !strings.Contains(out, "remote") || !strings.Contains(out, "disabled") {
		t.Fatalf("list: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, "super-secret") {
		t.Errorf("list leaked secret values: %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "list", "--json", "--project", ws)
	if code != 0 || strings.Contains(out, "super-secret") {
		t.Fatalf("list json: code=%d out=%q err=%q", code, out, errOut)
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) != 2 {
		t.Errorf("list json decode: %v out=%q", err, out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "mcp", "disable", "local")
	if code != 0 || !strings.Contains(out, "disabled") {
		t.Errorf("disable: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "mcp", "enable", "remote")
	if code != 0 || !strings.Contains(out, "enabled") {
		t.Errorf("enable: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "mcp", "expose", "remote", "codemode")
	if code != 0 || !strings.Contains(out, "exposure: codemode") {
		t.Errorf("expose: code=%d out=%q", code, out)
	}
	// Project scope overrides user entry.
	code, _, errOut = runMainWithIO(t, "", "config", "mcp", "add", "--scope", "project", "--project", ws, "local", "--command", "project-server")
	if code != 0 {
		t.Fatalf("project add: code=%d err=%q", code, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "mcp", "list", "--project", ws, "--json")
	if code != 0 || !strings.Contains(out, `"command": "project-server"`) {
		t.Errorf("project overlay not applied: %q", out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "mcp", "remove", "local")
	if code != 0 || !strings.Contains(out, "removed") {
		t.Errorf("remove: code=%d out=%q", code, out)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "mcp", "remove", "local")
	if code != 1 || !strings.Contains(errOut, "unknown server") {
		t.Errorf("remove missing: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "mcp", "add", "bad", "--exposure", "bogus")
	if code != 2 {
		t.Errorf("bad server: code=%d err=%q", code, errOut)
	}
	code, _, _ = runMainWithIO(t, "", "config", "mcp", "login", "remote")
	if code != 1 {
		t.Errorf("login placeholder code=%d, want 1", code)
	}
	code, out, _ = runMainWithIO(t, "", "config", "mcp", "logout", "remote")
	if code != 0 || !strings.Contains(out, "no stored OAuth") {
		t.Errorf("logout: code=%d out=%q", code, out)
	}
}

func Test_Main_MCPProbeStdio(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	script := filepath.Join(t.TempDir(), "mock_mcp.py")
	py := `import sys, json
for line in sys.stdin:
    line=line.strip()
    if not line: continue
    req=json.loads(line)
    if "id" not in req: continue
    m=req.get("method","")
    if m=="initialize": res={"protocolVersion":"2024-11-05","serverInfo":{"name":"pymock","version":"0.1"}}
    elif m=="tools/list": res={"tools":[{"name":"echo","description":"echo tool","inputSchema":{"type":"object"}}]}
    elif m=="tools/call": res={"content":[{"type":"text","text":"echo:"+str(req.get("params",{}).get("arguments",{}).get("text",""))}]}
    else: res={}
    sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":req["id"],"result":res})+"\n"); sys.stdout.flush()
`
	if err := os.WriteFile(script, []byte(py), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := mcp.Config{Servers: map[string]mcp.Server{"mock": {Command: "python3", Args: []string{script}}}}
	if err := mcp.Save(mcp.GlobalPath(dir), cfg); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMainWithIO(t, "", "config", "mcp", "probe", "mock", "--project", ws, "--json")
	if code != 0 {
		t.Fatalf("probe: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, `"name": "echo"`) || !strings.Contains(out, `"serverName": "pymock"`) {
		t.Errorf("probe json = %q", out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "mcp", "probe", "mock", "--project", ws)
	if code != 0 || !strings.Contains(out, "tools=1") || !strings.Contains(out, "echo") {
		t.Errorf("probe text: code=%d out=%q", code, out)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "mcp", "probe", "missing", "--project", ws)
	if code != 1 || !strings.Contains(errOut, "unknown server") {
		t.Errorf("probe missing: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "call", "mock", "echo", `{"text":"hi"}`, "--project", ws)
	if code != 0 || strings.TrimSpace(out) != "echo:hi" {
		t.Errorf("mcp call: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "call", "mock", "echo", `{"text":"hi"}`, "--project", ws, "--json")
	if code != 0 || !strings.Contains(out, `"text": "echo:hi"`) {
		t.Errorf("mcp call json: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "mcp_test.go"

func Test_Main_MCPProbeHTTP(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("missing auth header: %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &req)
		if len(req.ID) == 0 || string(req.ID) == "null" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "serverInfo": map[string]any{"name": "httpmock", "version": "1"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{"name": "echo", "description": "echo"}}}
		default:
			result = map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(req.ID), "result": result})
	}))
	defer srv.Close()
	cfg := mcp.Config{Servers: map[string]mcp.Server{"remote": {URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer token"}}}}
	if err := mcp.Save(mcp.GlobalPath(dir), cfg); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMainWithIO(t, "", "config", "mcp", "probe", "remote", "--project", ws, "--json")
	if code != 0 {
		t.Fatalf("probe http: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, `"serverName": "httpmock"`) || !strings.Contains(out, `"name": "echo"`) || strings.Contains(out, "Bearer token") {
		t.Errorf("probe http json = %q", out)
	}
}
