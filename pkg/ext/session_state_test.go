// File: "session_state_test.go"

package ext

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

func TestLuaSessionState(t *testing.T) {
	script := `
function invoke(name, args)
  if name == "state" then
    local ok = we.session.state.set("k", {v = 1})
    we.session.state.set("a", "x")
    local got = we.session.state.get("k")
    local missing = we.session.state.get("missing") == nil
    local keys = we.session.state.list()
    local deleted = we.session.state.delete("k")
    local deleted2 = we.session.state.delete("k")
    return {ok = ok, v = got.v, missing = missing, keys = keys,
      deleted = deleted, deleted2 = deleted2, after = we.session.state.list()}
  elseif name == "badkey" then
    we.session.state.set("bad\nkey", 1)
  elseif name == "big" then
    we.session.state.set("k", string.rep("x", 70000))
  elseif name == "get" then
    return we.session.state.get("k")
  end
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"session-state": true}
	values := map[string]any{}
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		SessionStateGet: func(key string) (any, bool, error) {
			v, ok := values[key]
			return v, ok, nil
		},
		SessionStateSet: func(key string, value any) error {
			values[key] = value
			return nil
		},
		SessionStateDelete: func(key string) (bool, error) {
			if _, ok := values[key]; !ok {
				return false, nil
			}
			delete(values, key)
			return true, nil
		},
		SessionStateList: func() ([]string, error) {
			keys := make([]string, 0, len(values))
			for k := range values {
				keys = append(keys, k)
			}
			sort.Sort(sort.Reverse(sort.StringSlice(keys)))
			return keys, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "state", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["v"] != float64(1) || out["missing"] != true || out["deleted"] != true || out["deleted2"] != false {
		t.Fatalf("state = %#v", out)
	}
	keys, _ := out["keys"].([]any)
	if len(keys) != 2 || keys[0] != "a" || keys[1] != "k" {
		t.Fatalf("keys not sorted = %#v", out["keys"])
	}
	after, _ := out["after"].([]any)
	if len(after) != 1 || after[0] != "a" {
		t.Fatalf("after = %#v", out["after"])
	}
	if _, err := rt.Invoke(context.Background(), "badkey", nil); err == nil || !strings.Contains(err.Error(), "invalid key") {
		t.Fatalf("bad key error = %v", err)
	}
	if _, err := rt.Invoke(context.Background(), "big", nil); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("big value error = %v", err)
	}

	noPermDir, noPermManifest := makeLuaExt(t, script)
	noPermManifest.Permissions = map[string]any{}
	rt2, err := StartLua(noPermDir, noPermManifest, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "state", nil); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("permission error = %v", err)
	}

	noHostDir, noHostManifest := makeLuaExt(t, `function invoke() return we.session.state.list() end`)
	noHostManifest.Permissions = map[string]any{"session-state": true}
	rt3, err := StartLua(noHostDir, noHostManifest, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rt3.Close()
	if _, err := rt3.Invoke(context.Background(), "x", nil); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("unavailable error = %v", err)
	}
}

// EOF: "session_state_test.go"
