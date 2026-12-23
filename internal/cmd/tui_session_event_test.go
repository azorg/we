// File: "tui_session_event_test.go"

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTUISessionStartCarriesSessionID is the BUG 0105 regression: a new TUI
// session must announce a real session id at session_start so extensions
// (for example todo) bind their state to the session rather than default.
func TestTUISessionStartCarriesSessionID(t *testing.T) {
	agentDir := t.TempDir()
	sessionDir := t.TempDir()
	outFile := filepath.Join(agentDir, "session-start-id.txt")
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_SESSION_DIR", sessionDir)
	writeKeylessLocalModels(t, agentDir)
	manifest := `name: sidprobe
version: 0.1.0
api_version: "1"
runtime: lua
description: session_start session id probe
entry: main.lua
permissions:
  fs:
    write: [` + outFile + `]
provides:
  hooks: [session_start]
`
	script := `function register()
  return {tools = {}, commands = {}, hooks = {}}
end
function invoke(name, args)
  return {ok = true}
end
function event(name, payload)
  if name == "session_start" then
    we.fs.write("` + outFile + `", tostring(payload.session_id or ""))
  end
end
`
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "sidprobe", manifest, script)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "tui", "--no-mcp", "--no-approve"},
		IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("tui exit = %d out=%q err=%q", code, out.String(), errOut.String())
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read session_start id: %v", err)
	}
	id := strings.TrimSpace(string(data))
	if id == "" {
		t.Fatal("session_start carried an empty session_id for a new TUI session")
	}
	if strings.ContainsAny(id, "/\\") {
		t.Fatalf("session_start id = %q", id)
	}
}

// EOF: "tui_session_event_test.go"
