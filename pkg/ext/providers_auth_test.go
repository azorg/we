// File: "providers_auth_test.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestLuaProvidersAndAuth(t *testing.T) {
	script := `
function invoke(name, args)
  if name == "providers" then
    local reg = we.providers.register({name = "dyn", api = "openai-completions", models = {"m1"}})
    local rem = we.providers.remove("dyn")
    return {reg = reg, rem = rem}
  elseif name == "auth" then
    local set = we.auth.set("dyn", "oauth", "tok")
    local st = we.auth.status("dyn")
    local del = we.auth.delete("dyn")
    return {set = set, stored = st.stored, typ = st.type, del = del}
  elseif name == "badtype" then
    return we.auth.set("dyn", "password", "tok")
  elseif name == "badsecret" then
    return we.auth.set("dyn", "oauth", "bad\nsecret")
  elseif name == "other" then
    return we.auth.status("other")
  end
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"providers": true, "auth": []any{"dyn"}}
	var registered, removed, provider, typ, secret, deleted string
	status := map[string]any{"provider": "dyn", "stored": true, "type": "oauth"}
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		ProviderRegister: func(spec map[string]any) error {
			registered = spec["name"].(string)
			return nil
		},
		ProviderRemove: func(name string) error { removed = name; return nil },
		AuthSet: func(p, t, s string) error {
			provider, typ, secret = p, t, s
			return nil
		},
		AuthStatus: func(p string) (map[string]any, error) {
			if p == "dyn" {
				return status, nil
			}
			return map[string]any{"provider": p, "stored": false}, nil
		},
		AuthDelete: func(p string) error { deleted = p; return nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "providers", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out["reg"] != true || out["rem"] != true || registered != "dyn" || removed != "dyn" {
		t.Fatalf("providers = %s reg=%q rem=%q", raw, registered, removed)
	}
	raw, err = rt.Invoke(context.Background(), "auth", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(raw, &out)
	if out["set"] != true || out["stored"] != true || out["typ"] != "oauth" || out["del"] != true {
		t.Fatalf("auth = %s", raw)
	}
	if provider != "dyn" || typ != "oauth" || secret != "tok" || deleted != "dyn" {
		t.Fatalf("auth calls = %q %q %q %q", provider, typ, secret, deleted)
	}
	for _, name := range []string{"badtype", "badsecret"} {
		if _, err := rt.Invoke(context.Background(), name, nil); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if _, err := rt.Invoke(context.Background(), "other", nil); err == nil {
		t.Fatal("unlisted auth provider accepted")
	}

	// Without permissions both APIs are denied.
	denyDir, deny := makeLuaExt(t, script)
	deny.Permissions = map[string]any{}
	rt2, err := StartLua(denyDir, deny, LuaOptions{Capabilities: LuaCapabilities{
		ProviderRegister: func(map[string]any) error { return errors.New("unexpected") },
		AuthSet:          func(string, string, string) error { return errors.New("unexpected") },
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "providers", nil); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("providers denied error = %v", err)
	}
	if _, err := rt2.Invoke(context.Background(), "auth", nil); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("auth denied error = %v", err)
	}
}

// EOF: "providers_auth_test.go"
