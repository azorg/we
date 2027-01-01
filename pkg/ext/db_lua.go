// File: "db_lua.go"

package ext

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// luaDBTimeout returns the per-call context budget for one database call.
func (r *LuaRuntime) luaDBTimeout(L *lua.LState) (context.Context, context.CancelFunc) {
	timeout := r.opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return context.WithTimeout(L.Context(), timeout)
}

// luaDBIntValue converts a SQLite integer to a Lua number when exact in the
// IEEE-754 range and to a decimal string otherwise.
func luaDBIntValue(value int64) lua.LValue {
	const maxSafe = int64(1)<<53 - 1
	if value > maxSafe || value < -maxSafe {
		return lua.LString(strconv.FormatInt(value, 10))
	}
	return lua.LNumber(value)
}

// luaDBValue converts one host database value to a Lua value.
func luaDBValue(value any) lua.LValue {
	switch v := value.(type) {
	case nil:
		return lua.LNil
	case int64:
		return luaDBIntValue(v)
	case float64:
		return lua.LNumber(v)
	case string:
		return lua.LString(v)
	case []byte:
		return lua.LString(string(v))
	default:
		return lua.LString("")
	}
}

// luaDBParams validates an optional positional parameter array.
func luaDBParams(value lua.LValue) ([]any, error) {
	if value == nil || value == lua.LNil {
		return nil, nil
	}
	tbl, ok := value.(*lua.LTable)
	if !ok {
		return nil, errors.New("params must be an array")
	}
	values := map[int]any{}
	count := 0
	maxIndex := 0
	var typeErr error
	tbl.ForEach(func(key, val lua.LValue) {
		if typeErr != nil {
			return
		}
		if key.Type() != lua.LTNumber {
			typeErr = errors.New("params must be an array")
			return
		}
		num := float64(key.(lua.LNumber))
		index := int(num)
		if float64(index) != num || index < 1 || index > 128 {
			typeErr = errors.New("params must be a dense array of at most 128 values")
			return
		}
		switch val.Type() {
		case lua.LTBool:
			values[index] = bool(val.(lua.LBool))
		case lua.LTString:
			values[index] = string(val.(lua.LString))
		case lua.LTNumber:
			numVal := float64(val.(lua.LNumber))
			if math.IsNaN(numVal) || math.IsInf(numVal, 0) {
				typeErr = errors.New("params must be finite numbers")
				return
			}
			values[index] = numVal
		default:
			typeErr = errors.New("params must contain only nil, boolean, number or string")
			return
		}
		count++
		if index > maxIndex {
			maxIndex = index
		}
	})
	if typeErr != nil {
		return nil, typeErr
	}
	if count == 0 {
		return []any{}, nil
	}
	if maxIndex != count {
		return nil, errors.New("params must be a dense array")
	}
	args := make([]any, count)
	for index := 1; index <= count; index++ {
		value, ok := values[index]
		if !ok {
			return nil, errors.New("params must be a dense array")
		}
		args[index-1] = value
	}
	return args, nil
}

// luaDBHandleTable builds the Lua method table for one open database handle
// using the ordinary per-call timeout.
func (r *LuaRuntime) luaDBHandleTable(handle DBHandle, name string, allowTransaction bool) *lua.LTable {
	return r.luaDBHandleTableWithTimeout(handle, name, allowTransaction, r.luaDBTimeout)
}

// luaDBHandleTableWithTimeout builds the Lua method table for one open
// database handle using the supplied per-call context factory.
func (r *LuaRuntime) luaDBHandleTableWithTimeout(handle DBHandle, name string, allowTransaction bool, timeout func(*lua.LState) (context.Context, context.CancelFunc)) *lua.LTable {
	L := r.L
	table := L.NewTable()
	luaDBTimeout := timeout

	table.RawSetString("exec", L.NewFunction(func(L *lua.LState) int {
		query := strings.TrimSpace(L.CheckString(2))
		args, err := luaDBParams(L.Get(3))
		if err != nil {
			L.RaiseError("db.exec: %v", err)
			return 0
		}
		ctx, cancel := luaDBTimeout(L)
		defer cancel()
		changes, lastID, err := handle.Exec(ctx, query, args)
		if err != nil {
			L.RaiseError("db.exec: %v", err)
			return 0
		}
		out := L.NewTable()
		out.RawSetString("changes", luaDBIntValue(changes))
		out.RawSetString("last_insert_id", luaDBIntValue(lastID))
		L.Push(out)
		return 1
	}))

	table.RawSetString("query", L.NewFunction(func(L *lua.LState) int {
		query := strings.TrimSpace(L.CheckString(2))
		args, err := luaDBParams(L.Get(3))
		if err != nil {
			L.RaiseError("db.query: %v", err)
			return 0
		}
		maxRows := 500
		if L.GetTop() >= 4 && L.Get(4) != lua.LNil {
			raw := float64(L.CheckNumber(4))
			if raw != math.Trunc(raw) || raw < 1 || raw > 5000 {
				L.RaiseError("db.query: max_rows must be a whole number 1..5000")
				return 0
			}
			maxRows = int(raw)
		}
		ctx, cancel := luaDBTimeout(L)
		defer cancel()
		rows, err := handle.Query(ctx, query, args, maxRows)
		if err != nil {
			L.RaiseError("db.query: %v", err)
			return 0
		}
		out := L.NewTable()
		for index, row := range rows {
			rowTable := L.NewTable()
			for column, value := range row {
				if value == nil {
					continue
				}
				rowTable.RawSetString(column, luaDBValue(value))
			}
			out.RawSetInt(index+1, rowTable)
		}
		L.Push(out)
		return 1
	}))

	table.RawSetString("user_version", L.NewFunction(func(L *lua.LState) int {
		ctx, cancel := luaDBTimeout(L)
		defer cancel()
		version, err := handle.UserVersion(ctx)
		if err != nil {
			L.RaiseError("db.user_version: %v", err)
			return 0
		}
		L.Push(luaDBIntValue(version))
		return 1
	}))

	table.RawSetString("set_user_version", L.NewFunction(func(L *lua.LState) int {
		raw := float64(L.CheckNumber(2))
		if raw != math.Trunc(raw) || raw < 0 || raw > math.MaxInt32 {
			L.RaiseError("db.set_user_version: version must be a whole number 0..2147483647")
			return 0
		}
		ctx, cancel := luaDBTimeout(L)
		defer cancel()
		if err := handle.SetUserVersion(ctx, int64(raw)); err != nil {
			L.RaiseError("db.set_user_version: %v", err)
			return 0
		}
		L.Push(lua.LTrue)
		return 1
	}))

	if !allowTransaction {
		r.fenceTimerFunctions(table, false, false)
		return table
	}
	table.RawSetString("close", L.NewFunction(func(L *lua.LState) int {
		if err := handle.Close(); err != nil {
			L.RaiseError("db.close: %v", err)
			return 0
		}
		if current, ok := r.dbHandles[name]; ok && current == handle {
			delete(r.dbHandles, name)
			delete(r.dbTables, name)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	table.RawSetString("transaction", L.NewFunction(func(L *lua.LState) int {
		fn := L.CheckFunction(2)
		ctx, cancel := luaDBTimeout(L)
		err := handle.Begin(ctx)
		cancel()
		if err != nil {
			L.RaiseError("db.transaction: %v", err)
			return 0
		}
		txTable := r.luaDBHandleTableWithTimeout(handle, name, false, luaDBTimeout)
		L.Push(fn)
		L.Push(txTable)
		if callErr := L.PCall(1, 1, nil); callErr != nil {
			rollbackCtx, rollbackCancel := context.WithTimeout(context.Background(), time.Second)
			_ = handle.Rollback(rollbackCtx)
			rollbackCancel()
			L.RaiseError("db.transaction: %v", callErr)
			return 0
		}
		commitCtx, commitCancel := luaDBTimeout(L)
		commitErr := handle.Commit(commitCtx)
		commitCancel()
		if commitErr != nil {
			rollbackCtx, rollbackCancel := context.WithTimeout(context.Background(), time.Second)
			_ = handle.Rollback(rollbackCtx)
			rollbackCancel()
			L.RaiseError("db.transaction: commit: %v", commitErr)
			return 0
		}
		return 1
	}))
	r.fenceTimerFunctions(table, false, false)
	return table
}

// dbTable builds the we.db capability table for this Lua runtime.
func (r *LuaRuntime) dbTable() *lua.LTable {
	L := r.L
	table := L.NewTable()

	table.RawSetString("open", L.NewFunction(func(L *lua.LState) int {
		if !permissionGranted(r.man.Permissions, "db") {
			L.RaiseError("permission denied: db.open")
			return 0
		}
		name := strings.TrimSpace(L.CheckString(1))
		if name == "" {
			L.RaiseError("db.open: name is required")
			return 0
		}
		if existing, ok := r.dbTables[name]; ok {
			L.Push(existing)
			return 1
		}
		if r.opts.Capabilities.DBOpen == nil {
			L.RaiseError("db.open: unavailable")
			return 0
		}
		ctx, cancel := r.luaDBTimeout(L)
		defer cancel()
		handle, err := r.opts.Capabilities.DBOpen(ctx, name)
		if err != nil {
			L.RaiseError("db.open: %v", err)
			return 0
		}
		if handle == nil {
			L.RaiseError("db.open: unavailable")
			return 0
		}
		wrapped := r.luaDBHandleTable(handle, name, true)
		r.dbHandles[name] = handle
		r.dbTables[name] = wrapped
		L.Push(wrapped)
		return 1
	}))

	table.RawSetString("list", L.NewFunction(func(L *lua.LState) int {
		if !permissionGranted(r.man.Permissions, "db") {
			L.RaiseError("permission denied: db.list")
			return 0
		}
		if r.opts.Capabilities.DBList == nil {
			L.RaiseError("db.list: unavailable")
			return 0
		}
		ctx, cancel := r.luaDBTimeout(L)
		defer cancel()
		names, err := r.opts.Capabilities.DBList(ctx)
		if err != nil {
			L.RaiseError("db.list: %v", err)
			return 0
		}
		out := L.NewTable()
		for index, name := range names {
			out.RawSetInt(index+1, lua.LString(name))
		}
		L.Push(out)
		return 1
	}))

	return table
}

// EOF: "db_lua.go"
