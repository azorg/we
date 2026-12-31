// File: "ext_index_config_test.go"

package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/tools"
)

// indexConfigManifest returns a Lua index provider manifest for one language.
func indexConfigManifest(name, providerID, language, ext string) string {
	return fmt.Sprintf(`name: %s
version: 0.1.0
api-version: "1"
runtime: lua
description: index config fixture
entry: main.lua
permissions: {index: true}
provides:
  index:
    id: %s
    contract: 1
    languages:
      %s: [%s]
    kinds: [func]
    actions: [build, query, status]
`, name, providerID, language, ext)
}

// indexConfigScript returns a probe provider script registering id for lang.
func indexConfigScript(id, language, ext string) string {
	return fmt.Sprintf(`
we.index.register({
  id = %q,
  contract = 1,
  build = function(req) return {status = "complete", files = 1, records = 1} end,
  query = function(req)
    return {
      status = "complete",
      records = {
        {path = "a.%s", start = 1, ["end"] = 1, kind = "func", name = %q, language = %q},
      },
    }
  end,
  status = function(req)
    return {status = "complete", state = "fresh", files = 1, records = 1, ["contract-version"] = 1}
  end,
})

function register() return {tools = {}, hooks = {}} end
`, id, ext, id, language)
}

// setupIndexConfigFixture prepares a hermetic agent dir, workspace and store
// dir and writes the given agent configuration file content.
func setupIndexConfigFixture(t *testing.T, configYAML string) (string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	t.Setenv("WEIDX_QUOTA_MB", "")
	if err := os.WriteFile(filepath.Join(ws, "a.lua"), []byte("return 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "a.py"), []byte("x = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if configYAML != "" {
		if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte(configYAML), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home, ws
}

// loadIndexConfigExtensions loads explicit extension directories in the agent
// config fixture.
func loadIndexConfigExtensions(t *testing.T, ws string, dirs ...string) *extLoadResult {
	t.Helper()
	host := newExtHost(ws, false, 5*time.Second, nil)
	res, err := registerExtensionToolsFullHost(tools.NewRegistry(), ws, false, dirs, true, 5*time.Second, host)
	if err != nil {
		t.Fatalf("register extensions: %v", err)
	}
	t.Cleanup(res.cleanup)
	return res
}

// TestExtIndexConfigDisabledProvider checks that a provider disabled by
// configuration is registered disabled, does not conflict with an enabled
// provider declaring the same language and is never selected.
func TestExtIndexConfigDisabledProvider(t *testing.T) {
	home, ws := setupIndexConfigFixture(t, "index:\n  disabled: [idx-b]\n")
	root := filepath.Join(home, "ext")
	dirA := writeExtFiles(t, root, "idxa",
		indexConfigManifest("idxa", "idx-a", "lua", "lua"),
		indexConfigScript("idx-a", "lua", "lua"))
	dirB := writeExtFiles(t, root, "idxb",
		indexConfigManifest("idxb", "idx-b", "lua", "lua"),
		indexConfigScript("idx-b", "lua", "lua"))
	res := loadIndexConfigExtensions(t, ws, dirA, dirB)
	if got := strings.Join(res.indexRegistry.IDs(), ","); got != "idx-a,idx-b" {
		t.Fatalf("provider ids = %q, want idx-a,idx-b; warnings=%v", got, res.warnings)
	}
	if !res.indexRegistry.HasActive() {
		t.Fatalf("disabled provider blocked registry: warnings=%v", res.warnings)
	}
	for _, w := range res.warnings {
		if strings.Contains(w, "coverage") || strings.Contains(w, "skipped") {
			t.Fatalf("unexpected provider warning: %v", res.warnings)
		}
	}
	out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe", Limit: 10})
	if err != nil {
		t.Fatalf("search: %v diagnostics=%+v warnings=%v", err, out.Diagnostics, res.warnings)
	}
	if len(out.Providers) != 1 || out.Providers[0].ID != "idx-a" {
		t.Fatalf("providers = %+v, want only idx-a", out.Providers)
	}
	if providers, diags := res.indexRegistry.Select("query", idxsvc.Filters{Provider: "idx-b"}); len(providers) != 0 {
		t.Fatalf("disabled provider selected: %+v", providers)
	} else if len(diags) == 0 || diags[0].Code != "provider-disabled" {
		t.Fatalf("disabled provider diagnostics = %+v", diags)
	}
}

// TestExtIndexConfigDisabledOnly checks that a registry whose only provider
// is disabled by configuration has no active provider.
func TestExtIndexConfigDisabledOnly(t *testing.T) {
	home, ws := setupIndexConfigFixture(t, "index:\n  disabled: [idx-b]\n")
	dir := writeExtFiles(t, filepath.Join(home, "ext"), "idxb",
		indexConfigManifest("idxb", "idx-b", "lua", "lua"),
		indexConfigScript("idx-b", "lua", "lua"))
	res := loadIndexConfigExtensions(t, ws, dir)
	if got := strings.Join(res.indexRegistry.IDs(), ","); got != "idx-b" {
		t.Fatalf("provider ids = %q, want idx-b; warnings=%v", got, res.warnings)
	}
	if res.indexRegistry.HasActive() {
		t.Fatal("registry with only a disabled provider reports active")
	}
	if _, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe", Limit: 10}); err == nil {
		t.Fatal("search without active provider succeeded")
	}
}

// TestExtIndexConfigPriorityOrder checks that index.priority sets the merged
// provider order independently of extension or id order.
func TestExtIndexConfigPriorityOrder(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  string
		want string
	}{
		{name: "default id order", want: "idx-a,idx-b"},
		{name: "configured priority", cfg: "index:\n  priority: [idx-b, idx-a]\n", want: "idx-b,idx-a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, ws := setupIndexConfigFixture(t, tc.cfg)
			root := filepath.Join(home, "ext")
			dirA := writeExtFiles(t, root, "idxa",
				indexConfigManifest("idxa", "idx-a", "lua", "lua"),
				indexConfigScript("idx-a", "lua", "lua"))
			dirB := writeExtFiles(t, root, "idxb",
				indexConfigManifest("idxb", "idx-b", "python", "py"),
				indexConfigScript("idx-b", "python", "py"))
			res := loadIndexConfigExtensions(t, ws, dirA, dirB)
			out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe", Limit: 10})
			if err != nil {
				t.Fatalf("search: %v diagnostics=%+v warnings=%v", err, out.Diagnostics, res.warnings)
			}
			ids := make([]string, 0, len(out.Providers))
			for _, p := range out.Providers {
				ids = append(ids, p.ID)
			}
			if got := strings.Join(ids, ","); got != tc.want {
				t.Fatalf("provider order = %q, want %q", got, tc.want)
			}
		})
	}
}

// indexQuotaScript registers a provider that writes more than one MiB to the
// private index database from the query handler.
const indexQuotaScript = `
local big = string.rep("x", 1500000)
we.index.register({
  id = "quota-index",
  contract = 1,
  build = function(req) return {status = "complete", files = 1, records = 1} end,
  query = function(req)
    local db = we.index.db.open()
    db:exec("CREATE TABLE IF NOT EXISTS t(v TEXT)", {})
    local ok, txerr = pcall(function()
      return db:transaction(function(tx)
        tx:exec("INSERT INTO t(v) VALUES(?)", {big})
        return "ok"
      end)
    end)
    if not ok then
      return {status = "error", message = tostring(txerr)}
    end
    return {status = "complete", records = {}}
  end,
  status = function(req)
    return {status = "complete", state = "fresh", files = 1, records = 1, ["contract-version"] = 1}
  end,
})

function register() return {tools = {}, hooks = {}} end
`

// TestExtIndexConfigQuota checks that index.quota-mb reaches the private
// index store: with a 1 MiB quota a 1.5 MiB transaction fails closed.
func TestExtIndexConfigQuota(t *testing.T) {
	home, ws := setupIndexConfigFixture(t, "index:\n  quota-mb: 1\n")
	dir := writeExtFiles(t, filepath.Join(home, "ext"), "quotaidx",
		indexConfigManifest("quotaidx", "quota-index", "lua", "lua"),
		indexQuotaScript)
	res := loadIndexConfigExtensions(t, ws, dir)
	out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe", Limit: 10})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(out.Providers) != 1 || out.Providers[0].Status != "error" {
		t.Fatalf("providers = %+v, want one error provider", out.Providers)
	}
	if !strings.Contains(out.Providers[0].Message, "quota") {
		t.Fatalf("provider message = %q, want quota error", out.Providers[0].Message)
	}
}
