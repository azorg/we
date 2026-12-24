// File: "mcp_runtime_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/mcp"
	"github.com/azorg/we/pkg/trust"
)

func writeMockMCPServer(t *testing.T, dir string, label string) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), label+".py")
	py := `import sys, json
label = sys.argv[1] if len(sys.argv) > 1 else "mock"
for line in sys.stdin:
    line = line.strip()
    if not line: continue
    req = json.loads(line)
    if "id" not in req: continue
    m = req.get("method","")
    if m == "initialize":
        res = {"protocolVersion":"2024-11-05","serverInfo":{"name":label,"version":"0.1"}}
    elif m == "tools/list":
        res = {"tools":[{"name":"echo","description":"echo tool","inputSchema":{"type":"object"}}]}
    elif m == "tools/call":
        p = req.get("params",{})
        args = p.get("arguments",{})
        res = {"content":[{"type":"text","text":label+":"+str(args.get("text",""))}]}
    else:
        res = {}
    sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":req["id"],"result":res})+"\n"); sys.stdout.flush()
`
	if err := os.WriteFile(script, []byte(py), 0o644); err != nil {
		t.Fatal(err)
	}
	return script
}

func TestRegisterMCPToolsTrustGate(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	globalScript := writeMockMCPServer(t, agentDir, "global")
	projScript := writeMockMCPServer(t, ws, "proj")

	globalCfg := mcp.Config{Servers: map[string]mcp.Server{
		"mock": {Command: "python3", Args: []string{globalScript, "global"}},
	}}
	if err := mcp.Save(mcp.GlobalPath(agentDir), globalCfg); err != nil {
		t.Fatal(err)
	}
	projCfg := mcp.Config{Servers: map[string]mcp.Server{
		"proj": {Command: "python3", Args: []string{projScript, "proj"}},
	}}
	if err := os.MkdirAll(filepath.Join(ws, ".we"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := mcp.Save(mcp.ProjectPath(ws), projCfg); err != nil {
		t.Fatal(err)
	}

	reg := tools.NewRegistry()
	cleanup, warnings, err := registerMCPTools(reg, ws)
	if err != nil {
		t.Fatalf("register untrusted: %v (warnings=%v)", err, warnings)
	}
	if _, ok := reg.Get("mcp__mock__echo"); !ok {
		t.Errorf("global MCP tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	if _, ok := reg.Get("mcp__proj__echo"); ok {
		t.Errorf("untrusted project MCP tool must not be registered: %v", reg.SortedNames())
	}
	cleanup()

	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	reg = tools.NewRegistry()
	cleanup, warnings, err = registerMCPTools(reg, ws)
	if err != nil {
		t.Fatalf("register trusted: %v", err)
	}
	defer cleanup()
	if _, ok := reg.Get("mcp__proj__echo"); !ok {
		t.Errorf("trusted project MCP tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	tool, ok := reg.Get("mcp__mock__echo")
	if !ok {
		t.Fatalf("mock tool missing: %v", reg.SortedNames())
	}
	res, err := tool.Handler(context.Background(), ws, json.RawMessage(`{"text":"hi"}`), tools.StrictPolicy())
	if err != nil || res.IsError || res.Output != "global:hi" {
		t.Errorf("MCP tool call = %+v err=%v", res, err)
	}
}

func TestRunUsesMCPTool(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	script := writeMockMCPServer(t, agentDir, "mcp")
	if err := mcp.Save(mcp.GlobalPath(agentDir), mcp.Config{Servers: map[string]mcp.Server{
		"mock": {Command: "python3", Args: []string{script, "mcp"}},
	}}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	var secondBody string
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		buf := strings.Builder{}
		buf.Write(body)
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","content":[{"type":"tool_use","id":"t1","name":"mcp__mock__echo","input":{"text":"hi"}}],"stop_reason":"tool_use"}`))
			return
		}
		secondBody = buf.String()
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","content":[{"type":"text","text":"done"}]}`))
	}))
	defer llmSrv.Close()
	var out, errOut strings.Builder
	ok := false
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	code := Main([]string{"we", "run", "--api-key", "k", "--base-url", llmSrv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--auto", "use tool"}, IO{Stdout: &out, Stderr: &errOut})
	if code == 0 && strings.TrimSpace(out.String()) == "done" && strings.Contains(secondBody, "mcp:hi") {
		ok = true
	}
	if !ok {
		t.Fatalf("run mcp: code=%d out=%q err=%q calls=%d second=%s", code, out.String(), errOut.String(), calls, secondBody)
	}
}

func TestRegisterMCPDeferredToolSearch(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	script := writeMockMCPServer(t, agentDir, "deferred")
	if err := mcp.Save(mcp.GlobalPath(agentDir), mcp.Config{Servers: map[string]mcp.Server{
		"mock": {Command: "python3", Args: []string{script, "deferred"}, Exposure: "deferred"},
	}}); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	cleanup, warnings, err := registerMCPTools(reg, ws)
	if err != nil {
		t.Fatalf("register deferred: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	if _, ok := reg.Get("mcp__mock__echo"); ok {
		t.Fatalf("deferred tool registered eagerly: %v", reg.SortedNames())
	}
	search, ok := reg.Get("tool_search")
	if !ok {
		t.Fatalf("tool_search not registered: %v warnings=%v", reg.SortedNames(), warnings)
	}
	res, err := search.Handler(context.Background(), ws, json.RawMessage(`{"query":"echo"}`), tools.StrictPolicy())
	if err != nil || res.IsError || !strings.Contains(res.Output, "mcp__mock__echo") {
		t.Fatalf("tool_search result = %+v err=%v", res, err)
	}
	tool, ok := reg.Get("mcp__mock__echo")
	if !ok {
		t.Fatalf("tool not enabled after search: %v", reg.SortedNames())
	}
	res, err = tool.Handler(context.Background(), ws, json.RawMessage(`{"text":"hi"}`), tools.StrictPolicy())
	if err != nil || res.IsError || res.Output != "deferred:hi" {
		t.Errorf("deferred tool call = %+v err=%v", res, err)
	}
}

func TestRegisterMCPRugPullHash(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	script := writeMockMCPServer(t, agentDir, "rug")
	if err := mcp.Save(mcp.GlobalPath(agentDir), mcp.Config{Servers: map[string]mcp.Server{
		"mock": {Command: "python3", Args: []string{script, "rug"}},
	}}); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	cleanup, warnings, err := registerMCPTools(reg, ws)
	if err != nil {
		t.Fatalf("first register: %v warnings=%v", err, warnings)
	}
	cleanup()
	if _, ok := reg.Get("mcp__mock__echo"); !ok {
		t.Fatalf("initial tool missing: %v", reg.SortedNames())
	}
	if _, err := os.Stat(mcpHashesPath(agentDir)); err != nil {
		t.Fatalf("hash state not written: %v", err)
	}
	// Change the advertised tool description; the next run must fail closed.
	data, _ := os.ReadFile(script)
	if err := os.WriteFile(script, []byte(strings.Replace(string(data), "echo tool", "changed tool", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	reg2 := tools.NewRegistry()
	cleanup2, warnings2, err := registerMCPTools(reg2, ws)
	if err != nil {
		t.Fatalf("second register: %v", err)
	}
	defer cleanup2()
	if _, ok := reg2.Get("mcp__mock__echo"); ok {
		t.Errorf("changed tool was registered despite rug-pull check: %v", reg2.SortedNames())
	}
	found := false
	for _, w := range warnings2 {
		if strings.Contains(w, "rug-pull") {
			found = true
		}
	}
	if !found {
		t.Errorf("rug-pull warning missing: %v", warnings2)
	}
	// Removing the stored hash allows explicit re-approval.
	if err := os.Remove(mcpHashesPath(agentDir)); err != nil {
		t.Fatal(err)
	}
	reg3 := tools.NewRegistry()
	cleanup3, warnings3, err := registerMCPTools(reg3, ws)
	if err != nil {
		t.Fatalf("re-approve register: %v", err)
	}
	defer cleanup3()
	if _, ok := reg3.Get("mcp__mock__echo"); !ok {
		t.Errorf("re-approved tool missing: %v warnings=%v", reg3.SortedNames(), warnings3)
	}
}

// EOF: "mcp_runtime_test.go"
