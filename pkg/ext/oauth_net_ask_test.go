// File: "oauth_net_ask_test.go"

package ext

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLuaOAuthNetAsk(t *testing.T) {
	script := `
function invoke(name, args)
  if args.op == "device" then
    local d = we.oauth.device_start({provider = "dyn", endpoint = args.url, client_id = "cid", scope = "read"})
    return {device_code = d.device_code, user_code = d.user_code, verify = d.verification_uri}
  elseif args.op == "token" then
    local t = we.oauth.token({provider = "dyn", endpoint = args.url, client_id = "cid", grant_type = "client_credentials"})
    return {access_token = t.access_token, token_type = t.token_type}
  end
end
`
	t.Run("static_net_allowed", func(t *testing.T) {
		dir, m := makeLuaExt(t, script)
		m.Permissions = map[string]any{"net": []any{"static.example"}, "auth": []any{"dyn"}}
		calls := 0
		rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
			OAuthPostForm: func(_ context.Context, endpoint string, form map[string]string) (map[string]any, error) {
				calls++
				if form["grant_type"] == "client_credentials" {
					return map[string]any{"access_token": "at", "token_type": "Bearer"}, nil
				}
				return map[string]any{"device_code": "dc", "user_code": "uc", "verification_uri": "https://static.example/verify"}, nil
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		defer rt.Close()
		if _, err := rt.Invoke(context.Background(), "x", map[string]any{"op": "device", "url": "https://static.example/device"}); err != nil {
			t.Fatal(err)
		}
		if _, err := rt.Invoke(context.Background(), "x", map[string]any{"op": "token", "url": "https://static.example/token"}); err != nil {
			t.Fatal(err)
		}
		if calls != 2 {
			t.Fatalf("calls = %d, want 2", calls)
		}
	})

	t.Run("no_net_no_net_ask_denied", func(t *testing.T) {
		dir, m := makeLuaExt(t, script)
		m.Permissions = map[string]any{"auth": []any{"dyn"}}
		calls := 0
		rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
			OAuthPostForm: func(context.Context, string, map[string]string) (map[string]any, error) {
				calls++
				return nil, nil
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		defer rt.Close()
		for _, op := range []struct{ name, url string }{
			{"device", "https://unlisted.example/device"},
			{"token", "https://unlisted.example/token"},
		} {
			if _, err := rt.Invoke(context.Background(), "x", map[string]any{"op": op.name, "url": op.url}); err == nil || !strings.Contains(err.Error(), "permission denied") {
				t.Fatalf("%s error = %v", op.name, err)
			}
		}
		if calls != 0 {
			t.Fatalf("calls = %d, want 0", calls)
		}
	})

	t.Run("net_ask_passes_to_host", func(t *testing.T) {
		dir, m := makeLuaExt(t, script)
		m.Permissions = map[string]any{"net-ask": true, "auth": []any{"dyn"}}
		var endpoints []string
		rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
			OAuthPostForm: func(_ context.Context, endpoint string, form map[string]string) (map[string]any, error) {
				endpoints = append(endpoints, endpoint)
				if form["grant_type"] == "client_credentials" {
					if form["client_id"] != "cid" {
						t.Fatalf("token form = %#v", form)
					}
					return map[string]any{"access_token": "at", "token_type": "Bearer"}, nil
				}
				if form["client_id"] != "cid" || form["scope"] != "read" {
					t.Fatalf("device form = %#v", form)
				}
				return map[string]any{"device_code": "dc", "user_code": "uc", "verification_uri": "https://unlisted.example/verify"}, nil
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		defer rt.Close()
		if _, err := rt.Invoke(context.Background(), "x", map[string]any{"op": "device", "url": "https://unlisted.example/device"}); err != nil {
			t.Fatal(err)
		}
		if _, err := rt.Invoke(context.Background(), "x", map[string]any{"op": "token", "url": "https://unlisted.example/token"}); err != nil {
			t.Fatal(err)
		}
		if len(endpoints) != 2 || endpoints[0] != "https://unlisted.example/device" || endpoints[1] != "https://unlisted.example/token" {
			t.Fatalf("endpoints = %#v", endpoints)
		}
	})
}

// EOF: "oauth_net_ask_test.go"
