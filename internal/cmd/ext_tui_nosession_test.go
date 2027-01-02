// File: "ext_tui_nosession_test.go"

package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// TestTUIExtensionTimersWithNoSession keeps the ephemeral session scope alive.
func TestTUIExtensionTimersWithNoSession(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_SESSION_DIR", filepath.Join(agentDir, "sessions"))
	t.Chdir(ws)
	writeKeylessLocalModels(t, agentDir)
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "ephemeralprobe", `name: ephemeralprobe
version: 0.1.0
api-version: "1"
runtime: lua
description: Ephemeral session timer probe
entry: main.lua
permissions:
  session-timers: true
provides: {}
`, `
registerCommand("ephemeral-timer", {handler=function()
  local id, err = we.session.timer.after(60000, function() end)
  if not id then return "timer:" .. tostring(err and err.code) end
  we.session.timer.cancel(id)
  return "timer-ok"
end})
function register()
  return {tools = {}, commands = {}, hooks = {}}
end
`)
	var out, diag bytes.Buffer
	code := Main([]string{"we", "tui", "--no-session", "--no-mcp", "--no-approve"},
		IO{Stdin: strings.NewReader("/ephemeral-timer\n/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui --no-session: code=%d out=%q stderr=%q", code, out.String(), diag.String())
	}
	if !strings.Contains(out.String(), "timer-ok") {
		t.Fatalf("extension timer in --no-session = %q stderr=%q", out.String(), diag.String())
	}
}

// EOF: "ext_tui_nosession_test.go"
