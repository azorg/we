// File: "ext_events_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testEventHookList = `input, before_agent_start, agent_start, agent_end, agent_settled, turn_start, turn_end,
  message_start, message_update, message_end, tool_call, tool_result,
  tool_execution_start, tool_execution_update, tool_execution_end,
  subagent_start, subagent_end,
  context, context_with_system, before_provider_request,
  after_provider_response, provider_stream_event,
  session_start, session_info_changed, session_before_switch,
  session_before_fork, session_before_compact, session_compact,
  session_compact_failed, session_before_tree, session_tree,
  session_shutdown, project_trust, resources_discover, user_bash,
  model_select, thinking_level_select, flag`

func writeEventExt(t *testing.T, agentDir, name, outFile, extraScript string) string {
	t.Helper()
	root := filepath.Join(agentDir, "ext")
	manifest := `name: ` + name + `
version: 0.1.0
api_version: "1"
runtime: lua
description: event coverage test
entry: main.lua
permissions:
  fs:
    write: [` + outFile + `]
provides:
  hooks: [` + testEventHookList + `]
`
	script := `
local events = {}
function register()
  return {tools={{name="evt_noop", description="noop", schema={type="object"}}}, hooks={}}
end
function invoke(name, args) return {ok = true} end
function event(name, payload)
  local keys = {}
  if type(payload) == "table" then
    for k in pairs(payload) do keys[#keys + 1] = tostring(k) end
  end
  table.sort(keys)
  events[#events + 1] = {name = name, keys = table.concat(keys, ",")}
  if name == "session_shutdown" then
    we.fs.write("` + outFile + `", json.encode(events))
  end
` + extraScript + `
end
`
	return writeExtFiles(t, root, name, manifest, script)
}

func readEventLog(t *testing.T, path string) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("event log missing: %v", err)
	}
	var entries []struct {
		Name string `json:"name"`
		Keys string `json:"keys"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("event log invalid: %v\n%s", err, data)
	}
	out := map[string][]string{}
	for _, e := range entries {
		out[e.Name] = append(out[e.Name], e.Keys)
	}
	return out
}

func TestRunExtensionEventsCoverage(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	sessionDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeEventExt(t, agentDir, "evtext", "events.json", "")
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"t1","name":"evt_noop","input":{}}],"stop_reason":"tool_use"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--auto", "--session-dir", sessionDir, "--session-id", "evt-session-1",
		"--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", srv.URL,
		"--thinking", "low", "hi"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "done" {
		t.Fatalf("run: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	events := readEventLog(t, filepath.Join(ws, "events.json"))
	for _, name := range []string{
		"input", "before_agent_start", "agent_start", "turn_start", "turn_end",
		"message_start", "message_end", "tool_call", "tool_result",
		"tool_execution_start", "tool_execution_update", "tool_execution_end",
		"context", "context_with_system", "before_provider_request",
		"after_provider_response", "agent_end", "agent_settled",
		"session_start", "session_info_changed", "session_before_switch",
		"session_shutdown", "project_trust", "resources_discover",
		"model_select", "thinking_level_select",
	} {
		if len(events[name]) == 0 {
			t.Errorf("missing event %q (got %v)", name, sortedEventNames(events))
		}
	}
	for name, fragment := range map[string]string{
		"input":                   "prompt",
		"session_start":           "session_id",
		"session_before_switch":   "session_id",
		"session_info_changed":    "session_id",
		"project_trust":           "workdir",
		"resources_discover":      "workdir",
		"model_select":            "model",
		"thinking_level_select":   "thinking",
		"tool_call":               "tool",
		"before_provider_request": "model",
		"session_shutdown":        "reason",
	} {
		if got := events[name]; len(got) > 0 && !strings.Contains(got[0], fragment) {
			t.Errorf("event %q payload keys %q missing %q", name, got[0], fragment)
		}
	}
}

func sortedEventNames(events map[string][]string) []string {
	out := make([]string, 0, len(events))
	for name := range events {
		out = append(out, name)
	}
	return out
}

// TestRunSubagentExtensionEvents checks that a subagent run dispatches the
// subagent_start/subagent_end extension hooks (SPEC-D 5.6) in a plain
// `we run` (text mode, no JSON event stream), with the subagent snapshot in
// the payload.
func TestRunSubagentExtensionEvents(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	sessionDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("E2E_KEY", "e2e-key")
	writeEventExt(t, agentDir, "evtext", "events.json", "")
	roleDir := filepath.Join(agentDir, "agents")
	if err := os.MkdirAll(roleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	role := "---\nname: helper\ndescription: child helper role\nmodel: mock/child\n---\nCHILD-ROLE-PROMPT\n"
	if err := os.WriteFile(filepath.Join(roleDir, "helper.md"), []byte(role), 0o644); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()

	var mu sync.Mutex
	parentCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(string(body), "CHILD-ROLE-PROMPT") {
			_, _ = w.Write([]byte(`{"id":"c1","type":"message","role":"assistant","model":"child","content":[{"type":"text","text":"child-ok"}],"stop_reason":"end_turn"}`))
			return
		}
		parentCalls++
		if parentCalls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"t1","name":"agent","input":{"prompt":"nested task","role":"helper"}}],"stop_reason":"tool_use"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"parent-final"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	models := "default-model: mock/m1\nproviders:\n  mock:\n    api: anthropic-messages\n    base-url: " + srv.URL + "\n    api-key-env: E2E_KEY\n    models:\n      m1: {}\n      child: {}\n"
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--auto", "--no-session", "--session-dir", sessionDir, "--session-id", "evt-subagent-1", "--model", "mock/m1", "parent task"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "parent-final" {
		t.Fatalf("run: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	events := readEventLog(t, filepath.Join(ws, "events.json"))
	for _, name := range []string{"subagent_start", "subagent_end"} {
		if len(events[name]) == 0 {
			t.Fatalf("missing subagent event %q (got %v)", name, sortedEventNames(events))
		}
	}
	for _, name := range []string{"subagent_start", "subagent_end"} {
		keys := events[name][0]
		for _, want := range []string{"agent_id", "agent_role", "id", "role", "model", "depth", "status", "step", "max_steps"} {
			if !strings.Contains(keys, want) {
				t.Errorf("event %q payload keys %q missing %q", name, keys, want)
			}
		}
	}
	if strings.Contains(events["subagent_start"][0], "usage") {
		t.Errorf("subagent_start payload unexpectedly carries usage: %q", events["subagent_start"][0])
	}
	if !strings.Contains(events["subagent_end"][0], "usage") {
		t.Errorf("subagent_end payload missing usage: %q", events["subagent_end"][0])
	}
}

func TestExtensionEventHandlerErrorDoesNotCrash(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	writeExtFiles(t, root, "boomhook", `name: boomhook
version: 0.1.0
api_version: "1"
runtime: lua
description: failing hook isolation
entry: main.lua
permissions: {}
provides:
  hooks: [input, before_agent_start, agent_start, tool_call, turn_end, agent_end, session_shutdown]
`, `
function register() return {tools={}, hooks={}} end
function event(name, payload)
  error("boom:" .. tostring(name))
end
`)
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"t1","name":"ls","input":{"path":"."}}],"stop_reason":"tool_use"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"still-ok"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--auto", "--no-session", "--provider", "anthropic-messages", "--model", "m1",
		"--api-key", "k", "--base-url", srv.URL, "hi"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "still-ok" {
		t.Fatalf("core affected by failing hook: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestTUIEventsUserBashAndSession(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	sessionDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeKeylessLocalModels(t, agentDir)
	writeEventExt(t, agentDir, "tuievents", "tuievents.json", "")
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	var out, errOut strings.Builder
	code := Main([]string{"we", "tui", "--no-mcp", "--session-dir", sessionDir, "--session-id", "tui-evt-1"},
		IO{Stdin: strings.NewReader("/name chat\n!echo hi\n/compact\n/quit\n"), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("tui: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	events := readEventLog(t, filepath.Join(ws, "tuievents.json"))
	for _, name := range []string{"session_start", "session_info_changed", "user_bash", "session_before_compact", "session_compact_failed", "session_shutdown"} {
		if len(events[name]) == 0 {
			t.Errorf("missing TUI event %q (got %v)", name, sortedEventNames(events))
		}
	}
	if got := events["user_bash"]; len(got) > 0 && !strings.Contains(got[0], "command") {
		t.Errorf("user_bash payload keys = %q", got[0])
	}
}

// EOF: "ext_events_test.go"
