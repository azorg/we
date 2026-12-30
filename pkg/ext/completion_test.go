// File: "completion_test.go"

package ext

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseCommandCompletionsNormalizesAndBounds(t *testing.T) {
	raw := []any{
		"alpha",
		" alpha ",
		map[string]any{"name": "beta", "description": "second"},
		map[string]any{"value": "gamma", "desc": "third"},
		map[string]any{"name": "bad token"},
		map[string]any{"name": "invalid-desc", "description": "keep\nline"},
		map[string]any{"name": strings.Repeat("x", 257)},
		map[string]any{"name": "delta", "description": strings.Repeat("y", 161)},
		42,
	}
	got := ParseCommandCompletions(raw)
	want := []CommandCompletion{
		{Name: "alpha"},
		{Name: "beta", Description: "second"},
		{Name: "gamma", Description: "third"},
		{Name: "invalid-desc"},
		{Name: "delta"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseCommandCompletions = %#v, want %#v", got, want)
	}
	if got := ParseCommandCompletions("not-an-array"); got != nil {
		t.Fatalf("non-array result = %#v, want nil", got)
	}
	var many []any
	for i := 0; i < 40; i++ {
		many = append(many, string(rune('a'+i%26))+strings.Repeat("z", i))
	}
	if got := ParseCommandCompletions(many); len(got) != commandCompletionLimit {
		t.Fatalf("bounded result = %d, want %d", len(got), commandCompletionLimit)
	}
	if got := CommandCompletionInvokeName("/say-select"); got != "command-completion:say-select" {
		t.Fatalf("CommandCompletionInvokeName = %q", got)
	}
}

func TestLuaCommandCompletionHandler(t *testing.T) {
	script := `
local completed = 0
registerCommand("pick", {
  description = "pick one",
  handler = function(args) return "handler:" .. tostring(args.args[1] or "") end,
  completion = function(args)
    completed = completed + 1
    return {
      {name = "alpha", description = "first"},
      "beta",
      {name = "alpha"},
    }
  end,
})
registerCommand("ignored", {
  description = "ignored completion",
  handler = function() return "ignored" end,
  completion = "not a function",
})
function invoke(name, args)
  return {calls = completed}
end
`
	dir, m := makeLuaExt(t, script)
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	defer rt.Close()
	reg, err := rt.Register(context.Background())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(reg.Commands) != 2 {
		t.Fatalf("commands = %#v", reg.Commands)
	}
	first, _ := reg.Commands[0].(map[string]any)
	second, _ := reg.Commands[1].(map[string]any)
	if first["completion"] != true || second["completion"] != nil {
		t.Fatalf("completion markers = %#v / %#v", first, second)
	}
	raw, err := rt.Invoke(context.Background(), CommandCompletionInvokeName("pick"), map[string]any{
		"args": []string{"--lang", "ru"}, "prefix": "al",
	})
	if err != nil {
		t.Fatalf("Invoke completion: %v", err)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode completion: %v", err)
	}
	got := ParseCommandCompletions(value)
	if len(got) != 2 || got[0].Name != "alpha" || got[0].Description != "first" || got[1].Name != "beta" {
		t.Fatalf("completions = %#v", got)
	}
	// Completion must not invoke the command handler.
	raw, err = rt.Invoke(context.Background(), "command:pick", map[string]any{"args": []string{"x"}})
	if err != nil || !strings.Contains(string(raw), `"handler:x"`) {
		t.Fatalf("handler result = %s err=%v", raw, err)
	}
	if _, err := rt.Invoke(context.Background(), CommandCompletionInvokeName("ignored"), nil); err == nil {
		t.Fatal("malformed completion registration was callable")
	}
}

func TestLuaRegisterResultCommandCompletion(t *testing.T) {
	script := `
local completed = 0
function register()
  return {tools = {}, commands = {{
    name = "say-select",
    description = "select voice",
    completion = function(args)
      completed = completed + 1
      return {{name = "ru_RU-denis-medium", description = "ru"}, "en_US-ljspeech-medium"}
    end,
  }, {
    name = "plain",
    description = "no completion",
    completion = "bad",
  }}}
end
function invoke(name, args)
  return "handler:" .. tostring(name) .. ":" .. tostring(completed)
end
`
	dir, m := makeLuaExt(t, script)
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	defer rt.Close()
	reg, err := rt.Register(context.Background())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(reg.Commands) != 2 {
		t.Fatalf("commands = %#v", reg.Commands)
	}
	first, _ := reg.Commands[0].(map[string]any)
	second, _ := reg.Commands[1].(map[string]any)
	if first["completion"] != true || second["completion"] != nil {
		t.Fatalf("completion markers = %#v / %#v", first, second)
	}
	raw, err := rt.Invoke(context.Background(), CommandCompletionInvokeName("say-select"), map[string]any{"args": []string{}})
	if err != nil {
		t.Fatalf("Invoke completion: %v", err)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode completion: %v", err)
	}
	got := ParseCommandCompletions(value)
	if len(got) != 2 || got[0].Name != "ru_RU-denis-medium" || got[0].Description != "ru" || got[1].Name != "en_US-ljspeech-medium" {
		t.Fatalf("completions = %#v", got)
	}
	raw, err = rt.Invoke(context.Background(), "say-select", nil)
	if err != nil || string(raw) != `"handler:say-select:1"` {
		t.Fatalf("handler result = %s err=%v", raw, err)
	}
	if _, err := rt.Invoke(context.Background(), CommandCompletionInvokeName("plain"), nil); err == nil {
		t.Fatal("non-function completion registration was callable")
	}
}

// EOF: "completion_test.go"
