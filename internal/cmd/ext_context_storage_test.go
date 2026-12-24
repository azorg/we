// File: "ext_context_storage_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
)

func TestExtensionContextAndStorageHost(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	manifest := `name: ctxdemo
version: 0.1.0
api_version: "1"
runtime: lua
description: context storage test
entry: main.lua
permissions:
  storage: true
`
	script := `
function register()
  return {tools={{name="probe", description="probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  we.storage.set("ns:a", "1")
  we.storage.set("ns:b", "2")
  we.storage.set("other", "3")
  local ns = we.storage.namespace("ns")
  ns.set("c", "4")
  local before = ns.list()
  local deleted = we.storage.delete("ns:b")
  local missing = we.storage.delete("ns:missing")
  local after = ns.list()
  return {sid = ctx.session_id, wd = ctx.workdir, before = before,
    deleted = deleted, missing = missing, after = after, all = we.storage.list()}
end
registerCommand("ctxcmd", {
  description = "context command",
  handler = function(args) return ctx.session_id .. "|" .. ctx.workdir end,
})
`
	extDir := writeExtFiles(t, t.TempDir(), "ctxdemo", manifest, script)
	host := newExtHost(ws, false, 2*time.Second, nil)
	host.session = func() *session.Session {
		return &session.Session{Header: session.Header{ID: "sess-42"}}
	}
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
	if out["sid"] != "sess-42" || out["wd"] != ws {
		t.Fatalf("ctx = %#v, want sid=sess-42 wd=%s", out, ws)
	}
	if out["deleted"] != true || out["missing"] != false {
		t.Fatalf("delete results = %#v", out)
	}
	for key, want := range map[string][]string{
		"before": {"a", "b", "c"},
		"after":  {"a", "c"},
		"all":    {"ns:a", "ns:c", "other"},
	} {
		got, _ := out[key].([]any)
		if len(got) != len(want) {
			t.Fatalf("%s = %#v, want %v", key, out[key], want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s = %#v, want %v", key, out[key], want)
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(agentDir, "ext-state", "ctxdemo.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, `"ns:a"`) || !strings.Contains(text, `"ns:c"`) || strings.Contains(text, `"ns:b"`) {
		t.Fatalf("storage file = %q", text)
	}
	var cmd *extCommand
	for i := range res.commands {
		if res.commands[i].Name == "ctxcmd" {
			cmd = &res.commands[i]
		}
	}
	if cmd == nil {
		t.Fatal("ctxcmd command missing")
	}
	got, err := cmd.Run(nil)
	if err != nil || got != "sess-42|"+ws {
		t.Fatalf("command ctx = %q err=%v, want sess-42|%s", got, err, ws)
	}
}

// EOF: "ext_context_storage_test.go"
