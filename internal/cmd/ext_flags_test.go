// File: "ext_flags_test.go"

package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFlagExt(t *testing.T, agentDir string) string {
	t.Helper()
	root := filepath.Join(agentDir, "ext")
	return writeExtFiles(t, root, "flagext", `name: flagext
version: 0.1.0
api_version: "1"
runtime: lua
description: extension flag test
entry: main.lua
permissions:
  fs:
    write: [flag.txt]
flags: ["--greet", "--toggle"]
provides: {}
`, `
local greet = ""
local toggle = false

registerFlag("--greet", {type = "string", description = "greeting", handler = function(args)
  greet = tostring(args.value)
  return true
end})
registerFlag("--toggle", {type = "bool", description = "toggle", handler = function(args)
  toggle = args.value == true
  return true
end})

function register()
  return {tools={{name="flag_probe", description="probe", schema={type="object"}}}, hooks={}}
end

function invoke(name, args)
  if name == "flag_probe" then
    we.fs.write("flag.txt", greet .. ":" .. tostring(toggle))
    return {ok = true}
  end
  return {}
end
`)
}

func TestRunExtensionFlagsInvokeHandler(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeFlagExt(t, agentDir)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"t1","name":"flag_probe","input":{}}],"stop_reason":"tool_use"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--greet=hello", "--toggle", "--auto", "--no-session",
		"--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", srv.URL, "hi"},
		IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "done" {
		t.Fatalf("run with extension flags: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(ws, "flag.txt"))
	if err != nil {
		t.Fatalf("flag.txt missing: %v (stderr=%s)", err, errOut.String())
	}
	if string(data) != "hello:true" {
		t.Errorf("flag values = %q, want hello:true", data)
	}
}

func TestRunExtensionFlagViaHookEvent(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	writeExtFiles(t, root, "eventflag", `name: eventflag
version: 0.1.0
api_version: "1"
runtime: lua
description: extension flag hook event
entry: main.lua
permissions:
  fs:
    write: [eventflag.txt]
flags: ["--via-event"]
provides:
  hooks: [flag]
`, `
function register()
  return {tools={}, hooks={}}
end
function event(name, payload)
  if name == "flag" then
    we.fs.write("eventflag.txt", tostring(payload.name) .. "=" .. tostring(payload.value))
  end
end
`)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--list-models", "--via-event=hello"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("run --list-models with flag: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(ws, "eventflag.txt"))
	if err != nil || string(data) != "--via-event=hello" {
		t.Fatalf("event flag file = %q err=%v", data, err)
	}
}

func TestRunExtensionFlagConflictsAndUnknown(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "conflict", `name: conflict
version: 0.1.0
api_version: "1"
runtime: lua
description: built-in flag conflict
entry: main.lua
permissions: {}
flags: ["--model"]
provides: {}
`, `
function register() return {tools={}, hooks={}} end
`)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--list-models"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "conflicts with a built-in flag") {
		t.Fatalf("built-in conflict: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	agentDir2 := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir2)
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "run", "--definitely-unknown", "hi"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "flag provided but not defined") {
		t.Fatalf("unknown flag: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestRunExtensionFlagHelpListsManifestFlags(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeFlagExt(t, agentDir)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--help"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("run --help: code=%d err=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "--greet") || !strings.Contains(out.String(), "extension flag from flagext") {
		t.Errorf("help missing extension flag: %q", out.String())
	}
}

func TestTUIExtensionFlagInvokeHandler(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	sessionDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeKeylessLocalModels(t, agentDir)
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "tuiflag", `name: tuiflag
version: 0.1.0
api_version: "1"
runtime: lua
description: TUI flag test
entry: main.lua
permissions:
  fs:
    write: [tui-flag.txt]
flags: ["--mark"]
provides: {}
`, `
registerFlag("--mark", {type = "string", description = "mark", handler = function(args)
  we.fs.write("tui-flag.txt", tostring(args.value))
  return true
end})
function register() return {tools={}, hooks={}} end
`)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	var out, errOut strings.Builder
	code := Main([]string{"we", "tui", "--mark=tuival", "--no-mcp", "--session-dir", sessionDir, "--session-id", "s1"},
		IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("tui with extension flag: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(ws, "tui-flag.txt"))
	if err != nil || string(data) != "tuival" {
		t.Fatalf("tui flag file = %q err=%v", data, err)
	}
}

// EOF: "ext_flags_test.go"
