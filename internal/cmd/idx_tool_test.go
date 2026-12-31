// File: "idx_tool_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/tools"
)

// loadIndexToolRegistry loads the installed extensions of the fixture agent
// dir and registers the facade-backed idx tool.
func loadIndexToolRegistry(t *testing.T, ws string) (*tools.Registry, *extLoadResult) {
	t.Helper()
	host := newExtHost(ws, false, 2*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, nil, false, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register extensions: %v", err)
	}
	t.Cleanup(res.cleanup)
	registerIndexTool(reg, res.indexRegistry)
	return reg, res
}

// TestIdxToolRegisteredOnlyWithActiveProvider covers REQ-IDX-004: the idx
// tool is absent without an active provider and present with real providers.
func TestIdxToolRegisteredOnlyWithActiveProvider(t *testing.T) {
	// No registry at all.
	reg := tools.NewRegistry()
	registerIndexTool(reg, nil)
	if _, ok := reg.Get("idx"); ok {
		t.Fatal("idx tool registered with nil registry")
	}
	registerIndexTool(reg, idxsvc.NewRegistry(idxsvc.Options{}))
	if _, ok := reg.Get("idx"); ok {
		t.Fatal("idx tool registered without active providers")
	}
	// An extension without provides.index leaves the tool absent and does not
	// touch the private store dir.
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(agentDir, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(agentDir, "idxstore"))
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "idxnone", `name: idxnone
version: 0.1.0
api-version: "1"
runtime: lua
description: no index provider
entry: main.lua
permissions: {}
provides: {}
`, `function register() return {tools = {}, hooks = {}} end
`)
	emptyReg, emptyRes := loadIndexToolRegistry(t, ws)
	if emptyRes.indexRegistry == nil || emptyRes.indexRegistry.HasActive() {
		t.Fatal("unexpected active provider in empty fixture")
	}
	if _, ok := emptyReg.Get("idx"); ok {
		t.Fatal("idx tool registered without an index provider")
	}
	if _, err := os.Stat(filepath.Join(agentDir, "idxstore")); !os.IsNotExist(err) {
		t.Errorf("private index store touched without a provider: %v", err)
	}
}

// TestIdxToolQueriesAndErrors exercises the registered idx tool through the
// index facade with the real go and docs reference providers.
func TestIdxToolQueriesAndErrors(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)
	reg, res := loadIndexToolRegistry(t, ws)
	if res.indexRegistry == nil || !res.indexRegistry.HasActive() {
		t.Fatal("index provider registry is not active")
	}
	tool, ok := reg.Get("idx")
	if !ok {
		t.Fatal("idx tool not registered with active providers")
	}
	if tool.Schema["type"] != "object" {
		t.Errorf("idx schema = %+v", tool.Schema)
	}
	props, _ := tool.Schema["properties"].(map[string]any)
	for _, key := range []string{"action", "query", "name", "path", "filter", "limit", "language", "provider"} {
		if _, ok := props[key]; !ok {
			t.Errorf("idx schema missing property %q", key)
		}
	}
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		input string
		want  string
	}{
		{"search", `{"action":"search","query":"Helper"}`, "pkg/util/util.go:"},
		{"sym", `{"action":"sym","query":"Helper"}`, "pkg/util/util.go:"},
		{"symbol alias", `{"action":"symbol","query":"Helper"}`, "pkg/util/util.go:"},
		{"sym by name", `{"action":"sym","name":"Helper"}`, "pkg/util/util.go:"},
		{"refs", `{"action":"refs","query":"Helper"}`, "pkg/util/util.go:"},
		{"file", `{"action":"file","path":"pkg/util/util.go"}`, "pkg/util/util.go:"},
		{"file by query", `{"action":"file","query":"pkg/util/util.go"}`, "pkg/util/util.go:"},
		{"map", `{"action":"map","filter":"pkg"}`, "pkg/util"},
		{"docs", `{"action":"docs","filter":"Fixture"}`, "README.md:1-"},
		{"stats", `{"action":"stats"}`, "providers=2"},
		{"stats language filter", `{"action":"stats","language":"go"}`, "providers=1"},
		{"stats provider filter", `{"action":"stats","provider":"docs"}`, "providers=1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := reg.Execute(ctx, ws, "idx", json.RawMessage(tc.input))
			if err != nil || got.IsError {
				t.Fatalf("idx %s = %+v err=%v", tc.input, got, err)
			}
			if !strings.Contains(got.Output, tc.want) {
				t.Errorf("idx %s output = %q, want %q", tc.input, got.Output, tc.want)
			}
		})
	}
	// Secret-like provider text is not leaked through the tool.
	got, err := reg.Execute(ctx, ws, "idx", json.RawMessage(`{"action":"search","query":"SecretDoc"}`))
	if err != nil || got.IsError || strings.Contains(got.Output, "supersecretvalue") {
		t.Errorf("idx secret redaction = %+v err=%v", got, err)
	}
	// Zero hits is not an error.
	got, err = reg.Execute(ctx, ws, "idx", json.RawMessage(`{"action":"sym","query":"NoSuchSymbolXYZ"}`))
	if err != nil || got.IsError || got.Output != "no matches" {
		t.Errorf("idx zero hits = %+v err=%v", got, err)
	}
	// Invalid action, missing query, negative limit and malformed JSON are
	// tool errors.
	for _, input := range []string{
		`{"action":"bogus"}`,
		`{"action":"search"}`,
		`{"action":"sym","query":"Helper","limit":-1}`,
		`{"action":"stats","provider":"missing-provider"}`,
		`not json`,
	} {
		got, err := reg.Execute(ctx, ws, "idx", json.RawMessage(input))
		if err != nil || !got.IsError {
			t.Errorf("idx %s = %+v err=%v, want IsError", input, got, err)
		}
	}
	// Context limits cap the output bytes.
	limited := tools.WithLimits(ctx, tools.Limits{MaxOutputBytes: 8})
	got, err = reg.Execute(limited, ws, "idx", json.RawMessage(`{"action":"sym","query":"Helper"}`))
	if err != nil || got.IsError || !strings.HasSuffix(got.Output, "...[truncated]") {
		t.Errorf("idx truncated output = %+v err=%v", got, err)
	}
	// Revocation and disabling remove the active provider status.
	res.indexRegistry.SetRevoked("go", true)
	res.indexRegistry.SetRevoked("docs", true)
	reg2 := tools.NewRegistry()
	registerIndexTool(reg2, res.indexRegistry)
	if _, ok := reg2.Get("idx"); ok {
		t.Fatal("idx tool registered after revoking all providers")
	}
	res.indexRegistry.SetRevoked("go", false)
	res.indexRegistry.SetRevoked("docs", false)
	res.indexRegistry.SetEnabled("go", false)
	res.indexRegistry.SetEnabled("docs", false)
	reg3 := tools.NewRegistry()
	registerIndexTool(reg3, res.indexRegistry)
	if _, ok := reg3.Get("idx"); ok {
		t.Fatal("idx tool registered after disabling all providers")
	}
}

// EOF: "idx_tool_test.go"
