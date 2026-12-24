// File: "model_api_test.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestLuaModelAPI(t *testing.T) {
	script := `
function invoke(name, args)
  if name == "list" then
    return we.model.list()
  elseif name == "current" then
    return we.model.current()
  elseif name == "select" then
    return we.model.select(args.ref)
  end
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"model": true}
	current := "mock/m1"
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		ModelList: func() (any, error) {
			return []any{
				map[string]any{"ref": "mock/m1", "provider": "mock", "model": "m1", "context_window": 128000},
				map[string]any{"ref": "mock/m2", "provider": "mock", "model": "m2"},
			}, nil
		},
		ModelCurrent: func() (string, error) { return current, nil },
		ModelSelect: func(ref string) error {
			if ref != "mock/m2" {
				return errors.New("unknown model")
			}
			current = ref
			return nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil || len(list) != 2 || list[0]["ref"] != "mock/m1" || list[0]["context_window"] != float64(128000) {
		t.Fatalf("list = %s err=%v", raw, err)
	}
	raw, err = rt.Invoke(context.Background(), "current", nil)
	if err != nil || string(raw) != `"mock/m1"` {
		t.Fatalf("current = %s err=%v", raw, err)
	}
	if _, err := rt.Invoke(context.Background(), "select", map[string]any{"ref": "mock/m2"}); err != nil {
		t.Fatal(err)
	}
	raw, _ = rt.Invoke(context.Background(), "current", nil)
	if string(raw) != `"mock/m2"` {
		t.Fatalf("current after select = %s", raw)
	}
	if _, err := rt.Invoke(context.Background(), "select", map[string]any{"ref": "mock/unknown"}); err == nil || !strings.Contains(err.Error(), "unknown model") {
		t.Fatalf("unknown select error = %v", err)
	}
	if _, err := rt.Invoke(context.Background(), "select", map[string]any{"ref": " "}); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("empty select error = %v", err)
	}

	noPermDir, noPerm := makeLuaExt(t, script)
	noPerm.Permissions = map[string]any{}
	rt2, err := StartLua(noPermDir, noPerm, LuaOptions{Capabilities: LuaCapabilities{
		ModelCurrent: func() (string, error) { return "x/y", nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "current", nil); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("no-permission error = %v", err)
	}
}

// EOF: "model_api_test.go"
