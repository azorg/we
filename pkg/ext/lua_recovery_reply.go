// File: "lua_recovery_reply.go"

package ext

import (
	"context"
	"errors"
	"math"

	lua "github.com/yuin/gopher-lua"
)

var errLuaRecoveryReply = errors.New("extension: invalid recovery proposal reply")

type luaRecoveryReply struct {
	deny    bool
	delayMS int64
}

// decodeLuaRecoveryReply expects only results of the isolated, addressed call
// on the stack, starting just above base. It invokes no Lua code and retains
// no VM references. An error must not be interpreted as abstention.
func decodeLuaRecoveryReply(ctx context.Context, L *lua.LState, base int) (luaRecoveryReply, error) {
	if ctx.Err() != nil || base < 0 || base > L.GetTop() {
		return luaRecoveryReply{}, errLuaRecoveryReply
	}
	switch L.GetTop() - base {
	case 0:
		return luaRecoveryReply{}, nil
	case 1:
		if L.Get(base+1) == lua.LNil {
			return luaRecoveryReply{}, nil
		}
	default:
		return luaRecoveryReply{}, errLuaRecoveryReply
	}
	table, ok := L.Get(base + 1).(*lua.LTable)
	if !ok || table.Metatable != lua.LNil {
		return luaRecoveryReply{}, errLuaRecoveryReply
	}
	// Use raw enumeration rather than Next (which consults historical keys).
	// The isolated evaluator must bound table allocations independently.
	fields := 0
	// Saturate after the maximum number of allowed fields. RawGetString
	// below then verifies that all present fields are the expected ones.
	table.ForEach(func(_, _ lua.LValue) {
		if fields <= 2 {
			fields++
		}
	})
	if ctx.Err() != nil {
		return luaRecoveryReply{}, errLuaRecoveryReply
	}
	switch table.RawGetString("kind") {
	case lua.LString("deny"):
		if fields == 1 {
			return luaRecoveryReply{deny: true}, nil
		}
	case lua.LString("delay"):
		if fields == 2 {
			if delay, ok := table.RawGetString("delay_ms").(lua.LNumber); ok {
				n := float64(delay)
				if n >= minLuaRecoveryDelayMS && n <= maxLuaRecoveryDelayMS && n == math.Trunc(n) {
					return luaRecoveryReply{delayMS: int64(n)}, nil
				}
			}
		}
	}
	return luaRecoveryReply{}, errLuaRecoveryReply
}

// EOF: "lua_recovery_reply.go"
