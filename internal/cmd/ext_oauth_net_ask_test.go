// File: "ext_oauth_net_ask_test.go"

package cmd

import (
	"context"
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
	"github.com/azorg/we/pkg/ext"
)

const oauthAskScript = `
function register()
  return {tools={{name="probe", description="oauth net-ask probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  if args.op == "device" then
    local d = we.oauth.device_start({provider = "dyn", endpoint = args.url .. "/device", client_id = "cid", scope = "read"})
    return {device_code = d.device_code, user_code = d.user_code, verify = d.verification_uri}
  elseif args.op == "token" then
    local t = we.oauth.token({provider = "dyn", endpoint = args.url .. "/token", client_id = "cid", grant_type = "client_credentials"})
    return {access_token = t.access_token, token_type = t.token_type}
  elseif args.op == "net" then
    local r = we.net.request("GET", args.url .. "/plain")
    return {status = r.status, body = r.body}
  elseif args.op == "start" then
    return we.oauth.authorize_start({provider = "oauthweb", issuer = args.issuer, scope = "read", timeout_ms = 10000})
  elseif args.op == "poll" then
    return we.oauth.authorize_poll(args.handle)
  end
end
`

const oauthAskManifest = `name: oauthask
version: 0.1.0
api_version: "1"
runtime: lua
description: oauth net-ask probe
entry: main.lua
permissions:
  net-ask: true
  auth: [dyn]
`

const oauthBrowserAskManifest = `name: oauthwebask
version: 0.1.0
api_version: "1"
runtime: lua
description: oauth browser net-ask probe
entry: main.lua
permissions:
  net-ask: true
  auth: [oauthweb]
`

func loadOAuthAskTool(t *testing.T, dirName, manifest string, ui ext.UI) (*extHost, tools.Tool, func()) {
	t.Helper()
	ws := t.TempDir()
	extDir := writeExtFiles(t, t.TempDir(), dirName, manifest, oauthAskScript)
	host := newExtHost(ws, false, 3*time.Second, ui)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{extDir}, true, 3*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	tool, ok := reg.Get("probe")
	if !ok {
		res.cleanup()
		t.Fatal("probe tool missing")
	}
	return host, tool, res.cleanup
}

func invokeOAuthAsk(t *testing.T, tool tools.Tool, args map[string]any) (map[string]any, string) {
	t.Helper()
	raw, _ := json.Marshal(args)
	res, err := tool.Handler(context.Background(), t.TempDir(), raw, tools.StrictPolicy())
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var out map[string]any
	if !res.IsError {
		if err := json.Unmarshal([]byte(res.Output), &out); err != nil {
			t.Fatalf("decode %q: %v", res.Output, err)
		}
	}
	return out, res.Output
}

type oauthAskProbeServer struct {
	*httptest.Server
	mu          sync.Mutex
	paths       []string
	forms       map[string]map[string]string
	contentType map[string]string
}

func newOAuthAskProbeServer(t *testing.T) *oauthAskProbeServer {
	t.Helper()
	p := &oauthAskProbeServer{forms: map[string]map[string]string{}, contentType: map[string]string{}}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		p.mu.Lock()
		p.paths = append(p.paths, r.URL.Path)
		p.contentType[r.URL.Path] = r.Header.Get("Content-Type")
		if len(form) > 0 {
			p.forms[r.URL.Path] = form
		}
		p.mu.Unlock()
		switch r.URL.Path {
		case "/device":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"device_code":"dc","user_code":"UC","verification_uri":"%s/verify","expires_in":600,"interval":5}`, srvURL(r))
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"access_token":"at","token_type":"Bearer","refresh_token":"rt","expires_in":3600}`)
		case "/plain":
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *oauthAskProbeServer) snapshot() ([]string, map[string]map[string]string, map[string]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	paths := append([]string(nil), p.paths...)
	forms := map[string]map[string]string{}
	for k, v := range p.forms {
		cp := map[string]string{}
		for fk, fv := range v {
			cp[fk] = fv
		}
		forms[k] = cp
	}
	content := map[string]string{}
	for k, v := range p.contentType {
		content[k] = v
	}
	return paths, forms, content
}

func TestHostOAuthNetAskDeviceAndToken(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "")
	srv := newOAuthAskProbeServer(t)

	t.Run("confirm_once_and_shared_with_net", func(t *testing.T) {
		ui := &netAskUI{allow: true}
		_, tool, cleanup := loadOAuthAskTool(t, "oauthask", oauthAskManifest, ui)
		defer cleanup()

		out, text := invokeOAuthAsk(t, tool, map[string]any{"op": "device", "url": srv.URL})
		if out["device_code"] != "dc" || out["user_code"] != "UC" || out["verify"] != srv.URL+"/verify" {
			t.Fatalf("device = %s", text)
		}
		out, text = invokeOAuthAsk(t, tool, map[string]any{"op": "token", "url": srv.URL})
		if out["access_token"] != "at" || out["token_type"] != "Bearer" {
			t.Fatalf("token = %s", text)
		}
		out, text = invokeOAuthAsk(t, tool, map[string]any{"op": "net", "url": srv.URL})
		if out["status"] != float64(200) || out["body"] != "ok" {
			t.Fatalf("net = %s", text)
		}
		ui.mu.Lock()
		titles := append([]string(nil), ui.titles...)
		ui.mu.Unlock()
		if len(titles) != 1 || !strings.Contains(titles[0], "oauthask") || !strings.Contains(titles[0], "127.0.0.1") {
			t.Fatalf("prompts = %d %#v", len(titles), titles)
		}
		paths, forms, content := srv.snapshot()
		if len(paths) != 3 || paths[0] != "/device" || paths[1] != "/token" || paths[2] != "/plain" {
			t.Fatalf("paths = %#v", paths)
		}
		if forms["/device"]["client_id"] != "cid" || forms["/device"]["scope"] != "read" {
			t.Fatalf("device form = %#v", forms["/device"])
		}
		if forms["/token"]["client_id"] != "cid" || forms["/token"]["grant_type"] != "client_credentials" {
			t.Fatalf("token form = %#v", forms["/token"])
		}
		if !strings.HasPrefix(content["/device"], "application/x-www-form-urlencoded") ||
			!strings.HasPrefix(content["/token"], "application/x-www-form-urlencoded") {
			t.Fatalf("content types = %#v", content)
		}
	})

	for _, tc := range []struct {
		name string
		ui   ext.UI
		want string
	}{
		{"deny_without_request", &netAskUI{allow: false}, "denied"},
		{"no_ui_without_request", nil, "no interactive UI"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			denySrv := newOAuthAskProbeServer(t)
			_, tool, cleanup := loadOAuthAskTool(t, "oauthask", oauthAskManifest, tc.ui)
			defer cleanup()
			for _, op := range []string{"device", "token"} {
				if _, text := invokeOAuthAsk(t, tool, map[string]any{"op": op, "url": denySrv.URL}); !strings.Contains(text, tc.want) {
					t.Fatalf("%s = %s, want %q", op, text, tc.want)
				}
			}
			if paths, _, _ := denySrv.snapshot(); len(paths) != 0 {
				t.Fatalf("server requests = %#v, want none", paths)
			}
		})
	}

	t.Run("static_net_without_confirmation", func(t *testing.T) {
		srv := newOAuthAskProbeServer(t)
		staticManifest := strings.Replace(oauthAskManifest, "  net-ask: true\n", "  net: [127.0.0.1]\n  net-ask: true\n", 1)
		ui := &netAskUI{allow: false}
		_, tool, cleanup := loadOAuthAskTool(t, "oauthask", staticManifest, ui)
		defer cleanup()
		if out, text := invokeOAuthAsk(t, tool, map[string]any{"op": "device", "url": srv.URL}); out["device_code"] != "dc" {
			t.Fatalf("device = %s", text)
		}
		if out, text := invokeOAuthAsk(t, tool, map[string]any{"op": "token", "url": srv.URL}); out["access_token"] != "at" {
			t.Fatalf("token = %s", text)
		}
		ui.mu.Lock()
		prompts := len(ui.titles)
		ui.mu.Unlock()
		if prompts != 0 {
			t.Fatalf("prompts = %d, want 0 with static net", prompts)
		}
	})
}

func TestHostOAuthNetAskBrowserFlow(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "")
	var mu sync.Mutex
	var paths []string
	var tokenForm map[string]string
	var tokenContentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		base := "http://" + r.Host
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"authorization_endpoint":"%s/authorize","token_endpoint":"%s/token","registration_endpoint":"%s/register"}`, base, base, base)
		case "/register":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"client_id":"dyn-client","client_secret":"sec"}`)
		case "/token":
			_ = r.ParseForm()
			form := map[string]string{}
			for k := range r.PostForm {
				form[k] = r.PostForm.Get(k)
			}
			mu.Lock()
			tokenForm = form
			tokenContentType = r.Header.Get("Content-Type")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"access_token":"tok-1","token_type":"Bearer","refresh_token":"ref-1","expires_in":3600}`)
		case "/plain":
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ui := &netAskUI{allow: true}
	host, tool, cleanup := loadOAuthAskTool(t, "oauthwebask", oauthBrowserAskManifest, ui)
	defer cleanup()
	opened := ""
	host.openURL = func(raw string) error { opened = raw; return nil }

	start, text := invokeOAuthAsk(t, tool, map[string]any{"op": "start", "issuer": srv.URL})
	handle, _ := start["handle"].(string)
	authURL, _ := start["url"].(string)
	redirectURI, _ := start["redirect_uri"].(string)
	if handle == "" || !strings.HasPrefix(authURL, srv.URL+"/authorize?") || !strings.HasPrefix(redirectURI, "http://127.0.0.1:") || start["opened"] != true {
		t.Fatalf("start = %s", text)
	}
	if opened != authURL {
		t.Fatalf("opened = %q, want %q", opened, authURL)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	state := parsed.Query().Get("state")
	if state == "" {
		t.Fatalf("auth URL missing state: %s", authURL)
	}
	resp, err := http.Get(redirectURI + "?code=the-code&state=" + url.QueryEscape(state))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("callback = %v %v", resp, err)
	}
	_ = resp.Body.Close()
	poll, text := invokeOAuthAsk(t, tool, map[string]any{"op": "poll", "handle": handle})
	if poll["access_token"] != "tok-1" || poll["refresh_token"] != "ref-1" || poll["token_type"] != "Bearer" {
		t.Fatalf("poll = %s", text)
	}
	if _, text := invokeOAuthAsk(t, tool, map[string]any{"op": "net", "url": srv.URL}); !strings.Contains(text, `"body":"ok"`) {
		t.Fatalf("net after oauth = %s", text)
	}
	ui.mu.Lock()
	titles := append([]string(nil), ui.titles...)
	ui.mu.Unlock()
	if len(titles) != 1 || !strings.Contains(titles[0], "oauthwebask") || !strings.Contains(titles[0], "127.0.0.1") {
		t.Fatalf("prompts = %d %#v", len(titles), titles)
	}
	mu.Lock()
	gotPaths := append([]string(nil), paths...)
	form := tokenForm
	contentType := tokenContentType
	mu.Unlock()
	if strings.Join(gotPaths, ",") != "/.well-known/oauth-authorization-server,/register,/token,/plain" {
		t.Fatalf("paths = %#v", gotPaths)
	}
	if form["grant_type"] != "authorization_code" || form["code"] != "the-code" ||
		form["client_id"] != "dyn-client" || form["client_secret"] != "sec" ||
		form["redirect_uri"] != redirectURI || form["code_verifier"] == "" {
		t.Fatalf("token form = %#v", form)
	}
	if !strings.HasPrefix(contentType, "application/x-www-form-urlencoded") {
		t.Fatalf("token content type = %q", contentType)
	}

	for _, tc := range []struct {
		name string
		ui   ext.UI
		want string
	}{
		{"deny_without_request", &netAskUI{allow: false}, "denied"},
		{"no_ui_without_request", nil, "no interactive UI"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mu.Lock()
			before := len(paths)
			mu.Unlock()
			denyHost, denyTool, denyCleanup := loadOAuthAskTool(t, "oauthwebask", oauthBrowserAskManifest, tc.ui)
			defer denyCleanup()
			denyOpened := false
			denyHost.openURL = func(string) error { denyOpened = true; return nil }
			if _, out := invokeOAuthAsk(t, denyTool, map[string]any{"op": "start", "issuer": srv.URL}); !strings.Contains(out, tc.want) {
				t.Fatalf("start = %s, want %q", out, tc.want)
			}
			if denyOpened {
				t.Fatal("browser opener called after denied confirmation")
			}
			mu.Lock()
			after := len(paths)
			mu.Unlock()
			if after != before {
				t.Fatalf("server requests %d -> %d, want no new request", before, after)
			}
		})
	}
}

// EOF: "ext_oauth_net_ask_test.go"
