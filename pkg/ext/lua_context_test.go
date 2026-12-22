// File: "lua_context_test.go"

package ext

import (
	"context"
	"encoding/json"
	"testing"
)

func TestLuaContextAndStorageExtensions(t *testing.T) {
	script := `
function invoke(name, args)
  if name == "ctx" then
    return {sid = ctx.session_id, wd = ctx.workdir, timeout = ctx.timeout_ms > 0}
  elseif name == "storage" then
    we.storage.set("a:1", "x")
    we.storage.set("a:2", "y")
    we.storage.set("other", "z")
    local deleted = we.storage.delete("a:1")
    local missing = we.storage.delete("missing")
    local all = we.storage.list()
    local pref = we.storage.list("a:")
    local ns = we.storage.namespace("a")
    local nget = ns.get("2")
    ns.set("3", "w")
    local ndel = ns.delete("2")
    local after = ns.list()
    return {deleted = deleted, missing = missing, all = all, pref = pref,
      nget = nget, ndel = ndel, after = after}
  elseif name == "badns" then
    we.storage.namespace("bad name")
  end
end
`
	dir, m := makeLuaExt(t, script)
	sid, wd := "sess-1", "/ws"
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		Context: func() (string, string) { return sid, wd },
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	invoke := func(name string) map[string]any {
		t.Helper()
		raw, err := rt.Invoke(context.Background(), name, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	got := invoke("ctx")
	if got["sid"] != "sess-1" || got["wd"] != "/ws" || got["timeout"] != true {
		t.Fatalf("ctx = %#v", got)
	}
	sid, wd = "sess-2", "/ws2"
	got = invoke("ctx")
	if got["sid"] != "sess-2" || got["wd"] != "/ws2" {
		t.Fatalf("ctx update = %#v", got)
	}

	got = invoke("storage")
	if got["deleted"] != true || got["missing"] != false || got["nget"] != "y" || got["ndel"] != true {
		t.Fatalf("storage result = %#v", got)
	}
	all, _ := got["all"].([]any)
	if len(all) != 2 || all[0] != "a:2" || all[1] != "other" {
		t.Fatalf("all = %#v", got["all"])
	}
	pref, _ := got["pref"].([]any)
	if len(pref) != 1 || pref[0] != "a:2" {
		t.Fatalf("pref = %#v", got["pref"])
	}
	after, _ := got["after"].([]any)
	if len(after) != 1 || after[0] != "3" {
		t.Fatalf("after = %#v", got["after"])
	}
	if _, err := rt.Invoke(context.Background(), "badns", nil); err == nil {
		t.Fatal("invalid namespace accepted")
	}
}

// EOF: "lua_context_test.go"
