// File: "lua_recovery_reply_test.go"

package ext

import (
	"context"
	"fmt"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func TestLuaRecoveryReplyStrict(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   luaRecoveryReply
		bad    bool
	}{
		{"no results", "return", luaRecoveryReply{}, false},
		{"nil", "return nil", luaRecoveryReply{}, false},
		{"deny", `return {kind="deny"}`, luaRecoveryReply{deny: true}, false},
		{"minimum", fmt.Sprintf(`return {kind="delay", delay_ms=%d}`, minLuaRecoveryDelayMS), luaRecoveryReply{delayMS: minLuaRecoveryDelayMS}, false},
		{"maximum", fmt.Sprintf(`return {kind="delay", delay_ms=%d}`, maxLuaRecoveryDelayMS), luaRecoveryReply{delayMS: maxLuaRecoveryDelayMS}, false},
		{"multiple results", "return nil, nil", luaRecoveryReply{}, true},
		{"non-table", `return "deny"`, luaRecoveryReply{}, true},
		{"empty", "return {}", luaRecoveryReply{}, true},
		{"unknown action", `return {kind="retry"}`, luaRecoveryReply{}, true},
		{"wrong action type", "return {kind=1}", luaRecoveryReply{}, true},
		{"extra field", `return {kind="deny", delay_ms=1}`, luaRecoveryReply{}, true},
		{"array field", `return {kind="deny", false}`, luaRecoveryReply{}, true},
		{"non-array key", `return {kind="deny", [0]=true}`, luaRecoveryReply{}, true},
		{"sparse array", `return {kind="deny", [200]=true}`, luaRecoveryReply{}, true},
		{"missing delay", `return {kind="delay"}`, luaRecoveryReply{}, true},
		{"wrong delay field", `return {kind="delay", delay=1}`, luaRecoveryReply{}, true},
		{"numeric string", `return {kind="delay", delay_ms="1"}`, luaRecoveryReply{}, true},
		{"fraction", `return {kind="delay", delay_ms=1.5}`, luaRecoveryReply{}, true},
		{"zero", `return {kind="delay", delay_ms=0}`, luaRecoveryReply{}, true},
		{"negative", `return {kind="delay", delay_ms=-1}`, luaRecoveryReply{}, true},
		{"nan", `return {kind="delay", delay_ms=0/0}`, luaRecoveryReply{}, true},
		{"infinity", `return {kind="delay", delay_ms=1/0}`, luaRecoveryReply{}, true},
		{"above maximum", fmt.Sprintf(`return {kind="delay", delay_ms=%d}`, maxLuaRecoveryDelayMS+1), luaRecoveryReply{}, true},
		{"overflow", `return {kind="delay", delay_ms=1e30}`, luaRecoveryReply{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			L := lua.NewState(lua.Options{SkipOpenLibs: true})
			defer L.Close()
			// The decoder must ignore unrelated values below the result base.
			L.Push(lua.LString("base"))
			base := L.GetTop()
			if err := L.DoString(tc.source); err != nil {
				t.Fatal(err)
			}
			got, err := decodeLuaRecoveryReply(context.Background(), L, base)
			if (err != nil) != tc.bad || got != tc.want {
				t.Fatalf("reply=%+v err=%v, want %+v bad=%t", got, err, tc.want, tc.bad)
			}
		})
	}
}

func TestLuaRecoveryReplyDoesNotCallMetamethods(t *testing.T) {
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer L.Close()
	metatable := L.NewTable()
	metatable.RawSetString("__index", L.NewFunction(func(*lua.LState) int {
		t.Error("decoder entered Lua via metamethod")
		return 0
	}))
	table := L.NewTable()
	table.RawSetString("kind", lua.LString("deny"))
	L.SetMetatable(table, metatable)
	L.Push(table)
	if _, err := decodeLuaRecoveryReply(context.Background(), L, 0); err != errLuaRecoveryReply {
		t.Fatalf("reply with metatable returned %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := decodeLuaRecoveryReply(ctx, L, L.GetTop()); err != errLuaRecoveryReply {
		t.Fatalf("canceled abstention returned %v", err)
	}
}

func FuzzLuaRecoveryReplyDelay(f *testing.F) {
	f.Add(float64(1), false, false)
	f.Add(float64(maxLuaRecoveryDelayMS), false, false)
	f.Add(float64(-1), false, false)
	f.Add(1.5, false, false)
	f.Add(float64(1), true, false)
	f.Add(float64(1), false, true)
	f.Fuzz(func(t *testing.T, n float64, asString, extra bool) {
		L := lua.NewState(lua.Options{SkipOpenLibs: true})
		defer L.Close()
		table := L.NewTable()
		table.RawSetString("kind", lua.LString("delay"))
		var value lua.LValue = lua.LNumber(n)
		if asString {
			value = lua.LString(value.String())
		}
		table.RawSetString("delay_ms", value)
		if extra {
			table.RawSetString("extra", lua.LTrue)
		}
		L.Push(table)
		got, err := decodeLuaRecoveryReply(context.Background(), L, 0)
		want := !asString && !extra && n >= minLuaRecoveryDelayMS && n <= maxLuaRecoveryDelayMS && n == float64(int64(n))
		if (err == nil) != want || want && (got.delayMS != int64(n) || got.deny) || !want && got != (luaRecoveryReply{}) {
			t.Fatalf("value=%v, string=%t, extra=%t: reply=%+v err=%v", n, asString, extra, got, err)
		}
	})
}

// EOF: "lua_recovery_reply_test.go"
