// File: "ext_model_discovery_host_test.go"

package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
)

type modelDiscoveryRequest struct {
	path        string
	method      string
	contentType string
	auth        string
	form        map[string]string
}

type modelDiscoveryServer struct {
	*httptest.Server

	mu         sync.Mutex
	requests   []modelDiscoveryRequest
	tokenCalls int
	deviceFail bool
}

func newModelDiscoveryServer(t *testing.T) *modelDiscoveryServer {
	t.Helper()
	s := &modelDiscoveryServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fields := map[string]string{}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			_ = r.ParseForm()
			for k := range r.PostForm {
				fields[k] = r.PostForm.Get(k)
			}
		}
		s.mu.Lock()
		s.requests = append(s.requests, modelDiscoveryRequest{
			path:        r.URL.Path,
			method:      r.Method,
			contentType: r.Header.Get("Content-Type"),
			auth:        r.Header.Get("Authorization"),
			form:        fields,
		})
		deviceFail := s.deviceFail
		tokenCall := 0
		if r.URL.Path == "/token" {
			s.tokenCalls++
			tokenCall = s.tokenCalls
		}
		s.mu.Unlock()
		switch r.URL.Path {
		case "/device":
			if deviceFail {
				http.Error(w, "device endpoint down", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"device_code":"dc","user_code":"UC-1","verification_uri":"http://%s/verify","expires_in":600,"interval":5,"hidden":"secret-hidden"}`, r.Host)
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			if tokenCall == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprint(w, `{"error":"authorization_pending"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"access_token":"acc-1","token_type":"Bearer","refresh_token":"ref","expires_in":3600,"hidden":"secret-hidden"}`)
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer acc-1" {
				http.Error(w, "missing bearer token", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"data":[{"id":"m1"},{"id":"m2"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *modelDiscoveryServer) setDeviceFail(fail bool) {
	s.mu.Lock()
	s.deviceFail = fail
	s.mu.Unlock()
}

func (s *modelDiscoveryServer) snapshot() []modelDiscoveryRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]modelDiscoveryRequest, 0, len(s.requests))
	for _, req := range s.requests {
		form := map[string]string{}
		for k, v := range req.form {
			form[k] = v
		}
		req.form = form
		out = append(out, req)
	}
	return out
}

func installModelDiscoveryExtension(t *testing.T, agentDir, serverURL string) string {
	t.Helper()
	srcDir := filepath.Join("..", "..", "extensions", "model-discovery")
	installDir := filepath.Join(agentDir, "ext", "model-discovery")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"manifest.yaml", "main.lua", "doc.lua"} {
		data, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(installDir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfgDir := filepath.Join(agentDir, "ext-config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf(
		"client_id: cid\nscope: read\napi: openai-completions\n"+
			"device_endpoint: %s/device\ntoken_endpoint: %s/token\n"+
			"base_url: %s/v1\nmodels_url: %s/v1/models\n",
		serverURL, serverURL, serverURL, serverURL)
	if err := os.WriteFile(filepath.Join(cfgDir, "model-discovery.yaml"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	return installDir
}

func assertNoSecretInOutput(t *testing.T, label, text string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		pattern := `(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(secret) + `([^A-Za-z0-9_-]|$)`
		if regexp.MustCompile(pattern).MatchString(text) {
			t.Fatalf("%s output leaked secret %q:\n%s", label, secret, text)
		}
	}
}

func TestModelDiscoveryHost(t *testing.T) {
	agentDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_OFFLINE", "")
	srv := newModelDiscoveryServer(t)
	installDir := installModelDiscoveryExtension(t, agentDir, srv.URL)
	if _, err := os.Stat(filepath.Join(installDir, "manifest.yaml")); err != nil {
		t.Fatal(err)
	}

	ui := &netAskUI{allow: true}
	host := newExtHost(ws, false, 3*time.Second, ui)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, nil, false, 3*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	for _, warning := range res.warnings {
		if strings.Contains(warning, "model-discovery") {
			t.Fatalf("load warning: %s", warning)
		}
	}
	var cmd *extCommand
	for i := range res.commands {
		if res.commands[i].Name == "model-discovery" {
			cmd = &res.commands[i]
		}
	}
	if cmd == nil {
		t.Fatalf("commands = %+v, want model-discovery", res.commands)
	}
	run := func(args ...string) (string, error) {
		t.Helper()
		return cmd.Run(args)
	}

	statusBefore, err := run("status")
	if err != nil {
		t.Fatalf("status before login: %v", err)
	}
	if !strings.Contains(statusBefore, "provider=dynoauth auth=missing pending=none") {
		t.Fatalf("status before = %q", statusBefore)
	}
	if !strings.Contains(statusBefore, "client_id=cid (user)") ||
		!strings.Contains(statusBefore, "device_endpoint="+srv.URL+"/device (user)") ||
		!strings.Contains(statusBefore, "models_url="+srv.URL+"/v1/models (user)") {
		t.Fatalf("installed settings not read: %s", statusBefore)
	}
	if !strings.Contains(statusBefore, "models=none registered") {
		t.Fatalf("status before models = %s", statusBefore)
	}

	startOut, err := run("start")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if !strings.Contains(startOut, "device login started") ||
		!strings.Contains(startOut, "UC-1") ||
		!strings.Contains(startOut, srv.URL+"/verify") {
		t.Fatalf("start output = %q", startOut)
	}

	pendingOut, err := run("poll")
	if err != nil {
		t.Fatalf("poll pending: %v", err)
	}
	if !strings.Contains(pendingOut, "still pending") {
		t.Fatalf("poll pending output = %q", pendingOut)
	}
	if entry, ok, err := config.GetAuthStatus(agentDir, "dynoauth"); err != nil || ok {
		t.Fatalf("auth after pending = %+v ok=%v err=%v", entry, ok, err)
	}

	doneOut, err := run("poll")
	if err != nil {
		t.Fatalf("poll token: %v", err)
	}
	if !strings.Contains(doneOut, "registered dynoauth/2 models") ||
		!strings.Contains(doneOut, "discovery: "+srv.URL+"/v1/models (models_url)") ||
		!strings.Contains(doneOut, "stored dynoauth/oauth in auth.yaml") {
		t.Fatalf("poll done output = %q", doneOut)
	}

	entry, ok, err := config.GetAuthStatus(agentDir, "dynoauth")
	if err != nil || !ok || entry.Provider != "dynoauth" || entry.Type != "oauth" || !entry.Present {
		t.Fatalf("auth status = %+v ok=%v err=%v", entry, ok, err)
	}
	stored, ok, err := config.LoadOAuthToken(agentDir, "dynoauth")
	if err != nil || !ok || stored != "acc-1" {
		t.Fatalf("stored token ok=%v err=%v", ok, err)
	}
	if fi, err := os.Stat(filepath.Join(agentDir, "auth.yaml")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("auth.yaml stat = %v err=%v", fi, err)
	}

	listed, err := host.modelList()
	if err != nil {
		t.Fatalf("model list: %v", err)
	}
	refs, _ := listed.([]any)
	found := map[string]bool{}
	for _, raw := range refs {
		row, _ := raw.(map[string]any)
		ref, _ := row["ref"].(string)
		provider, _ := row["provider"].(string)
		if strings.HasPrefix(ref, "dynoauth/") {
			if provider != "dynoauth" {
				t.Fatalf("provider for %s = %q", ref, provider)
			}
			found[ref] = true
		}
	}
	if !found["dynoauth/m1"] || !found["dynoauth/m2"] {
		t.Fatalf("model refs = %v (all %v)", found, refs)
	}

	statusAfter, err := run("status")
	if err != nil {
		t.Fatalf("status after login: %v", err)
	}
	if !strings.Contains(statusAfter, "auth=stored/oauth") ||
		!strings.Contains(statusAfter, "pending=none") ||
		!strings.Contains(statusAfter, "models (2): dynoauth/m1 dynoauth/m2") {
		t.Fatalf("status after = %q", statusAfter)
	}

	removeOut, err := run("remove")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if !strings.Contains(removeOut, "removed provider dynoauth") {
		t.Fatalf("remove output = %q", removeOut)
	}
	listed, err = host.modelList()
	if err != nil {
		t.Fatalf("model list after remove: %v", err)
	}
	refs, _ = listed.([]any)
	for _, raw := range refs {
		row, _ := raw.(map[string]any)
		if ref, _ := row["ref"].(string); strings.HasPrefix(ref, "dynoauth/") {
			t.Fatalf("provider still registered after remove: %s", ref)
		}
	}
	statusRemoved, err := run("status")
	if err != nil {
		t.Fatalf("status after remove: %v", err)
	}
	if !strings.Contains(statusRemoved, "models=none registered") ||
		strings.Contains(statusRemoved, "dynoauth/m1") {
		t.Fatalf("status after remove = %q", statusRemoved)
	}

	ui.mu.Lock()
	titles := append([]string(nil), ui.titles...)
	ui.mu.Unlock()
	if len(titles) != 1 {
		t.Fatalf("confirmation prompts = %d %#v", len(titles), titles)
	}
	if !strings.Contains(titles[0], `Allow extension "model-discovery"`) ||
		!strings.Contains(titles[0], "127.0.0.1") {
		t.Fatalf("confirmation title = %q", titles[0])
	}

	requests := srv.snapshot()
	if len(requests) != 4 {
		t.Fatalf("requests = %d %#v", len(requests), requests)
	}
	for i, want := range []struct {
		path   string
		method string
	}{
		{"/device", http.MethodPost},
		{"/token", http.MethodPost},
		{"/token", http.MethodPost},
		{"/v1/models", http.MethodGet},
	} {
		if requests[i].path != want.path || requests[i].method != want.method {
			t.Fatalf("request %d = %s %s, want %s %s", i, requests[i].method, requests[i].path, want.method, want.path)
		}
	}
	if requests[0].form["client_id"] != "cid" || requests[0].form["scope"] != "read" {
		t.Fatalf("device form = %#v", requests[0].form)
	}
	if !strings.HasPrefix(requests[0].contentType, "application/x-www-form-urlencoded") {
		t.Fatalf("device content type = %q", requests[0].contentType)
	}
	for i := 1; i <= 2; i++ {
		form := requests[i].form
		if form["grant_type"] != "urn:ietf:params:oauth:grant-type:device_code" ||
			form["device_code"] != "dc" || form["client_id"] != "cid" {
			t.Fatalf("token form %d = %#v", i, form)
		}
		if !strings.HasPrefix(requests[i].contentType, "application/x-www-form-urlencoded") {
			t.Fatalf("token content type %d = %q", i, requests[i].contentType)
		}
	}
	if requests[3].auth != "Bearer acc-1" {
		t.Fatalf("models authorization = %q", requests[3].auth)
	}

	allOutput := strings.Join([]string{
		statusBefore, startOut, pendingOut, doneOut, statusAfter, removeOut, statusRemoved,
	}, "\n")
	assertNoSecretInOutput(t, "command", allOutput, "acc-1", "dc", "ref", "secret-hidden")

	srv.setDeviceFail(true)
	out, failErr := run("start")
	if failErr == nil || out != "" {
		t.Fatalf("start with failing server = %q err=%v", out, failErr)
	}
	if !strings.Contains(failErr.Error(), "device login failed") {
		t.Fatalf("start error = %v", failErr)
	}
	statusAfterFail, err := run("status")
	if err != nil {
		t.Fatalf("status after server failure: %v", err)
	}
	if !strings.Contains(statusAfterFail, "provider=dynoauth") ||
		!strings.Contains(statusAfterFail, "pending=none") {
		t.Fatalf("status after server failure = %q", statusAfterFail)
	}
	assertNoSecretInOutput(t, "start error", failErr.Error(), "acc-1", "dc", "ref")
}

// EOF: "ext_model_discovery_host_test.go"
