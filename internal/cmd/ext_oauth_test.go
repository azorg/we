// File: "ext_oauth_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

func TestHostOAuthDeviceAndRefresh(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "")
	var mu sync.Mutex
	var forms []map[string]string
	tokenCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		mu.Lock()
		forms = append(forms, form)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/device":
			_, _ = fmt.Fprint(w, `{"device_code":"dc","user_code":"UC-1","verification_uri":"`+srvURL(r)+`/verify","expires_in":600,"interval":5,"hidden":"x"}`)
		case "/token":
			mu.Lock()
			tokenCalls++
			call := tokenCalls
			mu.Unlock()
			switch form["grant_type"] {
			case "urn:ietf:params:oauth:grant-type:device_code":
				if call == 1 {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = fmt.Fprint(w, `{"error":"authorization_pending"}`)
					return
				}
				_, _ = fmt.Fprint(w, `{"access_token":"acc1","token_type":"Bearer","refresh_token":"ref1","expires_in":3600,"hidden":"x"}`)
			case "refresh_token":
				if form["refresh_token"] != "ref1" || form["client_secret"] != "sec" {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = fmt.Fprint(w, `{"error":"invalid_grant"}`)
					return
				}
				_, _ = fmt.Fprint(w, `{"access_token":"acc2","token_type":"Bearer","refresh_token":"ref2"}`)
			default:
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprint(w, `{"error":"unsupported_grant_type"}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	script := `
function register()
  return {tools={{name="probe", description="oauth probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  local d = we.oauth.device_start({provider = "dynoauth", endpoint = args.url .. "/device", client_id = "cid", scope = "read"})
  local p1 = we.oauth.token({provider = "dynoauth", endpoint = args.url .. "/token", client_id = "cid",
    grant_type = "urn:ietf:params:oauth:grant-type:device_code", device_code = d.device_code})
  local p2 = we.oauth.token({provider = "dynoauth", endpoint = args.url .. "/token", client_id = "cid",
    grant_type = "urn:ietf:params:oauth:grant-type:device_code", device_code = d.device_code})
  local r = we.oauth.token({provider = "dynoauth", endpoint = args.url .. "/token", client_id = "cid",
    client_secret = "sec", grant_type = "refresh_token", refresh_token = p2.refresh_token})
  return {user_code = d.user_code, verify = d.verification_uri, pending = p1.error,
    at = p2.access_token, rt = p2.refresh_token, hidden = p2.hidden,
    at2 = r.access_token, rt2 = r.refresh_token}
end
`
	manifest := `name: oauthprobe
version: 0.1.0
api_version: "1"
runtime: lua
description: oauth probe
entry: main.lua
permissions:
  net: [127.0.0.1]
  auth: [dynoauth]
`
	extDir := writeExtFiles(t, t.TempDir(), "oauthprobe", manifest, script)
	host := newExtHost(t.TempDir(), false, 3*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, t.TempDir(), false, []string{extDir}, true, 3*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, _ := reg.Get("probe")
	input, _ := json.Marshal(map[string]any{"url": srv.URL})
	callRes, err := tool.Handler(context.Background(), t.TempDir(), input, tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatal(err)
	}
	if out["user_code"] != "UC-1" || out["verify"] != srv.URL+"/verify" || out["pending"] != "authorization_pending" ||
		out["at"] != "acc1" || out["rt"] != "ref1" || out["at2"] != "acc2" || out["rt2"] != "ref2" || out["hidden"] != nil {
		t.Fatalf("result = %#v", out)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(forms) != 4 {
		t.Fatalf("forms = %d: %#v", len(forms), forms)
	}
	if forms[0]["client_id"] != "cid" || forms[0]["scope"] != "read" {
		t.Fatalf("device form = %#v", forms[0])
	}
	if forms[1]["grant_type"] != "urn:ietf:params:oauth:grant-type:device_code" || forms[1]["device_code"] != "dc" {
		t.Fatalf("token form = %#v", forms[1])
	}
	if forms[3]["refresh_token"] != "ref1" || forms[3]["client_secret"] != "sec" {
		t.Fatalf("refresh form = %#v", forms[3])
	}

	// Permissions: both auth allowlist and net list are required.
	for _, tc := range []struct {
		perms string
		want  string
	}{
		{"  auth: [dynoauth]\n", "permission denied: oauth.device_start endpoint"},
		{"  net: [127.0.0.1]\n", "permission denied: oauth.device_start provider"},
	} {
		denyManifest := "name: oauthdeny\nversion: 0.1.0\napi_version: \"1\"\nruntime: lua\ndescription: deny\nentry: main.lua\npermissions:\n" + tc.perms
		denyScript := `
function register() return {tools={{name="deny", description="deny", schema={type="object"}}}, hooks={}} end
function invoke(name, args)
  local ok, err = pcall(function() return we.oauth.device_start({provider="dynoauth", endpoint=args.url.."/device", client_id="cid"}) end)
  return {ok = ok, err = tostring(err)}
end
`
		denyDir := writeExtFiles(t, t.TempDir(), "oauthdeny", denyManifest, denyScript)
		reg2 := tools.NewRegistry()
		res2, err := registerExtensionToolsFullHost(reg2, t.TempDir(), false, []string{denyDir}, true, 3*time.Second, newExtHost(t.TempDir(), false, 3*time.Second, nil))
		if err != nil {
			t.Fatal(err)
		}
		defer res2.cleanup()
		tool2, _ := reg2.Get("deny")
		r2, _ := tool2.Handler(context.Background(), t.TempDir(), input, tools.StrictPolicy())
		if !strings.Contains(r2.Output, tc.want) {
			t.Fatalf("deny %s = %s, want %q", tc.perms, r2.Output, tc.want)
		}
	}
}

func srvURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// EOF: "ext_oauth_test.go"
