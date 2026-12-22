// File: "ext_session_state_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
)

func TestExtensionSessionStateHost(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	manifest := `name: statedemo
version: 0.1.0
api_version: "1"
runtime: lua
description: session state test
entry: main.lua
permissions:
  session-state: true
`
	script := `
function register()
  return {tools={{name="probe", description="probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  we.session.state.set("plan", {step = 1})
  we.session.state.set("other", "x")
  local got = we.session.state.get("plan")
  local keys = we.session.state.list()
  local deleted = we.session.state.delete("plan")
  local after = we.session.state.get("plan") == nil
  return {step = got.step, keys = keys, deleted = deleted, after = after}
end
`
	extDir := writeExtFiles(t, t.TempDir(), "statedemo", manifest, script)
	sess := &session.Session{
		Header:   session.Header{ID: "sess-state"},
		Messages: []llm.Message{{Role: "user", Content: "a"}, {Role: "assistant", Content: "b"}},
	}
	host := newExtHost(ws, false, 2*time.Second, nil)
	host.session = func() *session.Session { return sess }
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{extDir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, ok := reg.Get("probe")
	if !ok {
		t.Fatalf("probe missing: %v", reg.SortedNames())
	}
	callRes, err := tool.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatal(err)
	}
	if out["step"] != float64(1) || out["deleted"] != true || out["after"] != true {
		t.Fatalf("result = %#v", out)
	}
	keys, _ := out["keys"].([]any)
	if len(keys) != 2 || keys[0] != "other" || keys[1] != "plan" {
		t.Fatalf("keys = %#v", out["keys"])
	}
	var setEntry, deleteEntry bool
	for _, entry := range sess.Custom {
		if entry.CustomType == session.ExtensionStateType("statedemo", "plan") {
			if entry.Index != 2 {
				t.Fatalf("state index = %d, want 2", entry.Index)
			}
			if entry.Deleted {
				deleteEntry = true
			} else {
				setEntry = true
			}
		}
	}
	if !setEntry || !deleteEntry {
		t.Fatalf("custom entries = %#v", sess.Custom)
	}

	// A session without a bridge is unavailable (e.g. --no-session).
	host2 := newExtHost(ws, false, 2*time.Second, nil)
	host2.session = func() *session.Session { return nil }
	reg2 := tools.NewRegistry()
	res2, err := registerExtensionToolsFullHost(reg2, ws, false, []string{extDir}, true, 2*time.Second, host2)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.cleanup()
	tool2, _ := reg2.Get("probe")
	callRes2, _ := tool2.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if !callRes2.IsError || !strings.Contains(callRes2.Output, "unavailable") {
		t.Fatalf("no-session result = %+v", callRes2)
	}
}

// EOF: "ext_session_state_test.go"
