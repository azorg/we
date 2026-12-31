// File: "ext_index_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
)

// extIndexProbeScript registers a complete probe index provider and returns
// from the optional register hook without registering tools.
const extIndexProbeScript = `
we.index.register({
  id = "probe-index",
  contract = 1,
  build = function(req) return {status = "complete", files = 1, records = 2} end,
  query = function(req)
    return {
      status = "complete",
      records = {
        {path = "a.lua", start = 1, ["end"] = 2, kind = "func", name = "Probe", language = "lua"},
      },
    }
  end,
  status = function(req)
    return {status = "complete", state = "fresh", files = 1, records = 2, ["contract-version"] = 1}
  end,
})

function register() return {tools = {}, hooks = {}} end
`

// indexProbeScript returns the probe provider script registering the given id.
func indexProbeScript(id string) string {
	return strings.Replace(extIndexProbeScript, `id = "probe-index"`, `id = "`+id+`"`, 1)
}

// indexTestManifest returns a Lua extension manifest with one provides.index
// declaration. permissions and actions are raw YAML fragments.
func indexTestManifest(name, providerID, permissions, actions string) string {
	return fmt.Sprintf(`name: %s
version: 0.1.0
api-version: "1"
runtime: lua
description: index provider test
entry: main.lua
permissions: %s
provides:
  index:
    id: %s
    contract: 1
    languages:
      lua: [lua]
    kinds: [func]
    actions: %s
`, name, permissions, providerID, actions)
}

// loadIndexTestExtensions loads explicit extension directories with discovery
// disabled and returns the load result and host.
func loadIndexTestExtensions(t *testing.T, ws string, dirs ...string) (*extLoadResult, *extHost) {
	t.Helper()
	host := newExtHost(ws, false, 2*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, dirs, true, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register extensions: %v", err)
	}
	t.Cleanup(res.cleanup)
	return res, host
}

func TestExtIndexProviderRegisteredAndRun(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	dir := writeExtFiles(t, filepath.Join(agentDir, "ext"), "idxprobe",
		indexTestManifest("idxprobe", "probe-index", "{index: true}", "[build, query, status]"),
		extIndexProbeScript)
	res, host := loadIndexTestExtensions(t, ws, dir)
	if res.indexRegistry == nil {
		t.Fatal("index registry is nil")
	}
	if host.IndexRegistry() != res.indexRegistry {
		t.Fatal("host registry is not the load registry")
	}
	if !res.indexRegistry.HasActive() {
		t.Fatal("registry has no active provider")
	}
	ids := res.indexRegistry.IDs()
	if len(ids) != 1 || ids[0] != "probe-index" {
		t.Fatalf("provider ids = %v, want [probe-index]", ids)
	}
	decls := res.indexRegistry.Decls()
	if len(decls) != 1 {
		t.Fatalf("decls = %+v, want 1", decls)
	}
	decl := decls[0]
	if decl.ID != "probe-index" || decl.Contract != 1 ||
		strings.Join(decl.Actions, ",") != "build,query,status" ||
		strings.Join(decl.Kinds, ",") != "func" ||
		strings.Join(decl.Languages["lua"], ",") != "lua" {
		t.Fatalf("decl = %+v", decl)
	}
	out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe", Limit: 10})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(out.Records) != 1 {
		t.Fatalf("records = %+v, want 1", out.Records)
	}
	rec := out.Records[0]
	if rec.Path != "a.lua" || rec.Start != 1 || rec.End != 2 || rec.Kind != "func" ||
		rec.Name != "Probe" || rec.Language != "lua" || rec.Provider != "probe-index" {
		t.Fatalf("record = %+v", rec)
	}
	stats, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "stats"})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	var summary idxsvc.BuildSummary
	if err := json.Unmarshal(stats.JSON, &summary); err != nil {
		t.Fatalf("stats json %s: %v", stats.JSON, err)
	}
	if summary.Action != "stats" || summary.Files != 1 || summary.Records != 2 || summary.Contract != 1 || summary.Stale {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestExtIndexProviderMismatchWarnsAndSkips(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		actions  string
		script   string
	}{
		{
			name:     "runtime id mismatch",
			provider: "probe-index",
			actions:  "[build, query, status]",
			script:   indexProbeScript("other-index"),
		},
		{
			name:     "missing declared action",
			provider: "probe-index",
			actions:  "[build, query, status]",
			script: `
we.index.register({
  id = "probe-index",
  contract = 1,
  query = function(req) return {status = "complete", records = {}} end,
  status = function(req) return {status = "complete", state = "fresh"} end,
})
function register() return {tools = {}, hooks = {}} end
`,
		},
		{
			name:     "undeclared runtime action",
			provider: "probe-index",
			actions:  "[query]",
			script:   extIndexProbeScript,
		},
		{
			name:     "runtime did not register",
			provider: "probe-index",
			actions:  "[build, query, status]",
			script:   `function register() return {tools = {}, hooks = {}} end`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			agentDir := t.TempDir()
			ws := t.TempDir()
			t.Setenv("WE_AGENT_DIR", agentDir)
			dir := writeExtFiles(t, filepath.Join(agentDir, "ext"), "idxmismatch",
				indexTestManifest("idxmismatch", tc.provider, "{index: true}", tc.actions), tc.script)
			res, _ := loadIndexTestExtensions(t, ws, dir)
			if res.indexRegistry == nil || res.indexRegistry.HasActive() || len(res.indexRegistry.IDs()) != 0 {
				t.Fatalf("mismatched provider registered: ids=%v", res.indexRegistry.IDs())
			}
			if !hasIndexWarning(res.warnings, "idxmismatch", "index provider") {
				t.Fatalf("missing index provider warning: %v", res.warnings)
			}
		})
	}
}

func TestExtIndexProviderConflictSecondSkipped(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	first := writeExtFiles(t, root, "idxone",
		indexTestManifest("idxone", "index-one", "{index: true}", "[build, query, status]"), indexProbeScript("index-one"))
	second := writeExtFiles(t, root, "idxtwo",
		indexTestManifest("idxtwo", "index-two", "{index: true}", "[build, query, status]"), indexProbeScript("index-two"))
	res, _ := loadIndexTestExtensions(t, ws, first, second)
	ids := res.indexRegistry.IDs()
	if len(ids) != 1 || ids[0] != "index-one" {
		t.Fatalf("provider ids = %v, want [index-one]", ids)
	}
	if !hasIndexWarning(res.warnings, "idxtwo", "conflicts") {
		t.Fatalf("missing conflict warning: %v", res.warnings)
	}
}

func TestExtIndexProviderRequiresPermission(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "extperm",
		indexTestManifest("extperm", "perm-index", "{}", "[build, query, status]"),
		indexProbeScript("perm-index"))
	host := newExtHost(ws, false, 2*time.Second, nil)
	res, err := registerExtensionToolsFullHost(tools.NewRegistry(), ws, false, nil, false, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register extensions: %v", err)
	}
	defer res.cleanup()
	if res.indexRegistry == nil || res.indexRegistry.HasActive() || len(res.indexRegistry.IDs()) != 0 {
		t.Fatalf("provider without permission registered: ids=%v", res.indexRegistry.IDs())
	}
	if !hasIndexWarning(res.warnings, "extperm", "skipped") {
		t.Fatalf("missing skip warning: %v", res.warnings)
	}
}

func TestExtIndexRegistryEmptyWithoutProvider(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	dir := writeExtFiles(t, filepath.Join(agentDir, "ext"), "idxnoprov", `name: idxnoprov
version: 0.1.0
api-version: "1"
runtime: lua
description: no index provider
entry: main.lua
permissions: {}
provides: {}
`, `function register() return {tools = {}, hooks = {}} end
`)
	res, host := loadIndexTestExtensions(t, ws, dir)
	if res.indexRegistry == nil {
		t.Fatal("index registry is nil")
	}
	if host.IndexRegistry() != res.indexRegistry {
		t.Fatal("host registry is not the load registry")
	}
	if res.indexRegistry.HasActive() || len(res.indexRegistry.IDs()) != 0 {
		t.Fatalf("unexpected providers: %v", res.indexRegistry.IDs())
	}
	if len(res.warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", res.warnings)
	}
	_, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe"})
	if !errors.Is(err, idxsvc.ErrNoProvider) {
		t.Fatalf("empty registry search err = %v, want ErrNoProvider", err)
	}
	var nilHost *extHost
	if nilHost.IndexRegistry() != nil {
		t.Fatal("nil host registry is not nil")
	}
}

// extIndexStubRuntime records Invoke calls without starting a Lua VM.
type extIndexStubRuntime struct {
	calls []string
	reply json.RawMessage
}

// Register implements extToolRuntime.
func (s *extIndexStubRuntime) Register(context.Context) (ext.Registration, error) {
	return ext.Registration{}, nil
}

// Invoke implements extToolRuntime.
func (s *extIndexStubRuntime) Invoke(_ context.Context, name string, _ map[string]any) (json.RawMessage, error) {
	s.calls = append(s.calls, name)
	return s.reply, nil
}

// Event implements extToolRuntime.
func (s *extIndexStubRuntime) Event(context.Context, string, any) error { return nil }

// Shutdown implements extToolRuntime.
func (s *extIndexStubRuntime) Shutdown(context.Context) error { return nil }

func TestIndexProviderCallRejectsUndeclaredOp(t *testing.T) {
	stub := &extIndexStubRuntime{reply: json.RawMessage(`{"status":"complete"}`)}
	p := &extIndexProvider{
		decl: idxsvc.Decl{
			ID:        "probe-index",
			Contract:  1,
			Languages: map[string][]string{"lua": {"lua"}},
			Kinds:     []string{"func"},
			Actions:   []string{"query"},
		},
		rt:  stub,
		ops: map[string]bool{"query": true},
	}
	if _, err := p.Call(context.Background(), "build", nil); !errors.Is(err, idxsvc.ErrInvalidAction) {
		t.Fatalf("undeclared op err = %v, want ErrInvalidAction", err)
	}
	if len(stub.calls) != 0 {
		t.Fatalf("runtime invoked for undeclared op: %v", stub.calls)
	}
	raw, err := p.Call(context.Background(), "query", map[string]any{"query": "Probe"})
	if err != nil || string(raw) != `{"status":"complete"}` {
		t.Fatalf("query call = %s err=%v", raw, err)
	}
	if len(stub.calls) != 1 || stub.calls[0] != "index:query" {
		t.Fatalf("runtime calls = %v, want [index:query]", stub.calls)
	}
	decl := p.Decl()
	decl.Languages["lua"][0] = "mutated"
	decl.Actions[0] = "mutated"
	if p.Decl().Languages["lua"][0] != "lua" || p.Decl().Actions[0] != "query" {
		t.Fatal("Decl leaks internal slices")
	}
}

func TestIndexProviderFromLuaRejectsMissingPermission(t *testing.T) {
	var warnings []string
	m := ext.Manifest{
		Name:        "idxperm",
		Permissions: map[string]any{},
		Provides: map[string]any{"index": map[string]any{
			"id":        "perm-index",
			"contract":  1,
			"languages": map[string]any{"lua": []any{"lua"}},
			"kinds":     []any{"func"},
			"actions":   []any{"query"},
		}},
	}
	stub := &extIndexStubRuntime{}
	if p := indexProviderFromLua("idxperm", m, nil, stub, &warnings); p != nil {
		t.Fatalf("provider = %+v, want nil", p)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings with nil runtime = %v", warnings)
	}
	if p := indexProviderFromLua("idxperm", m, &ext.LuaRuntime{}, stub, &warnings); p != nil {
		t.Fatalf("provider = %+v, want nil", p)
	}
	if !hasIndexWarning(warnings, "idxperm", "index provider") {
		t.Fatalf("missing warning: %v", warnings)
	}
}

// hasIndexWarning reports whether one warning contains every fragment.
func hasIndexWarning(warnings []string, fragments ...string) bool {
	for _, warning := range warnings {
		ok := true
		for _, fragment := range fragments {
			if !strings.Contains(warning, fragment) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// EOF: "ext_index_test.go"
