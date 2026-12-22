// File: "ext_model_api_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

type fakeModelState struct {
	current string
}

func (f *fakeModelState) ModelCurrent() string { return f.current }
func (f *fakeModelState) ModelSelect(ref string) error {
	if ref != "mock/m2" && ref != "mock/m1" {
		return errors.New("unknown model")
	}
	f.current = ref
	return nil
}

func TestExtensionModelAPIHost(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	models := `default-model: mock/m1
providers:
  mock:
    api: openai-completions
    base-url: http://127.0.0.1:1/v1
    models:
      m1: {}
      m2: {name: "M2", context-window: 64000, max-tokens: 4096}
`
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := `name: modelapi
version: 0.1.0
api_version: "1"
runtime: lua
description: model API test
entry: main.lua
permissions:
  model: true
`
	script := `
function register()
  return {tools={{name="probe", description="probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  local list = we.model.list()
  local before = we.model.current()
  local selected = we.model.select(args.ref)
  local after = we.model.current()
  return {list = list, before = before, selected = selected, after = after}
end
`
	extDir := writeExtFiles(t, t.TempDir(), "modelapi", manifest, script)
	state := &fakeModelState{current: "mock/m1"}
	host := newExtHost(ws, false, 2*time.Second, nil)
	host.modelRef = "mock/m1"
	host.modelState = func() extensionModelState { return state }
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{extDir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, ok := reg.Get("probe")
	if !ok {
		t.Fatal("probe missing")
	}
	raw, _ := json.Marshal(map[string]any{"ref": "mock/m2"})
	callRes, err := tool.Handler(context.Background(), ws, raw, tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatal(err)
	}
	list, _ := out["list"].([]any)
	if len(list) != 2 {
		t.Fatalf("list = %#v", out["list"])
	}
	first, _ := list[0].(map[string]any)
	second, _ := list[1].(map[string]any)
	if first["ref"] != "mock/m1" || second["ref"] != "mock/m2" || second["context_window"] != float64(64000) || second["max_tokens"] != float64(4096) {
		t.Fatalf("list entries = %#v", list)
	}
	if out["before"] != "mock/m1" || out["selected"] != true || out["after"] != "mock/m2" || state.current != "mock/m2" || host.modelRef != "mock/m2" {
		t.Fatalf("result = %#v state=%q host=%q", out, state.current, host.modelRef)
	}

	// Without an interactive bridge select is unavailable, while current and
	// list still work from the host model ref.
	host2 := newExtHost(ws, false, 2*time.Second, nil)
	host2.modelRef = "mock/m1"
	reg2 := tools.NewRegistry()
	res2, err := registerExtensionToolsFullHost(reg2, ws, false, []string{extDir}, true, 2*time.Second, host2)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.cleanup()
	tool2, _ := reg2.Get("probe")
	resCall, _ := tool2.Handler(context.Background(), ws, raw, tools.StrictPolicy())
	if !resCall.IsError || !strings.Contains(resCall.Output, "unavailable") {
		t.Fatalf("no-bridge result = %+v", resCall)
	}
}

// EOF: "ext_model_api_test.go"
