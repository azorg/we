// File: "tool_schema_load_test.go"

package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/mcp"
)

func TestRegisterExtensionRejectsInvalidToolSchema(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	root := filepath.Join(agent, "ext")
	dir, err := ext.New(root, "badschema", "lua")
	if err != nil {
		t.Fatal(err)
	}
	script := `function register()
  return {tools={
    {name="good_tool", description="valid", schema={type="object", properties={text={type="string"}}}},
    {name="bad_tool", description="broken", schema={type="object", properties={name="string"}}}
  }, commands={}, hooks={}}
end
function invoke(name, args)
  return {tool=name, text="ok"}
end
`
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := tools.NewRegistry()
	cleanup, warnings, err := registerExtensionTools(reg, ws)
	if err != nil {
		t.Fatalf("registerExtensionTools: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	if _, ok := reg.Get("good_tool"); !ok {
		t.Fatalf("valid extension tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	if _, ok := reg.Get("bad_tool"); ok {
		t.Fatalf("invalid extension tool registered: %v", reg.SortedNames())
	}
	found := false
	for _, w := range warnings {
		if strings.Contains(w, "invalid schema") && strings.Contains(w, "bad_tool") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing invalid-schema warning: %v", warnings)
	}
}

func TestRegisterMCPRejectsInvalidToolSchema(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	script := filepath.Join(t.TempDir(), "badschema_mcp.py")
	py := `import sys, json
for line in sys.stdin:
    line = line.strip()
    if not line: continue
    req = json.loads(line)
    if "id" not in req: continue
    m = req.get("method","")
    if m == "initialize":
        res = {"protocolVersion":"2024-11-05","serverInfo":{"name":"mock","version":"0.1"}}
    elif m == "tools/list":
        res = {"tools":[
            {"name":"echo","description":"valid","inputSchema":{"type":"object","properties":{"text":{"type":"string"}}}},
            {"name":"broken","description":"invalid","inputSchema":{"type":"object","properties":{"name":"string"}}}
        ]}
    else:
        res = {}
    sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":req["id"],"result":res})+"\n"); sys.stdout.flush()
`
	if err := os.WriteFile(script, []byte(py), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := mcp.Config{Servers: map[string]mcp.Server{
		"mock": {Command: "python3", Args: []string{script}},
	}}
	if err := mcp.Save(mcp.GlobalPath(agentDir), cfg); err != nil {
		t.Fatal(err)
	}

	reg := tools.NewRegistry()
	cleanup, warnings, err := registerMCPTools(reg, ws)
	if err != nil {
		t.Fatalf("registerMCPTools: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	if _, ok := reg.Get("mcp__mock__echo"); !ok {
		t.Fatalf("valid MCP tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	if _, ok := reg.Get("mcp__mock__broken"); ok {
		t.Fatalf("invalid MCP tool registered: %v", reg.SortedNames())
	}
	found := false
	for _, w := range warnings {
		if strings.Contains(w, "invalid schema") && strings.Contains(w, "broken") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing invalid-schema warning: %v", warnings)
	}
}
