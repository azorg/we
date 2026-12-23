// File: "ext_oauth_flow_test.go"

package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

func TestHostOAuthBrowserPKCE(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "")
	var mu sync.Mutex
	var tokenForm map[string]string
	var challenge string
	tokenCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			_, _ = fmt.Fprintf(w, `{"authorization_endpoint":"%s/authorize","token_endpoint":"%s/token","registration_endpoint":"%s/register"}`, base, base, base)
		case "/register":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["client_name"] != "we" {
				http.Error(w, "bad registration", http.StatusBadRequest)
				return
			}
			_, _ = fmt.Fprint(w, `{"client_id":"dyn-client","client_secret":"sec"}`)
		case "/token":
			_ = r.ParseForm()
			form := map[string]string{}
			for k := range r.PostForm {
				form[k] = r.PostForm.Get(k)
			}
			mu.Lock()
			tokenForm = form
			tokenCalls++
			mu.Unlock()
			if form["code"] != "the-code" || form["client_id"] != "dyn-client" || form["client_secret"] != "sec" {
				http.Error(w, "bad token", http.StatusBadRequest)
				return
			}
			sum := sha256.Sum256([]byte(form["code_verifier"]))
			mu.Lock()
			ch := challenge
			mu.Unlock()
			if base64.RawURLEncoding.EncodeToString(sum[:]) != ch {
				http.Error(w, "pkce mismatch", http.StatusBadRequest)
				return
			}
			_, _ = fmt.Fprint(w, `{"access_token":"tok-1","token_type":"Bearer","refresh_token":"ref-1","expires_in":3600,"hidden":"x"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	script := `
function register()
  return {tools={{name="probe", description="oauth flow probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  if args.op == "start" then
    return we.oauth.authorize_start({provider = "oauthweb", issuer = args.issuer, scope = "read", timeout_ms = 10000})
  elseif args.op == "poll" then
    return we.oauth.authorize_poll(args.handle)
  elseif args.op == "cancel" then
    return we.oauth.authorize_cancel(args.handle)
  end
end
`
	manifest := `name: oauthweb
version: 0.1.0
api_version: "1"
runtime: lua
description: oauth browser probe
entry: main.lua
permissions:
  net: [127.0.0.1]
  auth: [oauthweb]
`
	extDir := writeExtFiles(t, t.TempDir(), "oauthweb", manifest, script)
	host := newExtHost(t.TempDir(), false, 3*time.Second, nil)
	var opened string
	host.openURL = func(raw string) error { opened = raw; return nil }
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, t.TempDir(), false, []string{extDir}, true, 3*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, _ := reg.Get("probe")
	call := func(args map[string]any) map[string]any {
		t.Helper()
		in, _ := json.Marshal(args)
		r, err := tool.Handler(context.Background(), t.TempDir(), in, tools.StrictPolicy())
		if err != nil || r.IsError {
			t.Fatalf("call %#v = %+v err=%v", args, r, err)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(r.Output), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	start := call(map[string]any{"op": "start", "issuer": srv.URL})
	handle, _ := start["handle"].(string)
	authURL, _ := start["url"].(string)
	redirectURI, _ := start["redirect_uri"].(string)
	if handle == "" || !strings.HasPrefix(authURL, srv.URL+"/authorize?") || !strings.HasPrefix(redirectURI, "http://127.0.0.1:") || start["opened"] != true {
		t.Fatalf("start = %#v", start)
	}
	if opened != authURL {
		t.Fatalf("opened = %q, want %q", opened, authURL)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	mu.Lock()
	challenge = q.Get("code_challenge")
	mu.Unlock()
	if q.Get("response_type") != "code" || q.Get("client_id") != "dyn-client" || q.Get("code_challenge_method") != "S256" ||
		q.Get("redirect_uri") != redirectURI || q.Get("scope") != "read" || q.Get("state") == "" || challenge == "" {
		t.Fatalf("auth query = %v", q)
	}
	if pending := call(map[string]any{"op": "poll", "handle": handle}); pending["pending"] != true {
		t.Fatalf("pending = %#v", pending)
	}
	cb := redirectURI + "?code=the-code&state=" + url.QueryEscape(q.Get("state"))
	resp, err := http.Get(cb)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("callback = %v %v", resp, err)
	}
	_ = resp.Body.Close()
	tok := call(map[string]any{"op": "poll", "handle": handle})
	if tok["access_token"] != "tok-1" || tok["refresh_token"] != "ref-1" || tok["token_type"] != "Bearer" || tok["hidden"] != nil {
		t.Fatalf("token = %#v", tok)
	}
	mu.Lock()
	if tokenCalls != 1 || tokenForm["grant_type"] != "authorization_code" || tokenForm["redirect_uri"] != redirectURI {
		t.Fatalf("token form = %#v calls=%d", tokenForm, tokenCalls)
	}
	mu.Unlock()
	// Second poll after completion fails.
	in, _ := json.Marshal(map[string]any{"op": "poll", "handle": handle})
	if r, _ := tool.Handler(context.Background(), t.TempDir(), in, tools.StrictPolicy()); !r.IsError || !strings.Contains(r.Output, "unknown or expired") {
		t.Fatalf("second poll = %+v", r)
	}

	// Cancel closes and removes the flow.
	start2 := call(map[string]any{"op": "start", "issuer": srv.URL})
	handle2, _ := start2["handle"].(string)
	in, _ = json.Marshal(map[string]any{"op": "cancel", "handle": handle2})
	if r, _ := tool.Handler(context.Background(), t.TempDir(), in, tools.StrictPolicy()); r.IsError || strings.TrimSpace(r.Output) != "true" {
		t.Fatalf("cancel = %+v", r)
	}
	in, _ = json.Marshal(map[string]any{"op": "poll", "handle": handle2})
	if r, _ := tool.Handler(context.Background(), t.TempDir(), in, tools.StrictPolicy()); !r.IsError || !strings.Contains(r.Output, "unknown or expired") {
		t.Fatalf("poll after cancel = %+v", r)
	}

	// Callback error becomes {error=code}.
	start3 := call(map[string]any{"op": "start", "issuer": srv.URL})
	handle3, _ := start3["handle"].(string)
	parsed3, _ := url.Parse(start3["url"].(string))
	redirect3, _ := start3["redirect_uri"].(string)
	resp, err = http.Get(redirect3 + "?error=access_denied&state=" + url.QueryEscape(parsed3.Query().Get("state")))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("error callback = %v %v", resp, err)
	}
	_ = resp.Body.Close()
	if denied := call(map[string]any{"op": "poll", "handle": handle3}); denied["error"] != "access_denied" {
		t.Fatalf("denied = %#v", denied)
	}

	// Without permissions.net metadata discovery is denied.
	denyManifest := strings.Replace(manifest, "  net: [127.0.0.1]\n", "", 1)
	denyDir := writeExtFiles(t, t.TempDir(), "oauthdeny", denyManifest, script)
	hostDeny := newExtHost(t.TempDir(), false, 3*time.Second, nil)
	reg2 := tools.NewRegistry()
	res2, err := registerExtensionToolsFullHost(reg2, t.TempDir(), false, []string{denyDir}, true, 3*time.Second, hostDeny)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.cleanup()
	tool2, _ := reg2.Get("probe")
	in, _ = json.Marshal(map[string]any{"op": "start", "issuer": srv.URL})
	if r, _ := tool2.Handler(context.Background(), t.TempDir(), in, tools.StrictPolicy()); !r.IsError || !strings.Contains(r.Output, "permission denied") {
		t.Fatalf("deny = %+v", r)
	}
}

// EOF: "ext_oauth_flow_test.go"
