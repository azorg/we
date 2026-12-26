// File: "ext_commands_cli_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunExtensionCommand(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	writeExtFiles(t, root, "cmdext", `name: cmdext
version: 0.1.0
api_version: "1"
runtime: lua
description: CLI extension command test
entry: main.lua
permissions: {}
provides: {}
`, `
registerCommand("hello", {
  description = "say hello",
  handler = function(args)
    local a = args.args or {}
    return "cmd:" .. tostring(a[1] or "") .. ":" .. tostring(a[2] or "")
  end,
})
function register()
  return {tools={}, hooks={}}
end
`)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--no-session", "/hello", "one", "two"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "cmd:one:two" {
		t.Fatalf("run extension command: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	// JSON mode emits the command output as assistant/done JSONL records.
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "run", "--no-session", "--mode", "json", "/hello", "one", "two"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("run json extension command: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	foundDone := false
	for _, line := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("bad JSON line %q: %v", line, err)
		}
		if rec["type"] == "done" && rec["text"] == "cmd:one:two" {
			foundDone = true
		}
	}
	if !foundDone {
		t.Errorf("json output missing done record: %q", out.String())
	}
}

func TestRunExtensionCommandRegisteredInResult(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	dir := writeExtFiles(t, root, "rescmd", `name: rescmd
version: 0.1.0
api_version: "1"
runtime: lua
description: register-result extension command
entry: main.lua
permissions: {}
provides:
  commands: [manifest_cmd]
`, `
function register()
  return {tools={}, commands={{name="regcmd", description="from register"}}, hooks={}}
end
function invoke(name, args)
  if name == "command:regcmd" then
    return "reg:" .. tostring((args.args or {})[1] or "")
  end
  if name == "command:manifest_cmd" then
    return "manifest:" .. tostring((args.args or {})[1] or "")
  end
  return {}
end
`)
	_ = dir
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"we", "run", "--no-session", "/regcmd", "x"}, "reg:x"},
		{[]string{"we", "run", "--no-session", "/manifest_cmd", "y"}, "manifest:y"},
	} {
		var out, errOut bytes.Buffer
		code := Main(tc.args, IO{Stdout: &out, Stderr: &errOut})
		if code != 0 || strings.TrimSpace(out.String()) != tc.want {
			t.Errorf("%v: code=%d out=%q err=%q, want %q", tc.args, code, out.String(), errOut.String(), tc.want)
		}
	}
}

func TestRunExtensionSessionTimersFailClosed(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "timer-cli", `name: timer-cli
version: 0.1.0
api_version: "1"
runtime: lua
description: CLI timer capability test
entry: main.lua
permissions:
  session-timers: true
provides: {}
`, `
registerCommand("timer-check", {handler=function()
  local id, err = we.session.timer.after(86400000, function() error("unexpected delivery") end)
  assert(id == nil and err.code == "unavailable")
  return err.code
end})
`)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--no-session", "/timer-check"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "unavailable" {
		t.Fatalf("run without live timer host: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

// EOF: "ext_commands_cli_test.go"
