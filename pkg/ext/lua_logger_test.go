// File: "lua_logger_test.go"

package ext

import (
	"context"
	"strings"
	"testing"
)

func TestLuaLogger(t *testing.T) {
	script := `
function invoke(name, args)
  if name == "ok" then
    we.logger.info("started", {count = 3, ok = true, mode = "fast"})
    we.logger.flood("flood-line")
    we.logger.trace("trace-line")
    we.logger.debug("debug-line")
    we.logger.warn("warn-line")
    we.logger.error("error-line")
    return "ok"
  elseif name == "no-perm" then
    we.logger.info("nope")
  elseif name == "bad-msg" then
    we.logger.info("")
  elseif name == "bad-fields" then
    we.logger.info("msg", "not-a-table")
  elseif name == "nested" then
    we.logger.info("msg", {a = {}})
  elseif name == "many" then
    local f = {}
    for i = 1, 40 do f["k" .. i] = i end
    we.logger.info("msg", f)
  elseif name == "big" then
    we.logger.info(string.rep("a", 5000))
  end
end
`
	dir, m := makeLuaExt(t, script)
	type record struct {
		level  string
		msg    string
		fields map[string]any
	}
	var got []record
	m.Permissions = map[string]any{"log": true}
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		Log: func(level, msg string, fields map[string]any) error {
			got = append(got, record{level, msg, fields})
			return nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if _, err := rt.Invoke(context.Background(), "ok", nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 {
		t.Fatalf("records = %d, want 6", len(got))
	}
	wantLevels := []string{"info", "flood", "trace", "debug", "warn", "error"}
	for i, level := range wantLevels {
		if got[i].level != level {
			t.Fatalf("record %d level = %q, want %q", i, got[i].level, level)
		}
	}
	f := got[0].fields
	if f["count"] != float64(3) || f["ok"] != true || f["mode"] != "fast" {
		t.Fatalf("fields = %#v", f)
	}
	for _, name := range []string{"bad-msg", "bad-fields", "nested", "many", "big"} {
		if _, err := rt.Invoke(context.Background(), name, nil); err == nil {
			t.Fatalf("%s: expected validation error", name)
		} else if !strings.Contains(err.Error(), "logger") {
			t.Fatalf("%s: error = %v", name, err)
		}
	}

	noPermDir, noPermManifest := makeLuaExt(t, script)
	noPermManifest.Permissions = map[string]any{}
	rt2, err := StartLua(noPermDir, noPermManifest, LuaOptions{Capabilities: LuaCapabilities{
		Log: func(string, string, map[string]any) error { t.Fatal("called without permission"); return nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "no-perm", nil); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("expected permission denial, got %v", err)
	}

	noSinkDir, noSinkManifest := makeLuaExt(t, `function invoke() we.logger.info("x") end`)
	noSinkManifest.Permissions = map[string]any{"log": true}
	rt3, err := StartLua(noSinkDir, noSinkManifest, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rt3.Close()
	if _, err := rt3.Invoke(context.Background(), "x", nil); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("expected unavailable error, got %v", err)
	}
}

// EOF: "lua_logger_test.go"
