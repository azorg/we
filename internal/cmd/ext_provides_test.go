// File: "ext_provides_test.go"

package cmd

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/internal/tui"
)

func TestExtensionManifestProviderResolve(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("EXT_PROV_KEY", "extprov-secret")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "extprov-secret" {
			t.Errorf("provider api key header = %q", r.Header.Get("x-api-key"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"em1","content":[{"type":"text","text":"provider-ok"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	root := filepath.Join(agentDir, "ext")
	writeExtFiles(t, root, "provprov", `name: provprov
version: 0.1.0
api_version: "1"
runtime: lua
description: declarative provider test
entry: main.lua
permissions: {}
provides:
  providers:
    - name: extprov
      api: anthropic-messages
      base-url: `+srv.URL+`
      api-key-env: EXT_PROV_KEY
      models:
        em1:
          context-window: 64000
          max-tokens: 512
`, `
function register() return {tools={}, hooks={}} end
`)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--provider", "extprov", "--model", "em1", "--no-session", "hi"},
		IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "provider-ok" {
		t.Fatalf("run with manifest provider: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if strings.Contains(out.String(), "extprov-secret") || strings.Contains(errOut.String(), "extprov-secret") {
		t.Errorf("provider secret leaked")
	}
}

func TestExtensionRuntimeProviderResolve(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("RT_PROV_KEY", "runtime-secret")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "runtime-secret" {
			t.Errorf("runtime provider api key header = %q", r.Header.Get("x-api-key"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"rm1","content":[{"type":"text","text":"runtime-ok"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	root := filepath.Join(agentDir, "ext")
	writeExtFiles(t, root, "rtprov", `name: rtprov
version: 0.1.0
api_version: "1"
runtime: lua
description: runtime provider test
entry: main.lua
permissions: {}
provides: {}
`, `
registerProvider({
  name = "rtprov",
  api = "anthropic-messages",
  ["base-url"] = "`+srv.URL+`",
  ["api-key-env"] = "RT_PROV_KEY",
  models = { rm1 = {} },
})
function register() return {tools={}, hooks={}} end
`)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--provider", "rtprov", "--model", "rm1", "--no-session", "hi"},
		IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "runtime-ok" {
		t.Fatalf("run with runtime provider: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestExtensionProviderInvalidWarnsAndSkips(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	writeExtFiles(t, root, "badprov", `name: badprov
version: 0.1.0
api_version: "1"
runtime: lua
description: invalid provider
entry: main.lua
permissions: {}
provides:
  providers:
    - name: broken
      models: [m1]
`, `
function register() return {tools={}, hooks={}} end
`)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--list-models"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("invalid provider should warn, not fail: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "api is required") {
		t.Errorf("missing invalid provider warning: %q", errOut.String())
	}
}

func TestExtensionRenderersRegisteredInUIHost(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	dir := writeExtFiles(t, root, "renderext", `name: renderext
version: 0.1.0
api_version: "1"
runtime: lua
description: renderer test
entry: main.lua
permissions: {}
provides:
  renderers:
    - name: manifest-entry
      kind: entry
      description: manifest renderer
    - name: bad-kind
      kind: bogus
`, `
registerMessageRenderer("notice", {description = "notice renderer", handler = function(args)
  return "R:" .. tostring(args.input)
end})
registerEntryRenderer("entryview", {handler = function(args) return "E" end})
registerToolRenderer("toolview", {handler = function(args) return "T" end})
function register() return {tools={}, hooks={}} end
`)
	uiHost := tui.NewUIHost()
	host := newExtHost(ws, false, 2*time.Second, uiHost)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{dir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	defer res.cleanup()
	renderers := uiHost.Renderers()
	if len(renderers) != 4 {
		t.Fatalf("renderers = %+v, want 4", renderers)
	}
	r, ok := uiHost.LookupRenderer("message", "notice")
	if !ok || r.Description != "notice renderer" {
		t.Fatalf("message renderer = %+v ok=%v", r, ok)
	}
	out, err := r.Render(context.Background(), "hi")
	if err != nil || out != "R:hi" {
		t.Fatalf("renderer callback = %q err=%v", out, err)
	}
	if _, ok := uiHost.LookupRenderer("entry", "manifest-entry"); !ok {
		t.Errorf("manifest renderer missing from UIHost")
	}
	if _, ok := uiHost.LookupRenderer("tool", "toolview"); !ok {
		t.Errorf("tool renderer missing from UIHost")
	}
	if err := uiHost.RegisterRenderer("message", "notice", "dup", func(context.Context, any) (string, error) { return "", nil }); err == nil {
		t.Errorf("duplicate renderer accepted")
	}
	if err := uiHost.RegisterRenderer("bogus", "x", "", func(context.Context, any) (string, error) { return "", nil }); err == nil {
		t.Errorf("unknown renderer kind accepted")
	}
	warnings := strings.Join(res.warnings, "\n")
	if !strings.Contains(warnings, "unknown kind") {
		t.Errorf("bad renderer kind not warned: %v", res.warnings)
	}
	// Ensure the runtime dir var is used for clarity.
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}

// EOF: "ext_provides_test.go"
