// File: "ext_host_test.go"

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

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
)

func writeExtFiles(t *testing.T, root, dirName, manifest, script string) string {
	t.Helper()
	dir := filepath.Join(root, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExtensionHostCapabilitiesWired(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_OFFLINE", "")
	t.Setenv("ANTHROPIC_API_KEY", "test-key")

	netSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer netSrv.Close()
	var modelCalls int
	modelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		modelCalls++
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("model client missing API key header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"model-ok"}],"stop_reason":"end_turn"}`))
	}))
	defer modelSrv.Close()
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(
		"default-model: mock/m1\nproviders:\n  mock:\n    api: anthropic-messages\n    base-url: "+modelSrv.URL+"\n    models:\n      m1: {}\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(agentDir, "ext")
	capDir := writeExtFiles(t, root, "capdemo", `name: capdemo
version: 0.1.0
api_version: "1"
runtime: lua
description: capability host test
entry: main.lua
permissions:
  net: [127.0.0.1]
  model: true
  agent: [worker]
`, `
function register()
  return {tools={{name="cap", description="capability test", schema={type="object"}}}, hooks={}}
end

function invoke(name, args)
  local out = {}
  we.config.set("theme", "light")
  out.theme = we.config.get("theme")
  out.schema = we.config.schema().type
  out.net = we.net.request("GET", "`+netSrv.URL+`").status
  out.model = we.model.complete({{role="user", content="hi"}}, {}).text
  out.agent = we.agent.spawn("worker", "task", {}).result
  out.session = we.session.messages()[1].role
  we.storage.set("k", {v = 42})
  out.storage = we.storage.get("k").v
  out.emit = we.events.emit("custom", {x = 1})
  return out
end
`)
	listenDir := writeExtFiles(t, root, "listener", `name: listener
version: 0.1.0
api_version: "1"
runtime: lua
description: event listener test
entry: main.lua
permissions: {}
provides:
  hooks: [custom]
`, `
local count = 0
function register()
  return {tools={{name="count", description="event count", schema={type="object"}}}, hooks={}}
end
function event(name, payload)
  if name == "custom" then count = count + payload.x end
end
function invoke(name, args)
  return {count = count}
end
`)

	host := newExtHost(ws, false, 2*time.Second, nil)
	host.modelRef = "mock/m1"
	host.redaction = redact.NewDefault()
	host.roles = []agent.Role{{Name: "worker"}}
	host.mode = core.PermissionFullAccess
	host.subagents = func(_ context.Context, req core.SubagentRequest) (string, error) {
		return "subdone:" + req.Role, nil
	}
	host.session = func() *session.Session {
		return &session.Session{Messages: []llm.Message{{Role: "user", Content: "hello"}}}
	}
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{capDir, listenDir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	defer res.cleanup()
	for _, w := range res.warnings {
		t.Errorf("unexpected warning: %s", w)
	}
	tool, ok := reg.Get("cap")
	if !ok {
		t.Fatalf("cap tool missing: %v", reg.SortedNames())
	}
	callRes, err := tool.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("cap tool = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatalf("output = %q: %v", callRes.Output, err)
	}
	if out["theme"] != "light" {
		t.Errorf("config get/set theme = %v", out["theme"])
	}
	if out["schema"] != "object" {
		t.Errorf("config.schema type = %v", out["schema"])
	}
	if out["net"] != float64(200) {
		t.Errorf("net.request status = %v", out["net"])
	}
	if out["model"] != "model-ok" || modelCalls != 1 {
		t.Errorf("model.complete = %v calls=%d", out["model"], modelCalls)
	}
	if out["agent"] != "subdone:worker" {
		t.Errorf("agent.spawn = %v", out["agent"])
	}
	if out["session"] != "user" {
		t.Errorf("session.messages = %v", out["session"])
	}
	if out["storage"] != float64(42) {
		t.Errorf("storage roundtrip = %v", out["storage"])
	}
	if out["emit"] != true {
		t.Errorf("events.emit = %v", out["emit"])
	}
	countTool, ok := reg.Get("count")
	if !ok {
		t.Fatalf("listener tool missing")
	}
	countRes, err := countTool.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if err != nil || countRes.IsError || !strings.Contains(countRes.Output, `"count":1`) {
		t.Errorf("events.emit delivery = %+v err=%v", countRes, err)
	}

	// Per-extension persistent storage is 0600.
	storagePath := filepath.Join(agentDir, "ext-state", "capdemo.json")
	info, err := os.Stat(storagePath)
	if err != nil {
		t.Fatalf("storage file missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("storage mode = %o, want 0600", info.Mode().Perm())
	}
	data, _ := os.ReadFile(storagePath)
	if !strings.Contains(string(data), `"k"`) {
		t.Errorf("storage content = %q", data)
	}
	cfgData, err := os.ReadFile(filepath.Join(agentDir, "config.yaml"))
	if err != nil || !strings.Contains(string(cfgData), "theme: light") {
		t.Errorf("config file = %q err=%v", cfgData, err)
	}

	// Offline mode blocks non-loopback net requests; loopback is still allowed
	// for local tests unless the host is non-loopback.
	t.Setenv("WE_OFFLINE", "1")
	if _, err := host.netRequest(context.Background(), "GET", "http://203.0.113.1/x", nil); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Errorf("offline net request = %v", err)
	}
}

func TestExtensionHostCapabilityFailuresIsolated(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	dir := writeExtFiles(t, root, "denied", `name: denied
version: 0.1.0
api_version: "1"
runtime: lua
description: denied capabilities
entry: main.lua
permissions: {}
`, `
function register()
  return {tools={{name="probe", description="denied probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  local out = {}
  out.net = not pcall(function() return we.net.request("GET", "http://127.0.0.1:1/") end)
  out.model = not pcall(function() return we.model.complete({{role="user", content="hi"}}, {}) end)
  out.agent = not pcall(function() return we.agent.spawn("worker", "task", {}) end)
  out.config_auth = not pcall(function() return we.config.get("auth:entries.x") end)
  out.storage = we.storage.get("missing") == nil
  return out
end
`)
	host := newExtHost(ws, false, 2*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{dir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	defer res.cleanup()
	tool, ok := reg.Get("probe")
	if !ok {
		t.Fatalf("probe tool missing: %v", reg.SortedNames())
	}
	callRes, err := tool.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"net", "model", "agent", "config_auth", "storage"} {
		if out[key] != true {
			t.Errorf("%s denied = %v, want true (full=%v)", key, out[key], out)
		}
	}
}

// EOF: "ext_host_test.go"
