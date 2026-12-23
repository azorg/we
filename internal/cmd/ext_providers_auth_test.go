// File: "ext_providers_auth_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

func TestDynamicProviderAndAuthHost(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_OFFLINE", "")
	var authHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m1","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"dynamic-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5}}`))
	}))
	defer srv.Close()

	script := `
function register()
  return {tools={{name="probe", description="provider probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  local ok = we.providers.register({
    name = "dynoauth",
    api = "openai-completions",
    ["base-url"] = args.url,
    models = {m1 = {context_window = 1000}},
  })
  local set = we.auth.set("dynoauth", "oauth", "tok-123")
  local st = we.auth.status("dynoauth")
  local resp = we.model.complete({{role = "user", content = "hi"}}, {model = "dynoauth/m1"})
  local list = we.model.list()
  local found = false
  for _, m in ipairs(list) do
    if m.ref == "dynoauth/m1" then found = true end
  end
  local del = we.auth.delete("dynoauth")
  local st2 = we.auth.status("dynoauth")
  local rem = we.providers.remove("dynoauth")
  return {ok = ok, set = set, stored = st.stored, stype = st.type, text = resp.text,
    found = found, del = del, stored2 = st2.stored, rem = rem}
end
`
	manifest := `name: provprobe
version: 0.1.0
api_version: "1"
runtime: lua
description: dynamic provider probe
entry: main.lua
permissions:
  model: true
  providers: true
  auth: [dynoauth]
`
	extDir := writeExtFiles(t, t.TempDir(), "provprobe", manifest, script)
	host := newExtHost(ws, false, 3*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{extDir}, true, 3*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, _ := reg.Get("probe")
	input, _ := json.Marshal(map[string]any{"url": srv.URL + "/v1"})
	callRes, err := tool.Handler(context.Background(), ws, input, tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["set"] != true || out["stored"] != true || out["stype"] != "oauth" ||
		out["text"] != "dynamic-ok" || out["found"] != true || out["del"] != true ||
		out["stored2"] != false || out["rem"] != true {
		t.Fatalf("result = %#v", out)
	}
	if authHeader != "Bearer tok-123" {
		t.Fatalf("authorization header = %q", authHeader)
	}

	// Credentials are stored 0600 in auth.yaml and status never exposes them.
	if err := host.authSet("dynoauth", "oauth", "secret-token-value"); err != nil {
		t.Fatal(err)
	}
	st, err := host.authStatus("dynoauth")
	if err != nil || st["stored"] != true || st["type"] != "oauth" {
		t.Fatalf("status = %#v err=%v", st, err)
	}
	if _, leaked := st["key"]; leaked {
		t.Fatalf("status leaked secret fields: %#v", st)
	}
	fi, err := os.Stat(filepath.Join(agentDir, "auth.yaml"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("auth.yaml mode = %v err=%v", fi, err)
	}
	if err := host.authDelete("dynoauth"); err != nil {
		t.Fatal(err)
	}
	if st, _ := host.authStatus("dynoauth"); st["stored"] != false {
		t.Fatalf("status after delete = %#v", st)
	}

	// Without permissions the dynamic provider/auth calls are denied.
	denyScript := `
function register()
  return {tools={{name="deny", description="deny", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  return {
    providers = not pcall(function() return we.providers.register({name="x", api="openai-completions", models={"m"}}) end),
    auth = not pcall(function() return we.auth.set("dynoauth", "oauth", "tok") end),
  }
end
`
	denyDir := writeExtFiles(t, t.TempDir(), "denyprobe", "name: denyprobe\nversion: 0.1.0\napi_version: \"1\"\nruntime: lua\ndescription: deny\nentry: main.lua\n", denyScript)
	reg2 := tools.NewRegistry()
	res2, err := registerExtensionToolsFullHost(reg2, ws, false, []string{denyDir}, true, 3*time.Second, newExtHost(ws, false, 3*time.Second, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer res2.cleanup()
	tool2, _ := reg2.Get("deny")
	denyRes, _ := tool2.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if denyRes.IsError || !strings.Contains(denyRes.Output, `"providers":true`) || !strings.Contains(denyRes.Output, `"auth":true`) {
		t.Fatalf("deny = %+v", denyRes)
	}
}

// EOF: "ext_providers_auth_test.go"
