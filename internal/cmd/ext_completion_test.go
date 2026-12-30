// File: "ext_completion_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
)

func TestRegisterExtensionCommandCompletion(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	dir := filepath.Join(agent, "ext", "cmdext")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "name: cmdext\nversion: 0.1.0\napi_version: \"1\"\nruntime: lua\ndescription: cmd test\nentry: main.lua\npermissions: {}\n"
	luaSrc := `registerCommand("pick", {
  description = "pick one",
  handler = function(args) return "handler:" .. tostring(args.args[1] or "") end,
  completion = function(args)
    return {{name = "alpha", description = "first"}, "beta"}
  end,
})
function invoke(name, args)
  return "fallback"
end
`
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(luaSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	cleanup, warnings, _, commands, err := registerExtensionToolsFull(reg, ws, false, nil, false, 2*time.Second, nil)
	if err != nil {
		t.Fatalf("register: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	if len(commands) != 1 || commands[0].Name != "pick" || commands[0].Complete == nil {
		t.Fatalf("commands = %+v warnings=%v", commands, warnings)
	}
	got := commands[0].Complete([]string{"--lang", "ru"}, "al")
	if len(got) != 2 || got[0].Name != "alpha" || got[0].Description != "first" || got[1].Name != "beta" {
		t.Fatalf("completion = %+v", got)
	}
	out, err := commands[0].Run([]string{"x"})
	if err != nil || out != "handler:x" {
		t.Fatalf("command output = %q err=%v", out, err)
	}
}

func TestRegisterExtensionCommandWithoutCompletion(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	root := filepath.Join(agent, "ext")
	writeExtFiles(t, root, "plain", `name: plain
version: 0.1.0
api_version: "1"
runtime: lua
description: plain command
entry: main.lua
permissions: {}
`, `registerCommand("plain", {handler = function() return "ok" end})`)
	reg := tools.NewRegistry()
	cleanup, warnings, _, commands, err := registerExtensionToolsFull(reg, ws, false, nil, false, 2*time.Second, nil)
	if err != nil {
		t.Fatalf("register: %v warnings=%v", err, warnings)
	}
	defer cleanup()
	if len(commands) != 1 || commands[0].Name != "plain" || commands[0].Complete != nil {
		t.Fatalf("commands = %+v", commands)
	}
	if got := ext.ParseCommandCompletions(nil); len(got) != 0 {
		t.Fatalf("nil completion = %+v", got)
	}
}

// EOF: "ext_completion_test.go"
