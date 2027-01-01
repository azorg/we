// File: "lua_test.go"

package ext

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeLuaExt(t *testing.T, script string) (string, Manifest) {
	t.Helper()
	base := t.TempDir()
	dir, err := New(base, "luademo", "lua")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	m.Permissions = map[string]any{"net": []any{"example.com"}}
	return dir, m
}

func TestLuaRuntimeLifecycle(t *testing.T) {
	script := `
function register()
  return {tools={{name="echo", description="lua echo"}}, commands={}, hooks={"session_start"}}
end
function invoke(name, args)
  log("invoke " .. name)
  local t = json.decode(json.encode(args))
  return {name=name, text=t.text, net=we.permission("net"), fs=we.permission("fs")}
end
function event(name, payload) log("event:" .. name .. ":" .. tostring(payload.ok)) end
function shutdown() log("bye") end
`
	dir, m := makeLuaExt(t, script)
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	reg, err := rt.Register(context.Background())
	if err != nil || len(reg.Tools) != 1 || len(reg.Hooks) != 1 {
		t.Fatalf("Register = %+v err=%v", reg, err)
	}
	raw, err := rt.Invoke(context.Background(), "echo", map[string]any{"text": "hi"})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out["text"] != "hi" || out["name"] != "echo" || out["net"] != true || out["fs"] != false {
		t.Fatalf("invoke result = %s err=%v", raw, err)
	}
	if err := rt.Event(context.Background(), "session_start", map[string]any{"ok": true}); err != nil {
		t.Fatalf("Event: %v", err)
	}
	if err := rt.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	logs := strings.Join(rt.Logs(), "\n")
	if !strings.Contains(logs, "invoke echo") || !strings.Contains(logs, "event:session_start:true") || !strings.Contains(logs, "bye") {
		t.Errorf("logs = %q", logs)
	}
}

func TestLuaRuntimeSandboxAndErrors(t *testing.T) {
	script := `
if os ~= nil or io ~= nil or dofile ~= nil or loadfile ~= nil or load ~= nil or loadstring ~= nil or package ~= nil then
  error("unsafe globals exposed")
end
if type(require) ~= "function" then
  error("sandboxed require missing")
end
function invoke(name, args)
  if name == "boom" then error("boom") end
  if name == "missing" then error("unknown tool") end
  if name == "big" then return {data=string.rep("x", 2000)} end
  if name == "json" then local v=json.decode('{"a":[1,2]}'); return {sum=v.a[1]+v.a[2], enc=json.encode({x=1})} end
  return {ok=true}
end
`
	dir, m := makeLuaExt(t, script)
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second, MaxResultBytes: 256})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "ok", nil)
	if err != nil || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("ok invoke = %s err=%v", raw, err)
	}
	raw, err = rt.Invoke(context.Background(), "json", nil)
	if err != nil || !strings.Contains(string(raw), `"sum":3`) || !strings.Contains(string(raw), `"enc":"{\"x\":1}"`) {
		t.Fatalf("json invoke = %s err=%v", raw, err)
	}
	if _, err := rt.Invoke(context.Background(), "boom", nil); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("boom error = %v", err)
	}
	if _, err := rt.Invoke(context.Background(), "big", nil); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("big result error = %v", err)
	}
	if _, err := rt.Invoke(context.Background(), "missing", nil); err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Fatalf("missing tool error = %v", err)
	}
}

func TestLuaRuntimeTimeoutAndReload(t *testing.T) {
	script := `function invoke(name, args) while true do end end`
	dir, m := makeLuaExt(t, script)
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 60 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = rt.Invoke(context.Background(), "loop", nil)
	if err == nil || !strings.Contains(err.Error(), "deadline") && !strings.Contains(err.Error(), "timeout") && !strings.Contains(err.Error(), "context") {
		t.Fatalf("timeout error = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("timeout took too long: %v", time.Since(start))
	}
	rt.Close()

	dir2, m2 := makeLuaExt(t, `function invoke() return {ver=1} end`)
	rt2, err := StartLua(dir2, m2, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if raw, _ := rt2.Invoke(context.Background(), "x", nil); !strings.Contains(string(raw), `"ver":1`) {
		t.Fatalf("before reload = %s", raw)
	}
	if err := os.WriteFile(filepath.Join(dir2, "main.lua"), []byte(`function invoke() return {ver=2} end`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rt2.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if raw, _ := rt2.Invoke(context.Background(), "x", nil); !strings.Contains(string(raw), `"ver":2`) {
		t.Fatalf("after reload = %s", raw)
	}
}

func TestLuaEntryEscapeRejected(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "luaesc", "lua")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := LoadManifest(ManifestPath(dir))
	m.Entry = "../escape.lua"
	if _, err := StartLua(dir, m, LuaOptions{}); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("escape entry = %v", err)
	}
}

func TestLuaCapabilityAPIs(t *testing.T) {
	ws := t.TempDir()
	base := t.TempDir()
	dir, err := New(base, "capdemo", "lua")
	if err != nil {
		t.Fatal(err)
	}
	script := `
function register()
  return {tools={{name="cap", description="capability test"}}}
end
function invoke(name, args)
  local out = {}
  local ok, err = pcall(function() return we.fs.write("out.txt", "hello") end)
  out.write = ok
  ok, err = pcall(function() return we.fs.read("out.txt") end)
  out.read = ok and err == "hello"
  ok, err = pcall(function() return we.fs.read("secret.txt") end)
  out.denied = not ok
  ok, err = pcall(function() return we.fs.list("sub") end)
  out.list = ok
  out.secret = we.secrets.get("WE_TEST_SECRET")
  ok, err = pcall(function() return we.exec.run("echo", {"ok"}) end)
  out.exec = ok and string.find(err, "ok") ~= nil
  ok, err = pcall(function() return we.exec.run("false", {}) end)
  out.exec_denied = not ok
  return out
end
`
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "secret.txt"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	m.Permissions = map[string]any{
		"fs":      map[string]any{"read": []any{"out.txt", "sub"}, "write": []any{"out.txt"}},
		"secrets": []any{"WE_TEST_SECRET"},
		"exec":    []any{"echo"},
	}
	t.Setenv("WE_TEST_SECRET", "s3cr3t")
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, WorkDir: ws})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "cap", nil)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"write", "read", "denied", "list", "exec", "exec_denied"} {
		if out[key] != true {
			t.Errorf("capability %s = %v (full=%v)", key, out[key], out)
		}
	}
	if out["secret"] != "s3cr3t" {
		t.Errorf("secret = %v", out["secret"])
	}
}

func TestLuaCapabilityAPIsFullContract(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "fullcap", "lua")
	if err != nil {
		t.Fatal(err)
	}
	script := `
registerTool({
  name = "cap_echo",
  description = "echo via handler",
  schema = {type="object", properties={text={type="string"}}},
  handler = function(args) return {echo = args.text} end,
})
registerCommand("hello", {description = "say hello", handler = function(args) return {hello = args.args[1]} end})
registerShortcut("ctrl+x", {description = "shortcut"})
registerFlag("--demo", {type = "bool", description = "demo flag"})

function register()
  on("ping", function(payload) log("handled:" .. tostring(payload.value)) end)
  return {tools = {}, commands = {}, hooks = {"ping"}}
end

function invoke(name, args)
  local out = {}
  if name == "capabilities" then
    we.config.set("theme", "dark")
    out.config_get = we.config.get("theme")
    out.schema_type = we.config.schema().type
    out.net = we.net.request({method = "GET", url = "https://api.example.com/v1"}).status
    out.net_denied = not pcall(function() return we.net.request("GET", "https://evil.test/x") end)
    out.model = we.model.complete({{role="user", content="hi"}}, {max_tokens=8}).text
    out.agent = we.agent.spawn("worker", "task", {model="m"})
    out.agent_denied = not pcall(function() return we.agent.spawn("other", "task") end)
    local msgs = we.session.messages()
    out.session = msgs[1].role
    out.storage_missing = we.storage.get("missing") == nil
    we.storage.set("k", {v = 1})
    out.storage = we.storage.get("k").v
    out.emitted = we.events.emit("custom", {ok = true})
    we.events.emit("ping", {value = "ok"})
    return out
  end
  return {name = name}
end
`
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	m.Permissions = map[string]any{
		"net":   []any{"example.com"},
		"model": true,
		"agent": []any{"worker"},
	}
	var configSet string
	var emitted []string
	caps := LuaCapabilities{
		ConfigGet: func(key string) (any, error) {
			if key == "theme" {
				return configSet, nil
			}
			return nil, nil
		},
		ConfigSet: func(key string, value any) error {
			configSet = key + "=" + value.(string)
			return nil
		},
		ConfigSchema: func() (any, error) { return map[string]any{"type": "object"}, nil },
		NetRequest: func(_ context.Context, method, rawURL string, opts map[string]any) (any, error) {
			return map[string]any{"status": 200, "method": method, "url": rawURL}, nil
		},
		ModelComplete: func(_ context.Context, messages []any, opts map[string]any) (any, error) {
			return map[string]any{"text": "done"}, nil
		},
		AgentSpawn: func(_ context.Context, role, prompt string, opts map[string]any) (any, error) {
			return map[string]any{"role": role, "prompt": prompt, "model": opts["model"]}, nil
		},
		SessionMessages: func() (any, error) {
			return []any{map[string]any{"role": "user"}}, nil
		},
		EmitEvent: func(name string, payload any) error {
			emitted = append(emitted, name)
			return nil
		},
	}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, Capabilities: caps})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	defer rt.Close()
	reg, err := rt.Register(context.Background())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(reg.Tools) != 1 || len(reg.Commands) != 1 || len(reg.Shortcuts) != 1 || len(reg.Flags) != 1 || len(reg.Hooks) != 1 {
		t.Fatalf("registrations = %+v", reg)
	}
	raw, err := rt.Invoke(context.Background(), "cap_echo", map[string]any{"text": "hi"})
	if err != nil || !strings.Contains(string(raw), `"echo":"hi"`) {
		t.Fatalf("registered tool handler = %s err=%v", raw, err)
	}
	raw, err = rt.Invoke(context.Background(), "command:hello", map[string]any{"args": []any{"world"}})
	if err != nil || !strings.Contains(string(raw), `"hello":"world"`) {
		t.Fatalf("registered command handler = %s err=%v", raw, err)
	}
	raw, err = rt.Invoke(context.Background(), "capabilities", nil)
	if err != nil {
		t.Fatalf("Invoke capabilities: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	checks := map[string]any{
		"config_get": "theme=dark", "schema_type": "object", "net": float64(200),
		"net_denied": true, "model": "done", "agent_denied": true, "session": "user",
		"storage_missing": true, "storage": float64(1), "emitted": true,
	}
	for k, want := range checks {
		if out[k] != want {
			t.Errorf("%s = %v, want %v (full=%v)", k, out[k], want, out)
		}
	}
	if agent, ok := out["agent"].(map[string]any); !ok || agent["role"] != "worker" || agent["model"] != "m" {
		t.Errorf("agent = %v", out["agent"])
	}
	if len(emitted) != 2 || emitted[0] != "custom" || emitted[1] != "ping" {
		t.Errorf("emitted=%v", emitted)
	}
	if err := rt.Event(context.Background(), "ping", map[string]any{"value": "ok"}); err != nil {
		t.Fatalf("Event: %v", err)
	}
	if logs := strings.Join(rt.Logs(), "\n"); !strings.Contains(logs, "handled:ok") {
		t.Errorf("event handler log missing: %q", logs)
	}
}

func TestLuaManifestTimeout(t *testing.T) {
	dir, m := makeLuaExt(t, `function invoke() return ctx.timeout_ms end`)
	for _, format := range []string{"yaml", "json"} {
		path := filepath.Join(dir, "manifest."+format)
		data := `name: demo
version: 1.0.0
api_version: "1"
runtime: lua
entry: main.lua
description: Timeout
permissions:
  limits:
    timeout-seconds: 1
`
		if format == "json" {
			data = `{"name":"demo","version":"1.0.0","api_version":"1","runtime":"lua","entry":"main.lua","description":"Timeout","permissions":{"limits":{"timeout-seconds":1}}}`
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		manifest, err := LoadManifest(path)
		if err != nil {
			t.Fatal(err)
		}
		for host, want := range map[time.Duration]string{0: "1000", 2 * time.Second: "1000", 500 * time.Millisecond: "500"} {
			rt, err := StartLua(dir, manifest, LuaOptions{Timeout: host})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := rt.Invoke(context.Background(), "limit", nil)
			rt.Close()
			if err != nil || string(raw) != want {
				t.Errorf("%s host %v: got %s, %v; want %s", format, host, raw, err, want)
			}
		}
	}
	for _, value := range []any{nil, false, "2", 0, -1, 1.1, 1e20, uint64(1) << 63} {
		m.Permissions["limits"] = map[string]any{"timeout-seconds": value}
		if len(Validate(m)) == 0 {
			t.Errorf("accepted timeout %v", value)
		}
		if rt, err := StartLua(dir, m, LuaOptions{}); err == nil {
			rt.Close()
			t.Errorf("started with timeout %v", value)
		}
	}
}

func TestLuaNetworkInheritsCancellation(t *testing.T) {
	dir, m := makeLuaExt(t, `function invoke() return we.net.request("GET", "https://example.com") end`)
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := false
	caps := LuaCapabilities{NetRequest: func(ctx context.Context, method, url string, opts map[string]any) (any, error) {
		called = true
		cancel()
		if ctx.Err() == nil {
			t.Error("request detached from the Lua invocation")
		}
		return nil, context.Canceled
	}}
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: caps})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if _, err := rt.Invoke(parent, "fetch", nil); err == nil || !called {
		t.Fatalf("called=%v err=%v", called, err)
	}
}

func TestLuaShortcutIsolation(t *testing.T) {
	dir, m := makeLuaExt(t, `
registerShortcut("ctrl+x", {description="metadata"})
registerShortcut("ctrl+s", {handler=function() error("first") end})
registerShortcut("ctrl+s", {handler=function() error("second") end})
registerShortcut("ctrl+q", {handler=function(args)
  assert(args.key == "ctrl+q")
  assert(not pcall(we.events.emit, "ping"))
end})
`)
	r, err := StartLua(dir, m, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	handlers := r.ShortcutHandlers()
	if handlers["ctrl+s"] != nil || handlers["ctrl+x"] != nil {
		t.Fatal("ambiguous or inert handler enabled")
	}
	run := handlers["ctrl+q"]
	if run == nil {
		t.Fatal("missing shortcut")
	}
	r.mu.Lock()
	_, err = run(t.Context(), "ctrl+q")
	r.mu.Unlock()
	if err == nil {
		t.Fatal("busy VM accepted shortcut")
	}
	if _, err = run(t.Context(), "ctrl+q"); err != nil {
		t.Fatal(err)
	}
	if r.opts.Capabilities.EmitEvent != nil {
		t.Fatal("callback not restored")
	}
	r.Close()
	if _, err := run(t.Context(), "ctrl+q"); err == nil {
		t.Fatal("closed VM accepted shortcut")
	}
}

func TestLuaShortcutWaitsForBusyVM(t *testing.T) {
	dir, m := makeLuaExt(t, `registerShortcut("ctrl+q", {handler=function() return true end})`)
	r, err := StartLua(dir, m, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	run := r.ShortcutHandlers()["ctrl+q"]
	if run == nil {
		t.Fatal("missing shortcut")
	}
	r.mu.Lock()
	released := make(chan struct{})
	time.AfterFunc(5*time.Millisecond, func() {
		r.mu.Unlock()
		close(released)
	})
	if _, err := run(t.Context(), "ctrl+q"); err != nil {
		t.Fatal(err)
	}
	<-released
}

func TestLuaShortcutClaimedReturn(t *testing.T) {
	dir, m := makeLuaExt(t, `
registerShortcut("escape", {handler=function() return true end})
registerShortcut("ctrl+t", {handler=function() return false end})
registerShortcut("ctrl+n", {handler=function() end})
`)
	r, err := StartLua(dir, m, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	handlers := r.ShortcutHandlers()
	if handled, err := handlers["escape"](t.Context(), "escape"); err != nil || !handled {
		t.Fatalf("escape handled=%v err=%v", handled, err)
	}
	if handled, err := handlers["ctrl+t"](t.Context(), "ctrl+t"); err != nil || handled {
		t.Fatalf("ctrl+t handled=%v err=%v", handled, err)
	}
	if handled, err := handlers["ctrl+n"](t.Context(), "ctrl+n"); err != nil || handled {
		t.Fatalf("ctrl+n handled=%v err=%v", handled, err)
	}
}

func TestLuaEditorTransaction(t *testing.T) {
	dir, m := makeLuaExt(t, `
local saved=we.ui.getEditorText
registerShortcut("write",{handler=function()
 assert(saved()=="draft")
 assert(we.ui.setEditorText("new"))
 assert(saved()=="draft")
 assert(not pcall(we.ui.insertEditorText,"again"))
 assert(not pcall(we.session.submitText,"send"))
end})
registerShortcut("abort",{handler=function() we.ui.setEditorText("new"); error("abort") end})
registerShortcut("send",{handler=function() we.session.submitText("send") end})
function invoke() return saved() end
`)
	for _, name := range []string{"editor-read", "editor-write", "editor-submit"} {
		m.Permissions[name] = true
	}
	r, err := StartLua(dir, m, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	writes := 0
	handlers := r.ShortcutHandlers()
	for _, tc := range []struct {
		name, deny, draft string
		revoke, ok        bool
	}{
		{"write", "", "draft", false, true}, {"abort", "", "draft", false, false}, {"write", "editor-read", "draft", false, false}, {"write", "editor-write", "draft", false, false}, {"write", "", "draft", true, false}, {"send", "editor-submit", "", false, false}, {"send", "editor-write", "", false, true}, {"write", "", "draft\r", false, false},
	} {
		staged := false
		ctx := WithShortcutEditor(t.Context(), ShortcutEditor{Grant: func(p string) string {
			if p == tc.deny || (tc.revoke && staged) {
				return ""
			}
			return "grant"
		}, Read: func() string { return tc.draft }, Prepare: func(string, string) func() { staged = true; return func() { writes++ } }})
		before := writes
		_, err := handlers[tc.name](ctx, tc.name)
		if (err == nil) != tc.ok || (writes == before+1) != tc.ok {
			t.Fatalf("%+v: writes=%d err=%v", tc, writes-before, err)
		}
		if _, err := r.Invoke(ctx, "outside", nil); err == nil {
			t.Fatal("callback escaped shortcut")
		}
	}
}

// EOF: "lua_test.go"
