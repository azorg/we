// File: "filter_test.go"

package ext

import (
	"context"
	"testing"
	"time"
)

func TestLuaToolFilter(t *testing.T) {
	for _, body := range []string{`return nil`, `return "pass"`, `return {action="pass",extra=true}`, `return {action="allow"}`, `error("private detail")`, `we.ui.confirm("no"); return {action="pass"}`, `while true do end`} {
		t.Run(body, func(t *testing.T) {
			dir, m := makeLuaExt(t, "function tool_call_before(call) "+body+" end")
			m.Provides = map[string]any{"hooks": []string{ToolFilterHook}}
			rt, err := StartLua(dir, m, LuaOptions{Timeout: 100 * time.Millisecond, UI: &fakeUI{}})
			if err != nil {
				t.Fatal(err)
			}
			defer rt.Close()
			if got := rt.FilterToolCall(context.Background(), "id", "tool", "resource"); got != "" {
				t.Fatalf("unexpected result: %q", got)
			}
		})
	}
}

// EOF: "filter_test.go"
