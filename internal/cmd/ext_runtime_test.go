// File: "ext_runtime_test.go"

package cmd

import (
	"bytes"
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
	"time"

	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/trust"
)

func writeLuaToolExt(t *testing.T, root, name, toolName string) string {
	t.Helper()
	dir, err := ext.New(root, name, "lua")
	if err != nil {
		t.Fatal(err)
	}
	script := `function register()
  return {tools={{name="` + toolName + `", description="` + toolName + ` lua tool"}}, commands={}, hooks={}}
end
function invoke(name, args)
  return {tool=name, text=args.text}
end
`
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRegisterExtensionToolsAndState(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	root := filepath.Join(agent, "ext")
	writeLuaToolExt(t, root, "luatool", "lua_echo")

	reg := tools.NewRegistry()
	cleanup, warnings, err := registerExtensionTools(reg, ws)
	if err != nil {
		t.Fatalf("registerExtensionTools: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	tool, ok := reg.Get("lua_echo")
	if !ok {
		t.Fatalf("lua tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	res, err := tool.Handler(context.Background(), ws, json.RawMessage(`{"text":"hello"}`), tools.StrictPolicy())
	if err != nil || res.IsError || !strings.Contains(res.Output, `"text":"hello"`) || !strings.Contains(res.Output, `"tool":"lua_echo"`) {
		t.Fatalf("lua tool call = %+v err=%v", res, err)
	}
	// Disabling the extension removes its tools.
	if err := ext.SetEnabled(agent, "luatool", false); err != nil {
		t.Fatal(err)
	}
	reg = tools.NewRegistry()
	cleanup2, _, err := registerExtensionTools(reg, ws)
	defer cleanup2()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("lua_echo"); ok {
		t.Errorf("disabled extension tool registered: %v", reg.SortedNames())
	}
	// Project extension loads only after trust.
	if err := ext.SetEnabled(agent, "luatool", true); err != nil {
		t.Fatal(err)
	}
	projRoot := filepath.Join(ws, ".we", "ext")
	writeLuaToolExt(t, projRoot, "projtool", "proj_echo")
	reg = tools.NewRegistry()
	cleanup3, _, err := registerExtensionTools(reg, ws)
	defer cleanup3()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("proj_echo"); ok {
		t.Errorf("untrusted project extension loaded")
	}
	if err := trust.Set(agent, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	reg = tools.NewRegistry()
	cleanup4, warnings4, err := registerExtensionTools(reg, ws)
	defer cleanup4()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("proj_echo"); !ok {
		t.Errorf("trusted project extension missing: warnings=%v tools=%v", warnings4, reg.SortedNames())
	}
}

func TestMainRunUsesLuaExtensionTool(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	writeLuaToolExt(t, filepath.Join(agent, "ext"), "luatool", "lua_echo")
	calls := 0
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","content":[{"type":"tool_use","id":"t1","name":"lua_echo","input":{"text":"hi"}}],"stop_reason":"tool_use"}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"hi"`) {
			t.Errorf("tool result not sent to model: %s", body)
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","content":[{"type":"text","text":"done"}]}`))
	}))
	defer llmSrv.Close()
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--api-key", "k", "--base-url", llmSrv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--auto", "use tool"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "done" || calls != 2 {
		t.Fatalf("run ext tool: code=%d out=%q err=%q calls=%d", code, out.String(), errOut.String(), calls)
	}
}

func writePythonToolExt(t *testing.T, root, name, toolName string) string {
	t.Helper()
	dir, err := ext.New(root, name, "python")
	if err != nil {
		t.Fatal(err)
	}
	script := `import sys, json
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    req = json.loads(line)
    if "id" not in req:
        continue
    m = req.get("method", "")
    if m == "initialize":
        res = {"name": "` + name + `", "protocol": "we-ext/1"}
    elif m == "register":
        res = {"tools": [{"name": "` + toolName + `", "description": "python echo"}]}
    elif m == "invoke":
        p = req.get("params", {})
        args = p.get("arguments", {})
        res = {"tool": p.get("name"), "text": args.get("text", "")}
    else:
        res = {}
    sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": req["id"], "result": res}) + "\n")
    sys.stdout.flush()
`
	if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRegisterPythonExtensionToolSandboxed(t *testing.T) {
	if _, err := os.Stat("/usr/bin/bwrap"); err != nil {
		t.Skip("bwrap unavailable")
	}
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	writePythonToolExt(t, filepath.Join(agent, "ext"), "pytool", "py_echo")
	reg := tools.NewRegistry()
	cleanup, warnings, err := registerExtensionTools(reg, ws)
	if err != nil {
		t.Fatalf("registerExtensionTools: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	tool, ok := reg.Get("py_echo")
	if !ok {
		t.Fatalf("python tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	res, err := tool.Handler(context.Background(), ws, json.RawMessage(`{"text":"hi"}`), tools.StrictPolicy())
	if err != nil || res.IsError || !strings.Contains(res.Output, `"text": "hi"`) && !strings.Contains(res.Output, `"text":"hi"`) {
		t.Fatalf("python tool call = %+v err=%v", res, err)
	}
}

func Test_Main_ExtRuntimeScaffoldsSmoke(t *testing.T) {
	if _, err := os.Stat("/usr/bin/bwrap"); err != nil {
		t.Skip("bwrap unavailable")
	}
	for _, rt := range []string{"lua", "python", "go"} {
		agent := t.TempDir()
		t.Setenv("WE_AGENT_DIR", agent)
		t.Setenv("WE_PROVIDER", "")
		t.Setenv("WE_MODEL", "")
		root := filepath.Join(agent, "ext")
		code, out, errOut := runMainWithIO(t, "", "ext", "new", "--runtime", rt, "--dir", root, "demo"+rt)
		if code != 0 {
			t.Fatalf("%s ext new: code=%d out=%q err=%q", rt, code, out, errOut)
		}
		dir := filepath.Join(root, "demo"+rt)
		if rt == "go" {
			cmd := exec.Command("go", "build", "-o", "main", "main.go")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
			if buildOut, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("go scaffold build: %v\n%s", err, buildOut)
			}
		}
		code, out, errOut = runMainWithIO(t, "", "ext", "test", dir)
		if code != 0 || !strings.Contains(out, "ext ok: demo"+rt) {
			t.Fatalf("%s ext test: code=%d out=%q err=%q", rt, code, out, errOut)
		}
	}
}

func Test_Main_ExtInvokeLua(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	writeLuaToolExt(t, filepath.Join(agent, "ext"), "luatool", "lua_echo")
	dir := filepath.Join(agent, "ext", "luatool")
	code, out, errOut := runMainWithIO(t, "", "ext", "invoke", dir, "lua_echo", `{"text":"hello"}`)
	if code != 0 || !strings.Contains(out, `"text":"hello"`) || !strings.Contains(out, `"tool":"lua_echo"`) {
		t.Fatalf("ext invoke: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, _ := runMainWithIO(t, "", "ext", "invoke", dir, "missing_tool", `{}`); code == 0 {
		t.Errorf("unknown tool invoke unexpectedly succeeded")
	}
	if code, _, _ := runMainWithIO(t, "", "ext", "invoke", dir, "lua_echo", `{bad`); code != 2 {
		t.Errorf("invalid json invoke code = %d, want 2", code)
	}
}

func TestRegisterExtensionHookDispatch(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	dir := filepath.Join(agent, "ext", "hookext")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "name: hookext\nversion: 0.1.0\napi_version: \"1\"\nruntime: lua\ndescription: hook test\nentry: main.lua\npermissions: {}\n"
	luaSrc := `local count = 0
function register()
  return {
    tools = {{name = "hook_count", description = "count events", schema = {type = "object"}}},
    hooks = {"tool_execution_end"},
  }
end
function invoke(name, args)
  return {count = count}
end
function event(name, payload)
  if name == "tool_execution_end" then count = count + 1 end
end
`
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(luaSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	cleanup, warnings, dispatch, err := registerExtensionToolsWithEvents(reg, ws, false, nil, false, 2*time.Second)
	if err != nil {
		t.Fatalf("register: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	dispatch(context.Background(), "tool_execution_end", map[string]any{"tool": "x"})
	dispatch(context.Background(), "agent_start", map[string]any{})
	tool, ok := reg.Get("hook_count")
	if !ok {
		t.Fatalf("hook_count tool missing: %v warnings=%v", reg.SortedNames(), warnings)
	}
	res, err := tool.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if err != nil || res.IsError || !strings.Contains(res.Output, `"count":1`) {
		t.Fatalf("hook count = %+v err=%v", res, err)
	}
}

func TestLuaPilotSubcommands(t *testing.T) {
	pilots := []struct {
		path, command, example string
	}{
		{"beep", "", ""},
		{"conformance", "conformance", ""},
		{"git-checkpoint", "checkpoint", "restore"},
		{"git-commit", "git-commit", ""},
		{"guard", "guard", "check"},
		{"handoff", "handoff", ""},
		{"model-discovery", "model-discovery", "poll"},
		{"model-router", "router", "auto"},
		{"plan-mode", "plan", "execute"},
		{"prompt-rules", "rules", "status"},
		{"todo", "todo", "clear"},
	}
	for _, pilot := range pilots {
		t.Run(pilot.path, func(t *testing.T) {
			dir := filepath.Join("..", "..", "extensions", pilot.path)
			manifest, err := ext.LoadManifest(ext.ManifestPath(dir))
			if err != nil {
				t.Fatal(err)
			}
			rt, err := ext.StartLua(dir, manifest, ext.LuaOptions{Timeout: 2 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := rt.Shutdown(context.Background()); err != nil {
					t.Error(err)
				}
			})
			reg, err := rt.Register(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			commands := parseExtCommands(reg.Commands)
			if pilot.command == "" && len(commands) == 0 {
				return
			}
			if len(commands) != 1 || commands[0].Name != pilot.command {
				t.Fatalf("commands = %+v, want %q", commands, pilot.command)
			}
			choices := commands[0].Subcommands
			if pilot.example == "" && len(choices) == 0 {
				return
			}
			for _, sub := range choices {
				if sub.Name == pilot.example && sub.Description != "" {
					return
				}
			}
			t.Fatalf("subcommands = %+v, want example %q", choices, pilot.example)
		})
	}
}

func TestRegisterExtensionCommands(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	dir := filepath.Join(agent, "ext", "cmdext")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "name: cmdext\nversion: 0.1.0\napi_version: \"1\"\nruntime: lua\ndescription: cmd test\nentry: main.lua\npermissions: {}\n"
	luaSrc := `function register()
  return {tools = {}, commands = {{name = "hello", description = "say hello", subcommands = {
    {name = "one", description = "First choice"},
    {name = "ONE", description = "Duplicate"},
    {name = "bad token"},
    {name = "two", description = "bad\ntext"},
  }}}}
end
function invoke(name, args)
  if name == "command:hello" then
    local a = args.args or {}
    return "cmd:" .. tostring(a[1] or "") .. ":" .. tostring(a[2] or "")
  end
  return {}
end
`
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(luaSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	cleanup, warnings, _, commands, err := registerExtensionToolsFull(reg, ws, false, nil, false, 2*time.Second, nil)
	if err != nil {
		t.Fatalf("register: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	if len(commands) != 1 || commands[0].Name != "hello" {
		t.Fatalf("commands = %+v warnings=%v", commands, warnings)
	}
	if choices := commands[0].Subcommands; len(choices) != 2 || choices[0].Name != "one" ||
		choices[0].Description != "First choice" || choices[1].Name != "two" || choices[1].Description != "" {
		t.Fatalf("unexpected subcommands: %+v", choices)
	}
	out, err := commands[0].Run([]string{"one", "two"})
	if err != nil || out != "cmd:one:two" {
		t.Fatalf("command output = %q err=%v", out, err)
	}
}

func TestEditorGrantCheckCancellation(t *testing.T) {
	gate := make(editorGrantCheck, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	block := make(chan struct{})
	defer close(block)
	if gate.check(ctx, func() string { cancel(); <-block; return "late" }) != "" {
		t.Fatal("accepted expired grant")
	}
	if gate.check(t.Context(), func() string { return "busy" }) != "" {
		t.Fatal("spawned a second worker")
	}
}

// EOF: "ext_runtime_test.go"

func TestZeroConfigInstalledCapabilityGrant(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(agentDir, "managed.yaml"))
	manifest := "name: zerocfg\nversion: 0.1.0\napi_version: '1'\nruntime: lua\nentry: main.lua\ndescription: zero-config grants\npermissions: {editor-write: true, session-tasks: true, session-timers: true, recovery-proposal: true}\n"
	path := writeExtFiles(t, filepath.Join(agentDir, "ext"), "zerocfg", manifest, "function register() return {} end\n")
	m, err := ext.LoadManifest(ext.ManifestPath(path))
	if err != nil {
		t.Fatal(err)
	}
	host := newExtHost(ws, false, 0, nil)
	for _, capability := range []string{"editor-write", "session-tasks", "session-timers", "recovery-proposal"} {
		grant := host.capabilityGrant(agentDir, path, m, capability)
		if grant == nil || grant(ws) == "" {
			t.Fatalf("%s: declared capability not auto-granted without permissions.yaml/trust.yaml", capability)
		}
	}
	if err := trust.Set(agentDir, ws, trust.Denied); err != nil {
		t.Fatal(err)
	}
	if grant := host.capabilityGrant(agentDir, path, m, "editor-write"); grant == nil || grant(ws) == "" {
		t.Fatal("workspace trust deny must not block installed-extension capability")
	}
	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	svc, err := perm.NewService(agentDir, ws)
	if err != nil {
		t.Fatal(err)
	}
	deny, err := svc.Grant(perm.Project, "editor-write", path, perm.Deny)
	if err != nil {
		t.Fatal(err)
	}
	if grant := host.capabilityGrant(agentDir, path, m, "editor-write"); grant == nil || grant(ws) != "" {
		t.Fatal("explicit permissions deny must block auto grant")
	}
	if _, err := svc.Revoke(perm.Project, deny.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	if grant := host.capabilityGrant(agentDir, path, m, "editor-write"); grant == nil || grant(ws) == "" {
		t.Fatal("revoking deny must restore auto grant")
	}
}

func TestExtensionDiscoveryDeduplicatesSymlinkAlias(t *testing.T) {
	base := t.TempDir()
	realHome := filepath.Join(base, "real-we")
	linkHome := filepath.Join(base, "link-we")
	ws := filepath.Join(base, "home")
	for _, dir := range []string{realHome, ws} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(realHome, linkHome); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realHome, filepath.Join(ws, ".we")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_AGENT_DIR", linkHome)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(realHome, "managed.yaml"))
	manifest := "name: voicedemo\nversion: 0.1.0\napi-version: \"1\"\nruntime: lua\nentry: main.lua\ndescription: alias discovery\npermissions: {}\nconfig:\n  flag: {type: boolean, default: false}\n"
	script := "function register()\n  return {tools={{name=\"alias_echo\", description=\"alias echo\", schema={type=\"object\"}}}, commands={}, hooks={}}\nend\nfunction invoke(name, args)\n  return {tool=name}\nend\n"
	writeExtFiles(t, filepath.Join(realHome, "ext"), "voicedemo", manifest, script)
	infos, _, err := extensionDiscoveryInfos(ws, true, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, it := range infos {
		counts[it.Name]++
	}
	if counts["voicedemo"] != 1 {
		t.Fatalf("voicedemo discovered %d times across symlink aliases: %+v", counts["voicedemo"], infos)
	}
	reg := tools.NewRegistry()
	host := newExtHost(ws, true, 2*time.Second, nil)
	res, err := registerExtensionToolsFullHost(reg, ws, true, nil, false, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register aliased extension: %v", err)
	}
	defer res.cleanup()
	if _, ok := reg.Get("alias_echo"); !ok {
		t.Fatalf("aliased extension tool missing: %v", reg.SortedNames())
	}
}
