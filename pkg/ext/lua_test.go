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
if os ~= nil or io ~= nil or dofile ~= nil or loadfile ~= nil or require ~= nil then
  error("unsafe globals exposed")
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

// EOF: "lua_test.go"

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
