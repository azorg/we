// File: "provides_test.go"

package ext

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManifestProvidesMergeAndRuntimeFields(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "providesdemo", "lua")
	if err != nil {
		t.Fatal(err)
	}
	script := `
registerProvider({name = "rt-provider", api = "openai-completions", ["base-url"] = "http://127.0.0.1:1/v1", models = {"m1"}})
registerMessageRenderer("notice", {description = "notice renderer", handler = function(args) return "msg:" .. tostring(args.input) end})
registerEntryRenderer("entry", {description = "entry renderer"})
registerToolRenderer("toolview", {description = "tool renderer"})
registerFlag("--demo-flag", {type = "string", description = "demo flag", handler = function(args) return "flag:" .. tostring(args.value) end})
registerCommand("hello", {description = "say hello", handler = function(args) return "hello:" .. tostring(args.args[1]) end})
function register()
  return {
    tools = {{name = "rt_tool", description = "runtime tool"}},
    commands = {{name = "rt_cmd", description = "runtime command"}},
    hooks = {"agent_end"},
  }
end
function invoke(name, args) return {tool = name} end
`
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `name: providesdemo
version: 0.1.0
api_version: "1"
runtime: lua
description: provides merge test
entry: main.lua
permissions: {}
flags: ["--manifest-flag"]
provides:
  tools: [manifest_tool]
  commands: [manifest_cmd]
  hooks: [session_start]
  providers:
    - name: manifest-provider
      api: anthropic-messages
      base-url: http://127.0.0.1:2
      models: [m2]
  renderers:
    - name: custom-entry
      kind: entry
      description: manifest entry renderer
`
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	m, ds, err := Lint(dir)
	if err != nil || len(ds) != 0 {
		t.Fatalf("Lint = %v %v", ds, err)
	}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	reg, err := rt.Register(context.Background())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	for _, check := range []struct {
		name  string
		items []any
		want  int
	}{
		{"tools", reg.Tools, 2}, {"commands", reg.Commands, 3}, {"hooks", reg.Hooks, 2},
		{"providers", reg.Providers, 2}, {"renderers", reg.Renderers, 4},
	} {
		if len(check.items) != check.want {
			t.Errorf("%s = %d entries (%v), want %d", check.name, len(check.items), check.items, check.want)
		}
	}
	if len(reg.Flags) != 2 {
		t.Errorf("flags = %v, want manifest + runtime", reg.Flags)
	}
	raw, err := rt.Invoke(context.Background(), "flag:--demo-flag", map[string]any{"value": "v"})
	if err != nil || !strings.Contains(string(raw), "flag:v") {
		t.Fatalf("flag handler = %s err=%v", raw, err)
	}
	raw, err = rt.Invoke(context.Background(), "renderer:message:notice", map[string]any{"input": "x"})
	if err != nil || !strings.Contains(string(raw), "msg:x") {
		t.Fatalf("renderer handler = %s err=%v", raw, err)
	}
	raw, err = rt.Invoke(context.Background(), "command:hello", map[string]any{"args": []any{"world"}})
	if err != nil || !strings.Contains(string(raw), "hello:world") {
		t.Fatalf("command handler = %s err=%v", raw, err)
	}
}

func TestManifestProvidesValidated(t *testing.T) {
	m := Manifest{
		Name: "p", Version: "0.1.0", APIVersion: "1", Runtime: "prompt",
		Description: "p", Provides: map[string]any{
			"providers": "ok", "renderers": []any{"message:notice"}, "unknown": []any{"x"},
		},
	}
	ds := Validate(m)
	if len(ds) == 0 {
		t.Fatal("unknown provides key accepted")
	}
	found := false
	for _, d := range ds {
		if d.Field == "provides.unknown" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v, want provides.unknown", ds)
	}
}

// EOF: "provides_test.go"
