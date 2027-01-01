// File: "lua_require_test.go"

package ext

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// makeLuaExtWithModules builds one Lua extension directory with the entry
// script and additional module files (SPEC REQ-EXT-075).
func makeLuaExtWithModules(t *testing.T, entry string, modules map[string]string) (string, Manifest) {
	t.Helper()
	dir, m := makeLuaExt(t, entry)
	for name, body := range modules {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, m
}

func TestLuaRuntimeRequireModules(t *testing.T) {
	entry := `
local store = require("store")
local helpers = require("lib/helpers.lua")
function invoke(name, args)
  return {sum = store.add(args.a, args.b), doubled = helpers.twice(args.a)}
end
`
	dir, m := makeLuaExtWithModules(t, entry, map[string]string{
		"store.lua":       "local M = {}\nfunction M.add(a, b) return a + b end\nreturn M\n",
		"lib/helpers.lua": "local M = {}\nfunction M.twice(v) return v * 2 end\nreturn M\n",
	})
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "sum", map[string]any{"a": 2, "b": 3})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if !strings.Contains(string(raw), `"sum":5`) || !strings.Contains(string(raw), `"doubled":4`) {
		t.Fatalf("module result = %s", raw)
	}
}

func TestLuaRuntimeRequireReloadReloadsModules(t *testing.T) {
	entry := `
local store = require("store")
function invoke() return {value = store.value} end
`
	dir, m := makeLuaExtWithModules(t, entry, map[string]string{
		"store.lua": "return {value = 1}\n",
	})
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if raw, err := rt.Invoke(context.Background(), "x", nil); err != nil || !strings.Contains(string(raw), `"value":1`) {
		t.Fatalf("before reload = %s err=%v", raw, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "store.lua"), []byte("return {value = 2}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rt.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if raw, err := rt.Invoke(context.Background(), "x", nil); err != nil || !strings.Contains(string(raw), `"value":2`) {
		t.Fatalf("after reload = %s err=%v", raw, err)
	}
}

func TestLuaRuntimeRequireRefusesEscapeAndMissing(t *testing.T) {
	entry := `
function invoke(name)
  local ok, err = pcall(require, name)
  return {ok = ok, err = tostring(err)}
end
`
	dir, m := makeLuaExtWithModules(t, entry, map[string]string{"store.lua": "return {}\n"})
	// A module file exists next to the extension directory but must be unreachable.
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "outside.lua"), []byte("return {secret = true}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	for _, name := range []string{"../outside", "/etc/passwd", "absent", "store.lua.bak"} {
		raw, err := rt.Invoke(context.Background(), name, map[string]any{"path": name})
		if err != nil {
			t.Fatalf("invoke %q: %v", name, err)
		}
		if !strings.Contains(string(raw), `"ok":false`) {
			t.Errorf("require(%q) did not fail: %s", name, raw)
		}
	}
	raw, err := rt.Invoke(context.Background(), "store", map[string]any{"path": "store"})
	if err != nil || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("require(store) = %s err=%v", raw, err)
	}
}

func TestLuaRuntimeRequireLimits(t *testing.T) {
	entry := `
function invoke(name)
  local ok, err = pcall(require, name)
  return {ok = ok, err = tostring(err)}
end
`
	big := "return { text = '" + strings.Repeat("x", 2048) + "' }\n"
	dir, m := makeLuaExtWithModules(t, entry, map[string]string{
		"big.lua": big,
		"ok.lua":  "return {}\n",
	})
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second, MaxModuleBytes: 256})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "big", map[string]any{"name": "big"})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if !strings.Contains(string(raw), `"ok":false`) || !strings.Contains(string(raw), "exceeds 256 bytes") {
		t.Fatalf("module size limit = %s", raw)
	}
	raw, err = rt.Invoke(context.Background(), "ok", map[string]any{"name": "ok"})
	if err != nil || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("small module = %s err=%v", raw, err)
	}
}

// EOF: "lua_require_test.go"
