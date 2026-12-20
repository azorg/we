// File: "lua.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// LuaOptions configures the in-process Lua runtime limits.
type LuaOptions struct {
	// Timeout limits each initialization/invoke/event call (default 5s).
	Timeout time.Duration

	// MaxScriptBytes limits the entry script size (default 1 MiB).
	MaxScriptBytes int

	// MaxResultBytes limits the JSON result value returned by invoke/register (default 1 MiB).
	MaxResultBytes int

	// MaxLogs caps retained log lines (default 200).
	MaxLogs int

	// WorkDir is the workspace root used by capability APIs (fs/exec).
	WorkDir string

	// UI receives optional TUI/CLI UI API calls from the extension.
	UI UI
}

// UI is the optional UI capability contract exposed to extensions.
type UI interface {
	Notify(text string)
	SetStatus(text string)
	SetWidget(position, text string)
	SetHeader(text string)
	SetFooter(text string)
	SetWorkingMessage(text string)
	SetWorkingIndicator(text string)
	SetHiddenThinkingLabel(text string)
	Select(ctx context.Context, title string, options []string) (string, error)
	Confirm(ctx context.Context, title string) (bool, error)
	Input(ctx context.Context, title, defaultValue string) (string, error)
}

// LuaRuntime is an in-process gopher-lua extension runtime with a restricted,
// deny-by-default environment (no os/io/package/dofile/loadfile).
type LuaRuntime struct {
	dir  string
	opts LuaOptions
	man  Manifest
	mu   sync.Mutex
	L    *lua.LState
	logs []string
}

// StartLua launches a Lua extension from its manifest entry.
func StartLua(dir string, m Manifest, opts LuaOptions) (*LuaRuntime, error) {
	if ds := Validate(m); len(ds) > 0 {
		return nil, fmt.Errorf("ext: invalid manifest: %s: %s", ds[0].Field, ds[0].Message)
	}
	if strings.ToLower(strings.TrimSpace(m.Runtime)) != "lua" {
		return nil, fmt.Errorf("ext: manifest runtime %q is not lua", m.Runtime)
	}
	if strings.TrimSpace(m.Entry) == "" {
		return nil, errors.New("ext: runtime entry is required")
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxScriptBytes <= 0 {
		opts.MaxScriptBytes = DefaultMaxScriptBytes
	}
	if opts.MaxResultBytes <= 0 {
		opts.MaxResultBytes = DefaultMaxResultBytes
	}
	if opts.MaxLogs <= 0 {
		opts.MaxLogs = DefaultMaxLogs
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	entry := filepath.Join(absDir, filepath.FromSlash(m.Entry))
	rel, err := filepath.Rel(absDir, entry)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, fmt.Errorf("ext: lua entry escapes extension directory: %s", m.Entry)
	}
	info, err := os.Stat(entry)
	if err != nil || info.IsDir() {
		return nil, fmt.Errorf("ext: entry not found: %s", m.Entry)
	}
	if info.Size() > int64(opts.MaxScriptBytes) {
		return nil, fmt.Errorf("ext: lua entry exceeds %d bytes", opts.MaxScriptBytes)
	}
	r := &LuaRuntime{dir: absDir, opts: opts, man: m}
	if err := r.init(context.Background()); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *LuaRuntime) init(ctx context.Context) error {
	L := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: luaCallStackSize, RegistrySize: luaRegistrySize, RegistryMaxSize: luaRegistryMaxSize, RegistryGrowStep: luaRegistryGrowStep})
	// Open only safe standard libraries; no os/io/debug/package.
	for _, lib := range []struct {
		name string
		fn   lua.LGFunction
	}{
		{"base", lua.OpenBase},
		{"table", lua.OpenTable},
		{"string", lua.OpenString},
		{"math", lua.OpenMath},
		{"coroutine", lua.OpenCoroutine},
	} {
		L.Push(L.NewFunction(lib.fn))
		L.Push(lua.LString(lib.name))
		L.Call(1, 0)
	}
	// Remove base functions that touch the filesystem/loader/module system.
	for _, name := range []string{"dofile", "loadfile", "load", "loadstring", "require", "module", "collectgarbage", "newproxy"} {
		L.SetGlobal(name, lua.LNil)
	}
	r.L = L
	r.installAPI()
	data, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(r.man.Entry)))
	if err != nil {
		L.Close()
		return fmt.Errorf("ext: read lua entry: %w", err)
	}
	if err := r.runProtected(ctx, string(data), "init"); err != nil {
		L.Close()
		return err
	}
	return nil
}

func (r *LuaRuntime) installAPI() {
	L := r.L
	logFn := func(L *lua.LState) int {
		var parts []string
		for i := 1; i <= L.GetTop(); i++ {
			parts = append(parts, lua.LVAsString(L.Get(i)))
		}
		line := strings.Join(parts, " ")
		if len(r.logs) < r.opts.MaxLogs {
			r.logs = append(r.logs, line)
		}
		return 0
	}
	jsonTable := L.NewTable()
	setLuaFields(jsonTable, map[string]lua.LValue{
		"encode": L.NewFunction(func(L *lua.LState) int {
			if L.GetTop() < 1 {
				L.Push(lua.LString("null"))
				return 1
			}
			data, err := json.Marshal(luaToGo(L.Get(1), 0))
			if err != nil {
				L.RaiseError("json.encode: %v", err)
				return 0
			}
			L.Push(lua.LString(string(data)))
			return 1
		}),
		"decode": L.NewFunction(func(L *lua.LState) int {
			if L.GetTop() < 1 {
				L.Push(lua.LNil)
				return 1
			}
			var v any
			if err := json.Unmarshal([]byte(L.CheckString(1)), &v); err != nil {
				L.RaiseError("json.decode: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
	})
	weTable := L.NewTable()
	setLuaFields(weTable, map[string]lua.LValue{
		"log":  L.NewFunction(logFn),
		"json": jsonTable,
		"permission": L.NewFunction(func(L *lua.LState) int {
			name := L.CheckString(1)
			L.Push(lua.LBool(permissionGranted(r.man.Permissions, name)))
			return 1
		}),
		"secrets": L.NewTable(),
		"fs":      L.NewTable(),
		"exec":    L.NewTable(),
		"ui":      L.NewTable(),
	})
	secretsTable := weTable.RawGetString("secrets").(*lua.LTable)
	setLuaFields(secretsTable, map[string]lua.LValue{
		"get": L.NewFunction(func(L *lua.LState) int {
			name := strings.TrimSpace(L.CheckString(1))
			if name == "" || !permissionAllowsName(r.man.Permissions, "secrets", name) {
				L.RaiseError("permission denied: secrets.get(%s)", name)
				return 0
			}
			L.Push(lua.LString(os.Getenv(name)))
			return 1
		}),
	})
	fsTable := weTable.RawGetString("fs").(*lua.LTable)
	setLuaFields(fsTable, map[string]lua.LValue{
		"read": L.NewFunction(func(L *lua.LState) int {
			path, err := r.luaFSPath(L.CheckString(1), false)
			if err != nil {
				L.RaiseError("fs.read: %v", err)
				return 0
			}
			data, err := os.ReadFile(path)
			if err != nil {
				L.RaiseError("fs.read: %v", err)
				return 0
			}
			if len(data) > r.opts.MaxResultBytes {
				L.RaiseError("fs.read: file exceeds %d bytes", r.opts.MaxResultBytes)
				return 0
			}
			L.Push(lua.LString(string(data)))
			return 1
		}),
		"write": L.NewFunction(func(L *lua.LState) int {
			path, err := r.luaFSPath(L.CheckString(1), true)
			if err != nil {
				L.RaiseError("fs.write: %v", err)
				return 0
			}
			data := L.CheckString(2)
			if len(data) > r.opts.MaxResultBytes {
				L.RaiseError("fs.write: content exceeds %d bytes", r.opts.MaxResultBytes)
				return 0
			}
			if err := os.MkdirAll(filepath.Dir(path), extensionDirPerm); err != nil {
				L.RaiseError("fs.write: %v", err)
				return 0
			}
			if err := os.WriteFile(path, []byte(data), extensionFilePerm); err != nil {
				L.RaiseError("fs.write: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
		"list": L.NewFunction(func(L *lua.LState) int {
			path, err := r.luaFSPath(L.CheckString(1), false)
			if err != nil {
				L.RaiseError("fs.list: %v", err)
				return 0
			}
			entries, err := os.ReadDir(path)
			if err != nil {
				L.RaiseError("fs.list: %v", err)
				return 0
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			L.Push(goToLua(L, names, 0))
			return 1
		}),
	})
	execTable := weTable.RawGetString("exec").(*lua.LTable)
	setLuaFields(execTable, map[string]lua.LValue{
		"run": L.NewFunction(func(L *lua.LState) int {
			cmdName := strings.TrimSpace(L.CheckString(1))
			if cmdName == "" || !permissionAllowsName(r.man.Permissions, "exec", cmdName) {
				L.RaiseError("permission denied: exec.run(%s)", cmdName)
				return 0
			}
			var args []string
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				if v, ok := luaToGo(L.Get(2), 0).([]any); ok {
					for _, a := range v {
						args = append(args, fmt.Sprint(a))
					}
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), r.opts.Timeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, cmdName, args...)
			cmd.Dir = r.workDir()
			path := os.Getenv("PATH")
			if path == "" {
				path = "/usr/local/bin:/usr/bin:/bin"
			}
			cmd.Env = []string{"PATH=" + path, "HOME=/tmp", "TMPDIR=/tmp", "LANG=C.UTF-8"}
			out, err := cmd.CombinedOutput()
			if len(out) > r.opts.MaxResultBytes {
				out = out[:r.opts.MaxResultBytes]
			}
			if err != nil {
				L.RaiseError("exec.run: %v: %s", err, strings.TrimSpace(string(out)))
				return 0
			}
			L.Push(lua.LString(string(out)))
			return 1
		}),
	})
	uiTable := weTable.RawGetString("ui").(*lua.LTable)
	uiCall := func(L *lua.LState, fn func(UI)) int {
		if r.opts.UI == nil {
			L.RaiseError("ui unavailable")
			return 0
		}
		fn(r.opts.UI)
		return 0
	}
	setLuaFields(uiTable, map[string]lua.LValue{
		"notify": L.NewFunction(func(L *lua.LState) int {
			text := L.CheckString(1)
			return uiCall(L, func(ui UI) { ui.Notify(text) })
		}),
		"setStatus": L.NewFunction(func(L *lua.LState) int {
			text := L.CheckString(1)
			return uiCall(L, func(ui UI) { ui.SetStatus(text) })
		}),
		"setWidget": L.NewFunction(func(L *lua.LState) int {
			pos, text := L.CheckString(1), L.CheckString(2)
			return uiCall(L, func(ui UI) { ui.SetWidget(pos, text) })
		}),
		"setHeader": L.NewFunction(func(L *lua.LState) int {
			text := L.CheckString(1)
			return uiCall(L, func(ui UI) { ui.SetHeader(text) })
		}),
		"setFooter": L.NewFunction(func(L *lua.LState) int {
			text := L.CheckString(1)
			return uiCall(L, func(ui UI) { ui.SetFooter(text) })
		}),
		"setWorkingMessage": L.NewFunction(func(L *lua.LState) int {
			text := L.CheckString(1)
			return uiCall(L, func(ui UI) { ui.SetWorkingMessage(text) })
		}),
		"setWorkingIndicator": L.NewFunction(func(L *lua.LState) int {
			text := L.CheckString(1)
			return uiCall(L, func(ui UI) { ui.SetWorkingIndicator(text) })
		}),
		"setHiddenThinkingLabel": L.NewFunction(func(L *lua.LState) int {
			text := L.CheckString(1)
			return uiCall(L, func(ui UI) { ui.SetHiddenThinkingLabel(text) })
		}),
		"select": L.NewFunction(func(L *lua.LState) int {
			if r.opts.UI == nil {
				L.RaiseError("ui unavailable")
				return 0
			}
			title := L.CheckString(1)
			var options []string
			if L.GetTop() >= 2 {
				if arr, ok := luaToGo(L.Get(2), 0).([]any); ok {
					for _, v := range arr {
						options = append(options, fmt.Sprint(v))
					}
				}
			}
			out, err := r.opts.UI.Select(context.Background(), title, options)
			if err != nil {
				L.RaiseError("ui.select: %v", err)
				return 0
			}
			L.Push(lua.LString(out))
			return 1
		}),
		"confirm": L.NewFunction(func(L *lua.LState) int {
			if r.opts.UI == nil {
				L.RaiseError("ui unavailable")
				return 0
			}
			ok, err := r.opts.UI.Confirm(context.Background(), L.CheckString(1))
			if err != nil {
				L.RaiseError("ui.confirm: %v", err)
				return 0
			}
			L.Push(lua.LBool(ok))
			return 1
		}),
		"input": L.NewFunction(func(L *lua.LState) int {
			if r.opts.UI == nil {
				L.RaiseError("ui unavailable")
				return 0
			}
			title := L.CheckString(1)
			def := ""
			if L.GetTop() >= 2 {
				def = L.OptString(2, "")
			}
			out, err := r.opts.UI.Input(context.Background(), title, def)
			if err != nil {
				L.RaiseError("ui.input: %v", err)
				return 0
			}
			L.Push(lua.LString(out))
			return 1
		}),
		"editor": L.NewFunction(func(L *lua.LState) int {
			if r.opts.UI == nil {
				L.RaiseError("ui unavailable")
				return 0
			}
			title := L.CheckString(1)
			def := ""
			if L.GetTop() >= 2 {
				def = L.OptString(2, "")
			}
			out, err := r.opts.UI.Input(context.Background(), title, def)
			if err != nil {
				L.RaiseError("ui.editor: %v", err)
				return 0
			}
			L.Push(lua.LString(out))
			return 1
		}),
	})
	ctxTable := L.NewTable()
	ctxTable.RawSetString("timeout_ms", lua.LNumber(r.opts.Timeout.Milliseconds()))
	L.SetGlobal("json", jsonTable)
	L.SetGlobal("log", L.NewFunction(logFn))
	L.SetGlobal("print", L.NewFunction(logFn))
	L.SetGlobal("we", weTable)
	L.SetGlobal("ctx", ctxTable)
}

func setLuaFields(t *lua.LTable, fields map[string]lua.LValue) {
	for k, v := range fields {
		t.RawSetString(k, v)
	}
}

func permissionAllowsName(perms map[string]any, kind, name string) bool {
	v, ok := perms[kind]
	if !ok || v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.TrimSpace(x) == name
	case []any:
		for _, item := range x {
			if strings.TrimSpace(fmt.Sprint(item)) == name {
				return true
			}
		}
	case []string:
		for _, item := range x {
			if strings.TrimSpace(item) == name {
				return true
			}
		}
	}
	return false
}

func (r *LuaRuntime) workDir() string {
	if strings.TrimSpace(r.opts.WorkDir) != "" {
		return r.opts.WorkDir
	}
	return r.dir
}

func (r *LuaRuntime) luaFSPath(raw string, write bool) (string, error) {
	base, err := filepath.Abs(r.workDir())
	if err != nil {
		base = r.workDir()
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("path is required")
	}
	cand := raw
	if !filepath.IsAbs(cand) {
		cand = filepath.Join(base, cand)
	}
	cand = filepath.Clean(cand)
	kind := "read"
	if write {
		kind = "write"
	}
	if !permissionPathAllowed(r.man.Permissions, kind, base, cand) {
		return "", fmt.Errorf("permission denied: %s %s", kind, raw)
	}
	return cand, nil
}

func permissionPathAllowed(perms map[string]any, kind, base, cand string) bool {
	v, ok := perms["fs"]
	if !ok || v == nil {
		return false
	}
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	list := m[kind]
	var roots []string
	switch x := list.(type) {
	case string:
		roots = []string{x}
	case []any:
		for _, item := range x {
			roots = append(roots, fmt.Sprint(item))
		}
	case []string:
		roots = append(roots, x...)
	}
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		absRoot := root
		if !filepath.IsAbs(absRoot) {
			absRoot = filepath.Join(base, absRoot)
		}
		absRoot = filepath.Clean(absRoot)
		if cand == absRoot || strings.HasPrefix(cand, absRoot+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func permissionGranted(perms map[string]any, name string) bool {
	v, ok := perms[name]
	if !ok {
		return false
	}
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return strings.TrimSpace(x) != ""
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

func luaToGo(v lua.LValue, depth int) any {
	if depth > maxLuaDepth {
		return nil
	}
	switch x := v.(type) {
	case *lua.LNilType:
		return nil
	case lua.LBool:
		return bool(x)
	case lua.LNumber:
		return float64(x)
	case lua.LString:
		return string(x)
	case *lua.LTable:
		n := x.Len()
		if n == 0 {
			empty := true
			x.ForEach(func(_, _ lua.LValue) { empty = false })
			if empty {
				return []any{}
			}
		}
		array := n > 0
		count := 0
		x.ForEach(func(k, _ lua.LValue) {
			count++
			if kn, ok := k.(lua.LNumber); !ok {
				array = false
			} else if float64(kn) != float64(int(kn)) || int(kn) < 1 || int(kn) > n {
				array = false
			}
		})
		if array && count == n {
			out := make([]any, 0, n)
			for i := 1; i <= n; i++ {
				out = append(out, luaToGo(x.RawGetInt(i), depth+1))
			}
			return out
		}
		out := map[string]any{}
		x.ForEach(func(k, v lua.LValue) {
			out[lua.LVAsString(k)] = luaToGo(v, depth+1)
		})
		return out
	default:
		return lua.LVAsString(v)
	}
}

func goToLua(L *lua.LState, v any, depth int) lua.LValue {
	if depth > maxLuaDepth || v == nil {
		return lua.LNil
	}
	switch x := v.(type) {
	case bool:
		return lua.LBool(x)
	case float64:
		return lua.LNumber(x)
	case float32:
		return lua.LNumber(x)
	case int:
		return lua.LNumber(x)
	case int64:
		return lua.LNumber(x)
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return lua.LNumber(f)
		}
		return lua.LString(string(x))
	case string:
		return lua.LString(x)
	case []any:
		t := L.NewTable()
		for i, item := range x {
			t.RawSetInt(i+1, goToLua(L, item, depth+1))
		}
		return t
	case map[string]any:
		t := L.NewTable()
		for k, val := range x {
			t.RawSetString(k, goToLua(L, val, depth+1))
		}
		return t
	default:
		data, err := json.Marshal(x)
		if err != nil {
			return lua.LString(fmt.Sprint(x))
		}
		var generic any
		if json.Unmarshal(data, &generic) != nil {
			return lua.LString(string(data))
		}
		return goToLua(L, generic, depth+1)
	}
}

func (r *LuaRuntime) runProtected(ctx context.Context, source, label string) error {
	if r.L == nil {
		return errors.New("lua: runtime closed")
	}
	rctx, cancel := context.WithTimeout(ctx, r.opts.Timeout)
	defer cancel()
	r.L.SetContext(rctx)
	defer r.L.RemoveContext()
	fn, err := r.L.LoadString(source)
	if err != nil {
		return fmt.Errorf("lua: %s: %w", label, err)
	}
	r.L.SetTop(0)
	r.L.Push(fn)
	if err := r.L.PCall(0, 0, nil); err != nil {
		return fmt.Errorf("lua: %s: %w", label, err)
	}
	return nil
}

func (r *LuaRuntime) callGlobal(ctx context.Context, name string, args []lua.LValue, nret int) (lua.LValue, error) {
	rctx, cancel := context.WithTimeout(ctx, r.opts.Timeout)
	defer cancel()
	r.L.SetContext(rctx)
	defer r.L.RemoveContext()
	fn := r.L.GetGlobal(name)
	if fn == lua.LNil {
		return lua.LNil, fmt.Errorf("lua: function %q not defined", name)
	}
	r.L.SetTop(0)
	r.L.Push(fn)
	for _, a := range args {
		r.L.Push(a)
	}
	if err := r.L.PCall(len(args), nret, nil); err != nil {
		r.L.SetTop(0)
		return lua.LNil, fmt.Errorf("lua: %s: %w", name, err)
	}
	var result lua.LValue = lua.LNil
	if nret > 0 {
		result = r.L.Get(-1)
	}
	r.L.SetTop(0)
	return result, nil
}

func (r *LuaRuntime) marshalResult(v lua.LValue) (json.RawMessage, error) {
	data, err := json.Marshal(luaToGo(v, 0))
	if err != nil {
		return nil, fmt.Errorf("lua: encode result: %w", err)
	}
	if len(data) > r.opts.MaxResultBytes {
		return nil, fmt.Errorf("lua: result exceeds %d bytes", r.opts.MaxResultBytes)
	}
	return json.RawMessage(data), nil
}

// Register calls the script's register() function if present.
func (r *LuaRuntime) Register(ctx context.Context) (Registration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.L == nil {
		return Registration{}, errors.New("lua: runtime closed")
	}
	if r.L.GetGlobal("register") == lua.LNil {
		return Registration{}, nil
	}
	v, err := r.callGlobal(ctx, "register", nil, 1)
	if err != nil {
		return Registration{}, err
	}
	data, err := r.marshalResult(v)
	if err != nil {
		return Registration{}, err
	}
	var reg Registration
	if err := json.Unmarshal(data, &reg); err != nil {
		return Registration{}, fmt.Errorf("lua: register result: %w", err)
	}
	return reg, nil
}

// Invoke calls invoke(name, arguments) and returns its JSON-encoded result.
func (r *LuaRuntime) Invoke(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("lua: invoke name is required")
	}
	if args == nil {
		args = map[string]any{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.L == nil {
		return nil, errors.New("lua: runtime closed")
	}
	v, err := r.callGlobal(ctx, "invoke", []lua.LValue{lua.LString(name), goToLua(r.L, args, 0)}, 1)
	if err != nil {
		return nil, err
	}
	return r.marshalResult(v)
}

// Event calls event(name, payload) if present.
func (r *LuaRuntime) Event(ctx context.Context, name string, payload any) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("lua: event name is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.L == nil {
		return errors.New("lua: runtime closed")
	}
	if r.L.GetGlobal("event") == lua.LNil {
		return nil
	}
	_, err := r.callGlobal(ctx, "event", []lua.LValue{lua.LString(name), goToLua(r.L, payload, 0)}, 0)
	return err
}

// Reload re-initializes the Lua state and re-runs the entry script.
func (r *LuaRuntime) Reload(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.L != nil {
		r.L.Close()
		r.L = nil
	}
	return r.init(ctx)
}

// Logs returns retained extension log lines.
func (r *LuaRuntime) Logs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.logs...)
}

// Shutdown calls shutdown() if present and closes the Lua state.
func (r *LuaRuntime) Shutdown(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.L == nil {
		return nil
	}
	var callErr error
	if r.L.GetGlobal("shutdown") != lua.LNil {
		_, callErr = r.callGlobal(ctx, "shutdown", nil, 0)
	}
	r.L.Close()
	r.L = nil
	return callErr
}

// Close closes the runtime without invoking shutdown().
func (r *LuaRuntime) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.L != nil {
		r.L.Close()
		r.L = nil
	}
}

// EOF: "lua.go"
