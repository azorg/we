// File: "index_api.go"

package ext

import (
	"context"
	"errors"
	"fmt"
	"math"

	lua "github.com/yuin/gopher-lua"
)

// IndexFileInfo is one allowed workspace file reported by the index broker.
type IndexFileInfo struct {
	// Path is the slash-separated path relative to the workspace root.
	Path string

	// Size is the file size in bytes.
	Size int64

	// ModTime is the modification time in Unix nanoseconds.
	ModTime int64
}

// IndexFingerprint is the content digest and metadata of one workspace file.
type IndexFingerprint struct {
	// Path is the slash-separated path relative to the workspace root.
	Path string

	// SHA256 is the lowercase hex content digest.
	SHA256 string

	// Size is the file size in bytes.
	Size int64

	// ModTime is the modification time in Unix nanoseconds.
	ModTime int64
}

// indexAPITimeout returns the per-call context budget for one index workspace
// or private database API call, capped independently of the long index
// provider operation budget.
func (r *LuaRuntime) indexAPITimeout(L *lua.LState) (context.Context, context.CancelFunc) {
	timeout := min(r.indexTimeout(), DefaultIndexAPITimeout)
	return context.WithTimeout(L.Context(), timeout)
}

// indexRequireGrant enforces permissions.index and the per-call host grant.
func (r *LuaRuntime) indexRequireGrant(L *lua.LState, op string) bool {
	if r.man.Permissions["index"] != true {
		L.RaiseError("%s: permission index is required", op)
		return false
	}
	if r.opts.IndexGrant == nil || !r.opts.IndexGrant() {
		L.RaiseError("%s: permission denied", op)
		return false
	}
	return true
}

// luaIndexStringList validates a dense Lua array of strings.
func luaIndexStringList(value lua.LValue) ([]string, error) {
	tbl, ok := value.(*lua.LTable)
	if !ok {
		return nil, errors.New("must be a list of strings")
	}
	values := map[int]string{}
	count := 0
	maxIndex := 0
	var typeErr error
	tbl.ForEach(func(key, val lua.LValue) {
		if typeErr != nil {
			return
		}
		if key.Type() != lua.LTNumber {
			typeErr = errors.New("must be a list of strings")
			return
		}
		num := float64(key.(lua.LNumber))
		index := int(num)
		if float64(index) != num || index < 1 || index > 4096 {
			typeErr = errors.New("must be a dense list of at most 4096 strings")
			return
		}
		text, ok := val.(lua.LString)
		if !ok {
			typeErr = errors.New("must contain only strings")
			return
		}
		values[index] = string(text)
		count++
		if index > maxIndex {
			maxIndex = index
		}
	})
	if typeErr != nil {
		return nil, typeErr
	}
	if count == 0 {
		return []string{}, nil
	}
	if maxIndex != count {
		return nil, errors.New("must be a dense list of strings")
	}
	out := make([]string, count)
	for index := 1; index <= count; index++ {
		text, ok := values[index]
		if !ok {
			return nil, errors.New("must be a dense list of strings")
		}
		out[index-1] = text
	}
	return out, nil
}

// luaIndexScanOptions validates the optional scan options table.
func luaIndexScanOptions(value lua.LValue) ([]string, int, error) {
	if value == nil || value == lua.LNil {
		return nil, 0, nil
	}
	tbl, ok := value.(*lua.LTable)
	if !ok {
		return nil, 0, errors.New("opts must be a table")
	}
	var extensions []string
	if raw := tbl.RawGetString("extensions"); raw != nil && raw != lua.LNil {
		list, err := luaIndexStringList(raw)
		if err != nil {
			return nil, 0, fmt.Errorf("extensions %v", err)
		}
		extensions = list
	}
	limit := 0
	if raw := tbl.RawGetString("limit"); raw != nil && raw != lua.LNil {
		num, ok := raw.(lua.LNumber)
		f := float64(num)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f > math.MaxInt32 {
			return nil, 0, errors.New("limit must be a non-negative whole number")
		}
		limit = int(f)
	}
	return extensions, limit, nil
}

// luaIndexFileTable converts one broker file entry to a Lua table.
func luaIndexFileTable(L *lua.LState, info IndexFileInfo) *lua.LTable {
	row := L.NewTable()
	row.RawSetString("path", lua.LString(info.Path))
	row.RawSetString("size", luaDBIntValue(info.Size))
	row.RawSetString("mtime", luaDBIntValue(info.ModTime))
	return row
}

// indexWorkspaceTable builds the restricted workspace broker API table.
func (r *LuaRuntime) indexWorkspaceTable() *lua.LTable {
	L := r.L
	table := L.NewTable()

	table.RawSetString("scan", L.NewFunction(func(L *lua.LState) int {
		if !r.indexRequireGrant(L, "index.workspace.scan") {
			return 0
		}
		extensions, limit, err := luaIndexScanOptions(L.Get(1))
		if err != nil {
			L.RaiseError("index.workspace.scan: %v", err)
			return 0
		}
		if r.opts.Capabilities.IndexScan == nil {
			L.RaiseError("index.workspace.scan: unavailable")
			return 0
		}
		ctx, cancel := r.indexAPITimeout(L)
		defer cancel()
		files, truncated, err := r.opts.Capabilities.IndexScan(ctx, extensions, limit)
		if err != nil {
			L.RaiseError("index.workspace.scan: %v", err)
			return 0
		}
		list := L.NewTable()
		for index, file := range files {
			list.RawSetInt(index+1, luaIndexFileTable(L, file))
		}
		out := L.NewTable()
		out.RawSetString("files", list)
		out.RawSetString("truncated", lua.LBool(truncated))
		L.Push(out)
		return 1
	}))

	table.RawSetString("read", L.NewFunction(func(L *lua.LState) int {
		if !r.indexRequireGrant(L, "index.workspace.read") {
			return 0
		}
		path, ok := L.Get(1).(lua.LString)
		if !ok {
			L.RaiseError("index.workspace.read: path must be a string")
			return 0
		}
		if r.opts.Capabilities.IndexRead == nil {
			L.RaiseError("index.workspace.read: unavailable")
			return 0
		}
		ctx, cancel := r.indexAPITimeout(L)
		defer cancel()
		text, err := r.opts.Capabilities.IndexRead(ctx, string(path))
		if err != nil {
			L.RaiseError("index.workspace.read: %v", err)
			return 0
		}
		L.Push(lua.LString(text))
		return 1
	}))

	table.RawSetString("fingerprint", L.NewFunction(func(L *lua.LState) int {
		if !r.indexRequireGrant(L, "index.workspace.fingerprint") {
			return 0
		}
		paths, err := luaIndexStringList(L.Get(1))
		if err != nil {
			L.RaiseError("index.workspace.fingerprint: paths %v", err)
			return 0
		}
		if r.opts.Capabilities.IndexFingerprint == nil {
			L.RaiseError("index.workspace.fingerprint: unavailable")
			return 0
		}
		ctx, cancel := r.indexAPITimeout(L)
		defer cancel()
		prints, err := r.opts.Capabilities.IndexFingerprint(ctx, paths)
		if err != nil {
			L.RaiseError("index.workspace.fingerprint: %v", err)
			return 0
		}
		list := L.NewTable()
		for index, print := range prints {
			row := luaIndexFileTable(L, IndexFileInfo{Path: print.Path, Size: print.Size, ModTime: print.ModTime})
			row.RawSetString("sha256", lua.LString(print.SHA256))
			list.RawSetInt(index+1, row)
		}
		out := L.NewTable()
		out.RawSetString("files", list)
		L.Push(out)
		return 1
	}))

	return table
}

// indexDBLuaTable builds the private index database API table.
func (r *LuaRuntime) indexDBLuaTable() *lua.LTable {
	L := r.L
	table := L.NewTable()

	table.RawSetString("open", L.NewFunction(func(L *lua.LState) int {
		if !r.indexRequireGrant(L, "index.db.open") {
			return 0
		}
		if r.indexID == "" {
			L.RaiseError("index.db.open: index provider is not registered")
			return 0
		}
		if r.indexDBTable != nil {
			L.Push(r.indexDBTable)
			return 1
		}
		if r.opts.Capabilities.IndexDBOpen == nil {
			L.RaiseError("index.db.open: unavailable")
			return 0
		}
		ctx, cancel := r.indexAPITimeout(L)
		defer cancel()
		handle, err := r.opts.Capabilities.IndexDBOpen(ctx, r.indexID)
		if err != nil {
			L.RaiseError("index.db.open: %v", err)
			return 0
		}
		if handle == nil {
			L.RaiseError("index.db.open: unavailable")
			return 0
		}
		wrapped := r.luaDBHandleTableWithTimeout(handle, "index", true, r.indexAPITimeout)
		r.indexDBHandle = handle
		r.indexDBTable = wrapped
		L.Push(wrapped)
		return 1
	}))

	table.RawSetString("size", L.NewFunction(func(L *lua.LState) int {
		if !r.indexRequireGrant(L, "index.db.size") {
			return 0
		}
		if r.indexID == "" {
			L.RaiseError("index.db.size: index provider is not registered")
			return 0
		}
		if r.opts.Capabilities.IndexDBBytes == nil {
			L.RaiseError("index.db.size: unavailable")
			return 0
		}
		ctx, cancel := r.indexAPITimeout(L)
		defer cancel()
		total, err := r.opts.Capabilities.IndexDBBytes(ctx, r.indexID)
		if err != nil {
			L.RaiseError("index.db.size: %v", err)
			return 0
		}
		L.Push(luaDBIntValue(total))
		return 1
	}))

	return table
}

// closeIndexDB closes the cached private index database handle, if any.
func (r *LuaRuntime) closeIndexDB() {
	if r.indexDBHandle != nil {
		_ = r.indexDBHandle.Close()
	}
	r.indexDBHandle = nil
	r.indexDBTable = nil
}

// EOF: "index_api.go"
