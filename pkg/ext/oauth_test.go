// File: "oauth_test.go"

package ext

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLuaOAuthDeviceAndToken(t *testing.T) {
	script := `
function invoke(name, args)
  if name == "device" then
    return we.oauth.device_start(args)
  elseif name == "token" then
    return we.oauth.token(args)
  end
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"net": []any{"oauth.example"}, "auth": []any{"dyn"}}
	var endpoint string
	var form map[string]string
	next := map[string]any{}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: 2 * time.Second, Capabilities: LuaCapabilities{
		OAuthPostForm: func(_ context.Context, ep string, fm map[string]string) (map[string]any, error) {
			endpoint, form = ep, fm
			return next, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	next = map[string]any{
		"device_code": "dc", "user_code": "UC", "verification_uri": "https://oauth.example/device",
		"verification_uri_complete": "https://oauth.example/device?code=UC", "expires_in": float64(600),
		"interval": float64(5), "extra_secret": "hidden",
	}
	raw, err := rt.Invoke(context.Background(), "device", map[string]any{
		"provider": "dyn", "endpoint": "https://oauth.example/device", "client_id": "cid", "scope": "read",
	})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out["device_code"] != "dc" || out["user_code"] != "UC" || out["verification_uri"] != "https://oauth.example/device" ||
		out["expires_in"] != float64(600) || out["interval"] != float64(5) || out["extra_secret"] != nil {
		t.Fatalf("device = %s", raw)
	}
	if endpoint != "https://oauth.example/device" || form["client_id"] != "cid" || form["scope"] != "read" {
		t.Fatalf("device form = %s %#v", endpoint, form)
	}

	next = map[string]any{
		"access_token": "at", "token_type": "Bearer", "refresh_token": "rt", "scope": "read",
		"expires_in": float64(3600), "id_token": "id", "base_url": "hidden",
	}
	raw, err = rt.Invoke(context.Background(), "token", map[string]any{
		"provider": "dyn", "endpoint": "https://oauth.example/token", "client_id": "cid",
		"client_secret": "sec", "grant_type": "urn:ietf:params:oauth:grant-type:device_code",
		"device_code": "dc",
	})
	if err != nil {
		t.Fatal(err)
	}
	out = nil
	_ = json.Unmarshal(raw, &out)
	if out["access_token"] != "at" || out["refresh_token"] != "rt" || out["token_type"] != "Bearer" ||
		out["expires_in"] != float64(3600) || out["id_token"] != "id" || out["base_url"] != nil {
		t.Fatalf("token = %s", raw)
	}
	if form["grant_type"] != "urn:ietf:params:oauth:grant-type:device_code" || form["device_code"] != "dc" ||
		form["client_secret"] != "sec" || form["client_id"] != "cid" {
		t.Fatalf("token form = %#v", form)
	}
	next = map[string]any{"error": "authorization_pending"}
	raw, err = rt.Invoke(context.Background(), "token", map[string]any{
		"provider": "dyn", "endpoint": "https://oauth.example/token", "client_id": "cid",
		"grant_type": "urn:ietf:params:oauth:grant-type:device_code", "device_code": "dc",
	})
	if err != nil {
		t.Fatal(err)
	}
	out = nil
	_ = json.Unmarshal(raw, &out)
	if out["error"] != "authorization_pending" || out["access_token"] != nil {
		t.Fatalf("pending = %s", raw)
	}
	next = map[string]any{"access_token": "at2", "refresh_token": "rt2"}
	if _, err := rt.Invoke(context.Background(), "token", map[string]any{
		"provider": "dyn", "endpoint": "https://oauth.example/token", "client_id": "cid",
		"grant_type": "refresh_token", "refresh_token": "rt",
	}); err != nil {
		t.Fatal(err)
	}
	if form["grant_type"] != "refresh_token" || form["refresh_token"] != "rt" {
		t.Fatalf("refresh form = %#v", form)
	}

	for _, args := range []map[string]any{
		{"provider": "other", "endpoint": "https://oauth.example/device", "client_id": "cid"},
		{"provider": "dyn", "endpoint": "https://other.example/device", "client_id": "cid"},
		{"provider": "dyn", "endpoint": "not-a-url", "client_id": "cid"},
		{"provider": "dyn", "endpoint": "https://oauth.example/device"},
	} {
		if _, err := rt.Invoke(context.Background(), "device", args); err == nil {
			t.Errorf("invalid device args accepted: %#v", args)
		}
	}
	for _, args := range []map[string]any{
		{"provider": "dyn", "endpoint": "https://oauth.example/token", "client_id": "cid", "grant_type": "password"},
		{"provider": "dyn", "endpoint": "https://oauth.example/token", "client_id": "cid", "grant_type": "refresh_token"},
		{"provider": "dyn", "endpoint": "https://oauth.example/token", "client_id": "cid", "grant_type": "urn:ietf:params:oauth:grant-type:device_code"},
		{"provider": "dyn", "endpoint": "https://oauth.example/token", "client_id": "cid", "grant_type": "authorization_code"},
	} {
		if _, err := rt.Invoke(context.Background(), "token", args); err == nil || !strings.Contains(err.Error(), "oauth.token") {
			t.Errorf("invalid token args %#v error = %v", args, err)
		}
	}
}

// EOF: "oauth_test.go"
