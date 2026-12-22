// File: "net_ask_test.go"

package ext

import (
	"context"
	"strings"
	"testing"
)

func TestLuaNetAskPermission(t *testing.T) {
	script := `
function invoke(name, args)
  return we.net.request("GET", args.url)
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"net-ask": true}
	var plain, unlisted int
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		NetRequest: func(context.Context, string, string, map[string]any) (any, error) {
			plain++
			return map[string]any{"status": 200, "via": "plain"}, nil
		},
		NetRequestUnlisted: func(context.Context, string, string, map[string]any) (any, error) {
			unlisted++
			return map[string]any{"status": 200, "via": "unlisted"}, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "x", map[string]any{"url": "https://unlisted.example/x"})
	if err != nil {
		t.Fatal(err)
	}
	if plain != 0 || unlisted != 1 || !strings.Contains(string(raw), `"via":"unlisted"`) {
		t.Fatalf("unlisted call plain=%d unlisted=%d raw=%s", plain, unlisted, raw)
	}

	allowDir, allowMan := makeLuaExt(t, script)
	allowMan.Permissions = map[string]any{"net": []any{"allowed.example"}, "net-ask": true}
	rtAllow, err := StartLua(allowDir, allowMan, LuaOptions{Capabilities: LuaCapabilities{
		NetRequest: func(context.Context, string, string, map[string]any) (any, error) {
			plain++
			return map[string]any{"status": 200, "via": "plain"}, nil
		},
		NetRequestUnlisted: func(context.Context, string, string, map[string]any) (any, error) {
			unlisted++
			return map[string]any{"status": 200, "via": "unlisted"}, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rtAllow.Close()
	raw, err = rtAllow.Invoke(context.Background(), "x", map[string]any{"url": "https://allowed.example/x"})
	if err != nil {
		t.Fatal(err)
	}
	if plain != 1 || unlisted != 1 || !strings.Contains(string(raw), `"via":"plain"`) {
		t.Fatalf("allowed call plain=%d unlisted=%d raw=%s", plain, unlisted, raw)
	}

	noAskDir, noAsk := makeLuaExt(t, script)
	noAsk.Permissions = map[string]any{}
	called := false
	rt2, err := StartLua(noAskDir, noAsk, LuaOptions{Capabilities: LuaCapabilities{
		NetRequestUnlisted: func(context.Context, string, string, map[string]any) (any, error) {
			called = true
			return nil, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "x", map[string]any{"url": "https://unlisted.example/x"}); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("no net-ask error = %v", err)
	}
	if called {
		t.Fatal("unlisted callback called without net-ask")
	}
}

// EOF: "net_ask_test.go"
