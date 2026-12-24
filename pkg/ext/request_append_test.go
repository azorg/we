// File: "request_append_test.go"

package ext

import (
	"context"
	"testing"
)

func TestLuaRequestAppend(t *testing.T) {
	dir, m := makeLuaExt(t, `function request_append(stage,data)
 if stage ~= "input" then error("unexpected call") end
 if data.prompt == "bad" then return {append="ok",role="system"} end
 if data.prompt == "empty" then return nil end
 return {append=data.prompt}
end`)
	for _, bad := range []any{true, "input", []any{"other"}, []any{"*"}, []any{1}} {
		m.Permissions["request-append"] = bad
		if len(Validate(m)) == 0 {
			t.Errorf("accepted %v", bad)
		}
	}
	m.Permissions["request-append"] = []any{"input"}
	rt, err := StartLua(dir, m, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	for _, tc := range []struct {
		stage, prompt, want string
		fail                bool
	}{{"input", "yes", "yes", false}, {"input", "empty", "", false}, {"context", "yes", "", false}, {"input", "bad", "", true}} {
		got, err := rt.RequestAppend(context.Background(), tc.stage, map[string]any{"prompt": tc.prompt})
		if got != tc.want || (err != nil) != tc.fail {
			t.Errorf("%+v: %q %v", tc, got, err)
		}
	}
}

// EOF: "request_append_test.go"
