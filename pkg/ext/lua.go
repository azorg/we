// File: "lua.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"

	"github.com/azorg/we/internal/luaload"
)

// LuaOptions configures the in-process Lua runtime limits.
type LuaOptions struct {
	// Timeout limits each initialization/invoke/event call (default 5s).
	Timeout time.Duration

	// MaxScriptBytes limits the entry script size (default 1 MiB).
	MaxScriptBytes int

	// MaxModuleBytes limits one required module file (default 1 MiB).
	MaxModuleBytes int

	// MaxTotalBytes limits the sum of all required modules per runtime
	// (default 4 MiB).
	MaxTotalBytes int

	// MaxModules limits the number of required modules (default 64).
	MaxModules int

	// MaxModuleDepth limits nested require calls (default 8).
	MaxModuleDepth int

	// MaxResultBytes limits the JSON result value returned by invoke/register (default 1 MiB).
	MaxResultBytes int

	// MaxLogs caps retained log lines (default 200).
	MaxLogs int

	// WorkDir is the workspace root used by capability APIs (fs/exec).
	WorkDir string

	// SettingsDir is set only for verified user installations; empty means temporary.
	SettingsDir string

	// UI receives optional TUI/CLI UI API calls from the extension.
	UI UI

	// TimerHost is the explicit authority for deferred session callbacks.
	// Nil disables timers and session tasks even when the manifest opts in.
	TimerHost *LuaTimerHost

	// TaskGrant checks the explicit session-tasks rule independently of timers.
	// It must tolerate concurrent calls and must not access the Lua VM.
	TaskGrant func(workspace string) string

	// TimerGrant returns the current explicit grant identity for the captured
	// workspace, or empty on denial. It must be safe for concurrent calls.
	TimerGrant func(workspace string) string

	// TimerFrontendOwned blocks direct calls into unsynchronized UI-thread state
	// from the deferred worker. It does not affect ordinary Lua invocations.
	TimerFrontendOwned bool

	// EditorGrant rechecks an explicit editor-read/write/submit grant for the
	// captured installation and workspace. Nil disables asynchronous editor
	// delivery; an empty result denies the permission.
	EditorGrant func(permission string) string

	// IndexGrant rechecks the explicit index capability grant for the captured
	// installation and workspace. Nil or false denies workspace and private
	// database access.
	IndexGrant func() bool

	// IndexTimeout bounds one index provider operation (build, query or
	// status). Zero or negative values select DefaultIndexTimeout.
	IndexTimeout time.Duration

	// Capabilities provides host callbacks for config/net/model/agent/
	// session/storage/events capability APIs. Missing callbacks fail closed
	// with a structured "unavailable" error.
	Capabilities LuaCapabilities
}

// LuaCapabilities is the host-side capability contract exposed to Lua
// extensions (SPEC-D 5.2). All calls are checked against manifest permissions
// by the Lua runtime before the callback is invoked.
type LuaCapabilities struct {
	// ConfigGet reads one schema key (for example "theme" or "config:theme").
	ConfigGet func(key string) (any, error)

	// ConfigSet writes one schema key within the allowed configuration schema.
	ConfigSet func(key string, value any) error

	// ConfigSchema returns the allowed configuration schema description.
	ConfigSchema func() (any, error)

	// NetRequest performs one HTTP request to a domain allowed by permissions.net.
	// Task-enabled hosts must support concurrent calls and stop on cancellation.
	NetRequest func(ctx context.Context, method, url string, opts map[string]any) (any, error)

	// NetRequestUnlisted asks the host to confirm a host not listed in
	// permissions.net when permissions.net-ask is enabled.
	NetRequestUnlisted func(ctx context.Context, method, url string, opts map[string]any) (any, error)

	// ModelComplete runs one LLM completion when permissions.model is granted.
	// Task-enabled hosts must support concurrent calls and stop on cancellation.
	ModelComplete func(ctx context.Context, messages []any, opts map[string]any) (any, error)

	// ModelStream emits only display text, never reasoning, and returns the
	// same final shape as ModelComplete. Do not call emit after returning.
	ModelStream func(context.Context, []any, map[string]any, func(string)) (any, error)

	// ModelList returns configured model metadata (non-secret fields).
	ModelList func() (any, error)

	// ModelCurrent returns the active model reference.
	ModelCurrent func() (string, error)

	// ModelSelect switches the active model in the interactive host.
	ModelSelect func(ref string) error

	// DBOpen opens one isolated SQLite database when permissions.db is granted.
	DBOpen func(ctx context.Context, name string) (DBHandle, error)

	// DBList returns sorted names of the extension SQLite databases.
	DBList func(ctx context.Context) ([]string, error)

	// IndexScan lists allowed workspace files through the restricted broker.
	IndexScan func(ctx context.Context, extensions []string, limit int) ([]IndexFileInfo, bool, error)

	// IndexRead reads one allowed regular workspace file as text.
	IndexRead func(ctx context.Context, path string) (string, error)

	// IndexFingerprint returns content digests for allowed workspace files.
	IndexFingerprint func(ctx context.Context, paths []string) ([]IndexFingerprint, error)

	// IndexDBOpen opens the private per-provider index database for the root.
	IndexDBOpen func(ctx context.Context, providerID string) (DBHandle, error)

	// IndexDBBytes returns the private index storage size in bytes for the root.
	IndexDBBytes func(ctx context.Context, providerID string) (int64, error)

	// AgentSpawn starts a subagent when permissions.agent allows the role.
	AgentSpawn func(ctx context.Context, role, prompt string, opts map[string]any) (any, error)

	// SessionMessages returns the current session messages read-only.
	SessionMessages func() (any, error)

	// SessionStateGet/Set/Delete/List access branch-aware session state.
	SessionStateGet    func(key string) (any, bool, error)
	SessionStateSet    func(key string, value any) error
	SessionStateDelete func(key string) (bool, error)
	SessionStateList   func() ([]string, error)

	// Context returns the active session ID and workdir for ctx fields.
	Context func() (sessionID, workdir string)

	// WSDial dials one WebSocket URL allowed by permissions.net (or
	// permissions.net-ask via WSDialUnlisted).
	WSDial         func(ctx context.Context, rawURL string, opts map[string]any) (WSConn, error)
	WSDialUnlisted func(ctx context.Context, rawURL string, opts map[string]any) (WSConn, error)

	// OAuthPostForm posts one application/x-www-form-urlencoded OAuth request
	// and returns the parsed JSON object (or {"error": code}).
	OAuthPostForm func(ctx context.Context, endpoint string, form map[string]string) (map[string]any, error)

	// OAuthAuthorizeStart/Poll/Cancel run the non-blocking browser PKCE flow.
	OAuthAuthorizeStart  func(ctx context.Context, opts map[string]any) (map[string]any, error)
	OAuthAuthorizePoll   func(ctx context.Context, handle string) (map[string]any, error)
	OAuthAuthorizeCancel func(handle string) error

	// ProviderRegister/ProviderRemove manage dynamic providers at runtime.
	ProviderRegister func(spec map[string]any) error
	ProviderRemove   func(name string) error

	// AuthSet/AuthStatus/AuthDelete manage stored credentials without
	// returning secret values.
	AuthSet    func(provider, typ, secret string) error
	AuthStatus func(provider string) (map[string]any, error)
	AuthDelete func(provider string) error

	// StorageGet/StorageSet/StorageDelete/StorageList persist per-extension
	// storage values. List returns keys matching prefix, sorted.
	StorageGet    func(key string) (any, bool, error)
	StorageSet    func(key string, value any) error
	StorageDelete func(key string) (bool, error)
	StorageList   func(prefix string) ([]string, error)

	// Log accepts one validated structured extension log record.
	Log func(level, message string, fields map[string]any) error

	// EmitEvent emits an internal extension event.
	EmitEvent func(name string, payload any) error
}

// AsyncEditorUI is implemented by UI hosts that can queue one verified text
// for the TUI editor (submit when empty, insert at cursor otherwise) and
// report its terminal state.
type AsyncEditorUI interface {
	RequestEditorText(text string, valid func(submit bool) bool) uint64
	CancelEditorText(id uint64) bool
	EditorTextStatus(id uint64) string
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
	settings    *Settings
	dir         string
	opts        LuaOptions
	man         Manifest
	mu          luaVMLock
	L           *lua.LState
	ctxTable    *lua.LTable
	logs        []string
	httpMu      sync.Mutex
	httpServers map[*luaHTTPServer]struct{}
	wsMu        sync.Mutex
	wsClients   map[*luaWSSession]struct{}
	requestID   string
	route       string

	timerDeclared   bool
	timerCall       luaTimerCall
	timerOwner      luaTimerOwner
	timerGeneration uint64
	timerEnabled    bool
	timerClosed     bool
	timerRestricted bool
	timerWorkDir    string

	// shortcutWaiting asks the timer scheduler to defer admission while an
	// interactive shortcut is briefly waiting for the VM slot.
	shortcutWaiting atomic.Bool

	// Registrations collected through global register* helpers and storage
	// keeps per-runtime values when no host storage callbacks are configured.
	registeredTools     []map[string]any
	registeredCommands  []map[string]any
	registeredShortcuts []map[string]any
	registeredFlags     []map[string]any
	registeredProviders []map[string]any
	registeredRenderers []map[string]any
	toolHandlers        map[string]lua.LValue
	commandHandlers     map[string]lua.LValue
	commandCompletions  map[string]lua.LValue
	shortcutHandlers    map[string]lua.LValue
	editorCall          *editorCall
	flagHandlers        map[string]lua.LValue
	rendererHandlers    map[string]lua.LValue
	eventHandlers       map[string][]lua.LValue
	storage             map[string]any
	dbHandles           map[string]DBHandle
	dbTables            map[string]*lua.LTable
	indexID             string
	indexContract       int
	indexHandlers       map[string]lua.LValue
	indexDBHandle       DBHandle
	indexDBTable        *lua.LTable
}

// HasToolFilter reports explicit manifest opt-in, independent of register().
func HasToolFilter(m Manifest) bool {
	for _, v := range ManifestProvides(m, "hooks") {
		if entry, ok := v.(map[string]any); ok {
			v = entry["name"]
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == ToolFilterHook {
			return true
		}
	}
	return false
}

// FilterToolCall runs the decision function under the VM lock. An empty
// action means failure; VM diagnostics never become tool results.
func (r *LuaRuntime) FilterToolCall(ctx context.Context, id, tool, resource string) string {
	ctx, cancel := context.WithTimeout(ctx, r.opts.Timeout)
	defer cancel()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bindTimerCall()
	defer r.clearTimerCall()
	if r.L == nil || ctx.Err() != nil {
		return ""
	}
	r.updateCallContext()
	fn, ok := r.L.G.Global.RawGetString(ToolFilterHook).(*lua.LFunction)
	if !ok {
		return ""
	}
	call := r.L.NewTable()
	call.RawSetString("id", lua.LString(id))
	call.RawSetString("tool", lua.LString(tool))
	call.RawSetString("resource", lua.LString(resource))
	// The host prompts only after all VMs have released their locks.
	ui := r.opts.UI
	r.opts.UI = nil
	r.timerRestricted = true
	defer func() { r.opts.UI = ui; r.timerRestricted = false }()
	v, err := r.callFunction(ctx, fn, []lua.LValue{call}, 1)
	result, ok := v.(*lua.LTable)
	if err != nil || !ok || ctx.Err() != nil {
		return ""
	}
	key, value := result.Next(lua.LNil)
	if key != lua.LString("action") {
		return ""
	}
	if next, _ := result.Next(key); next != lua.LNil {
		return ""
	}
	switch value {
	case lua.LString("pass"), lua.LString("ask"), lua.LString("block"):
		return value.String()
	}
	return ""
}

func validAppendStages(raw any) bool {
	var stages []string
	switch v := raw.(type) {
	case []string:
		stages = v
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return false
			}
			stages = append(stages, s)
		}
	default:
		return false
	}
	for _, stage := range stages {
		switch stage {
		case "input", "context", "session_before_compact":
		default:
			return false
		}
	}
	return len(stages) > 0
}

// RequestAppend evaluates a permitted stage against an isolated metadata table.
// The host never interprets a result as a message, command or tool descriptor.
func (r *LuaRuntime) RequestAppend(ctx context.Context, stage string, data map[string]any) (string, error) {
	if !permissionAllowsName(r.man.Permissions, "request-append", stage) {
		return "", nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bindTimerCall()
	defer r.clearTimerCall()
	invalid := errors.New("lua: request_append failed")
	if r.L == nil || ctx.Err() != nil {
		return "", invalid
	}
	fn, ok := r.L.G.Global.RawGetString("request_append").(*lua.LFunction)
	if !ok {
		return "", invalid
	}
	r.updateCallContext()
	ui := r.opts.UI
	r.opts.UI = nil
	r.timerRestricted = true
	defer func() { r.opts.UI = ui; r.timerRestricted = false }()
	v, err := r.callFunction(ctx, fn, []lua.LValue{lua.LString(stage), goToLua(r.L, data, 0)}, 1)
	if err != nil || ctx.Err() != nil {
		return "", invalid
	}
	if v == lua.LNil {
		return "", nil
	}
	result, ok := v.(*lua.LTable)
	if !ok {
		return "", invalid
	}
	key, value := result.Next(lua.LNil)
	text, ok := value.(lua.LString)
	if key != lua.LString("append") || !ok || len(text) > r.opts.MaxResultBytes {
		return "", invalid
	}
	if next, _ := result.Next(key); next != lua.LNil {
		return "", invalid
	}
	return string(text), nil
}

// luaManifestTimeout accepts whole seconds from YAML or JSON. Zero means absent.
func luaManifestTimeout(m Manifest) (time.Duration, bool) {
	raw, present := m.Permissions["limits"]
	if !present {
		return 0, true
	}
	limits, ok := raw.(map[string]any)
	if !ok {
		return 0, false
	}
	value, present := limits["timeout-seconds"]
	if !present {
		return 0, true
	}
	var seconds int64
	switch n := value.(type) {
	case int:
		seconds = int64(n)
	case int64:
		seconds = n
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		seconds = int64(n)
	case float64:
		if n != math.Trunc(n) || n > float64(math.MaxInt64/int64(time.Second)) || n <= 0 {
			return 0, false
		}
		seconds = int64(n)
	default:
		return 0, false
	}
	if seconds <= 0 || seconds > math.MaxInt64/int64(time.Second) {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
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
	if limit, _ := luaManifestTimeout(m); limit > 0 {
		opts.Timeout = min(opts.Timeout, limit)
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
	settings, err := NewSettings(opts.SettingsDir, m)
	if err != nil {
		return nil, err
	}
	r := &LuaRuntime{
		settings: settings,
		dir:      absDir, opts: opts, man: m,
		toolHandlers: map[string]lua.LValue{}, commandHandlers: map[string]lua.LValue{},
		commandCompletions: map[string]lua.LValue{},
		flagHandlers:       map[string]lua.LValue{}, rendererHandlers: map[string]lua.LValue{},
		eventHandlers: map[string][]lua.LValue{}, storage: map[string]any{},
		dbHandles: map[string]DBHandle{}, dbTables: map[string]*lua.LTable{},
		indexHandlers: map[string]lua.LValue{},
		httpServers:   map[*luaHTTPServer]struct{}{},
		wsClients:     map[*luaWSSession]struct{}{},
	}
	r.timerDeclared, _ = m.Permissions[luaTimerPermission].(bool)
	if opts.TimerHost != nil && (r.timerDeclared || opts.TaskGrant != nil) {
		r.timerOwner = luaTimerOwner{opts.TimerHost, m.Name}
		r.mu.timers = opts.TimerHost.timers()
	}
	r.mu.Lock()
	err = r.init(context.Background())
	if err == nil {
		r.resumeTimers(0)
	}
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (r *LuaRuntime) init(ctx context.Context) error {
	defer func() {
		if r.L == nil {
			r.closeHTTPServers(false)
			r.closeWSClientsNow()
		}
	}()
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
	r.registeredTools = nil
	r.registeredCommands = nil
	r.registeredShortcuts = nil
	r.shortcutHandlers = nil
	r.registeredFlags = nil
	r.registeredProviders = nil
	r.registeredRenderers = nil
	r.toolHandlers = map[string]lua.LValue{}
	r.commandHandlers = map[string]lua.LValue{}
	r.commandCompletions = map[string]lua.LValue{}
	r.flagHandlers = map[string]lua.LValue{}
	r.rendererHandlers = map[string]lua.LValue{}
	r.eventHandlers = map[string][]lua.LValue{}
	for _, h := range r.dbHandles {
		_ = h.Close()
	}
	r.dbHandles = map[string]DBHandle{}
	r.dbTables = map[string]*lua.LTable{}
	r.closeIndexDB()
	r.indexID = ""
	r.indexContract = 0
	r.indexHandlers = map[string]lua.LValue{}
	r.installAPI()
	data, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(r.man.Entry)))
	if err != nil {
		L.Close()
		r.L = nil
		return fmt.Errorf("ext: read lua entry: %w", err)
	}
	if err := r.runProtected(ctx, string(data), "init"); err != nil {
		L.Close()
		r.L = nil
		return err
	}
	if _, enabled := r.man.Permissions["request-append"]; enabled {
		if _, ok := L.G.Global.RawGetString("request_append").(*lua.LFunction); !ok {
			L.Close()
			r.L = nil
			return errors.New("lua: missing request_append function")
		}
	}
	if HasToolFilter(r.man) {
		if _, ok := L.G.Global.RawGetString(ToolFilterHook).(*lua.LFunction); !ok {
			L.Close()
			r.L = nil
			return errors.New("lua: missing tool_call_before function")
		}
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
	configTable := L.NewTable()
	netTable := L.NewTable()
	httpTable := L.NewTable()
	wsTable := L.NewTable()
	providersTable := L.NewTable()
	authTable := L.NewTable()
	oauthTable := L.NewTable()
	modelTable := L.NewTable()
	agentTable := L.NewTable()
	sessionTable := L.NewTable()
	storageTable := L.NewTable()
	eventsTable := L.NewTable()
	indexTable := L.NewTable()
	weTable := L.NewTable()
	setLuaFields(weTable, map[string]lua.LValue{
		"log":  L.NewFunction(logFn),
		"json": jsonTable,
		"permission": L.NewFunction(func(L *lua.LState) int {
			name := L.CheckString(1)
			L.Push(lua.LBool(permissionGranted(r.man.Permissions, name)))
			return 1
		}),
		"secrets":   L.NewTable(),
		"fs":        L.NewTable(),
		"exec":      L.NewTable(),
		"ui":        L.NewTable(),
		"config":    configTable,
		"net":       netTable,
		"http":      httpTable,
		"ws":        wsTable,
		"providers": providersTable,
		"auth":      authTable,
		"oauth":     oauthTable,
		"model":     modelTable,
		"agent":     agentTable,
		"session":   sessionTable,
		"storage":   storageTable,
		"db":        r.dbTable(),
		"index":     indexTable,
		"settings":  r.settingsTable(),
		"logger":    r.loggerTable(),
		"events":    eventsTable,
	})

	setLuaFields(indexTable, map[string]lua.LValue{
		"register":  L.NewFunction(r.luaIndexRegister),
		"workspace": r.indexWorkspaceTable(),
		"db":        r.indexDBLuaTable(),
	})

	// Config capability API (schema-checked operations delegated to the host).
	setLuaFields(configTable, map[string]lua.LValue{
		"get": L.NewFunction(func(L *lua.LState) int {
			key := strings.TrimSpace(L.CheckString(1))
			if r.opts.Capabilities.ConfigGet == nil {
				L.RaiseError("config.get: unavailable")
				return 0
			}
			v, err := r.opts.Capabilities.ConfigGet(key)
			if err != nil {
				L.RaiseError("config.get: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
		"set": L.NewFunction(func(L *lua.LState) int {
			key := strings.TrimSpace(L.CheckString(1))
			if r.opts.Capabilities.ConfigSet == nil {
				L.RaiseError("config.set: unavailable")
				return 0
			}
			if err := r.opts.Capabilities.ConfigSet(key, luaToGo(L.Get(2), 0)); err != nil {
				L.RaiseError("config.set: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
		"schema": L.NewFunction(func(L *lua.LState) int {
			if r.opts.Capabilities.ConfigSchema == nil {
				L.RaiseError("config.schema: unavailable")
				return 0
			}
			v, err := r.opts.Capabilities.ConfigSchema()
			if err != nil {
				L.RaiseError("config.schema: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
	})

	// Net capability API: domains must be explicitly allowed by permissions.net.
	setLuaFields(netTable, map[string]lua.LValue{
		"requestAsync": L.NewFunction(r.luaHTTPTask),
		"request": L.NewFunction(func(L *lua.LState) int {
			method, rawURL, opts, err := luaNetRequest(L)
			if err != nil {
				L.RaiseError("net.request: %v", err)
				return 0
			}
			u, err := url.Parse(rawURL)
			if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
				L.RaiseError("net.request: invalid http/https URL")
				return 0
			}
			call := r.opts.Capabilities.NetRequest
			if !permissionAllowsHost(r.man.Permissions, "net", u.Hostname()) {
				if !permissionGranted(r.man.Permissions, "net-ask") || r.opts.Capabilities.NetRequestUnlisted == nil {
					L.RaiseError("permission denied: net.request(%s)", u.Hostname())
					return 0
				}
				call = r.opts.Capabilities.NetRequestUnlisted
			}
			if call == nil {
				L.RaiseError("net.request: unavailable")
				return 0
			}
			ctx, cancel := context.WithTimeout(r.L.Context(), r.opts.Timeout)
			defer cancel()
			v, err := call(ctx, method, rawURL, opts)
			if err != nil {
				L.RaiseError("net.request: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
	})

	setLuaFields(httpTable, map[string]lua.LValue{
		"serve": L.NewFunction(r.httpServe),
	})
	setLuaFields(wsTable, map[string]lua.LValue{
		"connect": L.NewFunction(r.wsConnect),
	})
	setLuaFields(providersTable, map[string]lua.LValue{
		"register": L.NewFunction(func(L *lua.LState) int {
			if !permissionGranted(r.man.Permissions, "providers") {
				L.RaiseError("permission denied: providers.register")
				return 0
			}
			tbl, ok := L.Get(1).(*lua.LTable)
			if !ok || L.Get(1) == lua.LNil {
				L.RaiseError("providers.register: spec table is required")
				return 0
			}
			if r.opts.Capabilities.ProviderRegister == nil {
				L.RaiseError("providers.register: unavailable")
				return 0
			}
			if err := r.opts.Capabilities.ProviderRegister(luaTableToMap(tbl)); err != nil {
				L.RaiseError("providers.register: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
		"remove": L.NewFunction(func(L *lua.LState) int {
			if !permissionGranted(r.man.Permissions, "providers") {
				L.RaiseError("permission denied: providers.remove")
				return 0
			}
			name := strings.TrimSpace(L.CheckString(1))
			if name == "" {
				L.RaiseError("providers.remove: name is required")
				return 0
			}
			if r.opts.Capabilities.ProviderRemove == nil {
				L.RaiseError("providers.remove: unavailable")
				return 0
			}
			if err := r.opts.Capabilities.ProviderRemove(name); err != nil {
				L.RaiseError("providers.remove: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
	})
	authProvider := func(L *lua.LState) (string, bool) {
		name := strings.TrimSpace(L.CheckString(1))
		if name == "" || len(name) > 64 || strings.ContainsAny(name, "/ \t\r\n") {
			L.RaiseError("auth: invalid provider name")
			return "", false
		}
		if !permissionAllowsName(r.man.Permissions, "auth", name) {
			L.RaiseError("permission denied: auth(%s)", name)
			return "", false
		}
		return name, true
	}
	setLuaFields(oauthTable, map[string]lua.LValue{
		"device_start":     L.NewFunction(r.oauthDeviceStartImpl),
		"token":            L.NewFunction(r.oauthTokenImpl),
		"authorize_start":  L.NewFunction(r.oauthAuthorizeStartImpl),
		"authorize_poll":   L.NewFunction(r.oauthAuthorizePollImpl),
		"authorize_cancel": L.NewFunction(r.oauthAuthorizeCancelImpl),
	})
	setLuaFields(authTable, map[string]lua.LValue{
		"set": L.NewFunction(func(L *lua.LState) int {
			provider, ok := authProvider(L)
			if !ok {
				return 0
			}
			typ := strings.ToLower(strings.TrimSpace(L.CheckString(2)))
			if typ != "oauth" && typ != "api_key" {
				L.RaiseError("auth.set: type must be oauth or api_key")
				return 0
			}
			secret := L.CheckString(3)
			if strings.TrimSpace(secret) == "" || len(secret) > 8192 {
				L.RaiseError("auth.set: invalid secret")
				return 0
			}
			for _, r := range secret {
				if r < 0x20 || r == 0x7f {
					L.RaiseError("auth.set: invalid secret")
					return 0
				}
			}
			if r.opts.Capabilities.AuthSet == nil {
				L.RaiseError("auth.set: unavailable")
				return 0
			}
			if err := r.opts.Capabilities.AuthSet(provider, typ, secret); err != nil {
				L.RaiseError("auth.set: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
		"status": L.NewFunction(func(L *lua.LState) int {
			provider, ok := authProvider(L)
			if !ok {
				return 0
			}
			if r.opts.Capabilities.AuthStatus == nil {
				L.RaiseError("auth.status: unavailable")
				return 0
			}
			v, err := r.opts.Capabilities.AuthStatus(provider)
			if err != nil {
				L.RaiseError("auth.status: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
		"delete": L.NewFunction(func(L *lua.LState) int {
			provider, ok := authProvider(L)
			if !ok {
				return 0
			}
			if r.opts.Capabilities.AuthDelete == nil {
				L.RaiseError("auth.delete: unavailable")
				return 0
			}
			if err := r.opts.Capabilities.AuthDelete(provider); err != nil {
				L.RaiseError("auth.delete: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
	})

	// Model capability API: requires the model permission.
	setLuaFields(modelTable, map[string]lua.LValue{
		"completeAsync": L.NewFunction(func(L *lua.LState) int { return r.luaModelTask(L, false) }),
		"stream":        L.NewFunction(func(L *lua.LState) int { return r.luaModelTask(L, true) }),
		"list": L.NewFunction(func(L *lua.LState) int {
			if !permissionGranted(r.man.Permissions, "model") {
				L.RaiseError("permission denied: model.list")
				return 0
			}
			if r.opts.Capabilities.ModelList == nil {
				L.RaiseError("model.list: unavailable")
				return 0
			}
			v, err := r.opts.Capabilities.ModelList()
			if err != nil {
				L.RaiseError("model.list: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
		"current": L.NewFunction(func(L *lua.LState) int {
			if !permissionGranted(r.man.Permissions, "model") {
				L.RaiseError("permission denied: model.current")
				return 0
			}
			if r.opts.Capabilities.ModelCurrent == nil {
				L.RaiseError("model.current: unavailable")
				return 0
			}
			ref, err := r.opts.Capabilities.ModelCurrent()
			if err != nil {
				L.RaiseError("model.current: %v", err)
				return 0
			}
			L.Push(lua.LString(ref))
			return 1
		}),
		"select": L.NewFunction(func(L *lua.LState) int {
			if !permissionGranted(r.man.Permissions, "model") {
				L.RaiseError("permission denied: model.select")
				return 0
			}
			ref := strings.TrimSpace(L.CheckString(1))
			if ref == "" {
				L.RaiseError("model.select: ref is required")
				return 0
			}
			if r.opts.Capabilities.ModelSelect == nil {
				L.RaiseError("model.select: unavailable")
				return 0
			}
			if err := r.opts.Capabilities.ModelSelect(ref); err != nil {
				L.RaiseError("model.select: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
		"complete": L.NewFunction(func(L *lua.LState) int {
			if !permissionGranted(r.man.Permissions, "model") {
				L.RaiseError("permission denied: model.complete")
				return 0
			}
			messages, _ := luaToGo(L.Get(1), 0).([]any)
			opts := luaTableToMap(L.Get(2))
			if r.opts.Capabilities.ModelComplete == nil {
				L.RaiseError("model.complete: unavailable")
				return 0
			}
			ctx, cancel := context.WithTimeout(r.L.Context(), r.opts.Timeout)
			defer cancel()
			v, err := r.opts.Capabilities.ModelComplete(ctx, messages, opts)
			if err != nil {
				L.RaiseError("model.complete: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
	})

	// Agent capability API: role must be allowed by permissions.agent.
	setLuaFields(agentTable, map[string]lua.LValue{
		"spawn": L.NewFunction(func(L *lua.LState) int {
			role := strings.TrimSpace(L.CheckString(1))
			prompt := L.CheckString(2)
			if !permissionAllowsName(r.man.Permissions, "agent", role) {
				if v, ok := r.man.Permissions["agent"].(bool); !ok || !v {
					L.RaiseError("permission denied: agent.spawn(%s)", role)
					return 0
				}
			}
			opts := luaTableToMap(L.Get(3))
			if r.opts.Capabilities.AgentSpawn == nil {
				L.RaiseError("agent.spawn: unavailable")
				return 0
			}
			ctx, cancel := context.WithTimeout(r.L.Context(), r.opts.Timeout)
			defer cancel()
			v, err := r.opts.Capabilities.AgentSpawn(ctx, role, prompt, opts)
			if err != nil {
				L.RaiseError("agent.spawn: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
	})

	// Session capability API: read-only access to current session messages.
	setLuaFields(sessionTable, map[string]lua.LValue{
		"submitText":        L.NewFunction(func(L *lua.LState) int { return r.editorMethod(L, "submitText") }),
		"requestEditorText": L.NewFunction(r.luaRequestEditorText),
		"editorTextStatus":  L.NewFunction(r.luaEditorTextStatus),
		"cancelEditorText":  L.NewFunction(r.luaCancelEditorText),
		"messages": L.NewFunction(func(L *lua.LState) int {
			if r.opts.Capabilities.SessionMessages == nil {
				L.Push(goToLua(L, []any{}, 0))
				return 1
			}
			v, err := r.opts.Capabilities.SessionMessages()
			if err != nil {
				L.RaiseError("session.messages: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}),
	})
	sessionState := L.NewTable()
	sessionRequire := func(L *lua.LState, method string) bool {
		if r.man.Permissions["session-state"] != true {
			L.RaiseError("permission denied: session.state.%s", method)
			return false
		}
		return true
	}
	sessionKey := func(L *lua.LState, method string) string {
		key := strings.TrimSpace(L.CheckString(1))
		if !validSessionStateKey(key) {
			L.RaiseError("session.state.%s: invalid key", method)
			return ""
		}
		return key
	}
	sessionState.RawSetString("get", L.NewFunction(func(L *lua.LState) int {
		if !sessionRequire(L, "get") {
			return 0
		}
		key := sessionKey(L, "get")
		if r.opts.Capabilities.SessionStateGet == nil {
			L.RaiseError("session.state.get: unavailable")
			return 0
		}
		v, ok, err := r.opts.Capabilities.SessionStateGet(key)
		if err != nil {
			L.RaiseError("session.state.get: %v", err)
			return 0
		}
		if !ok {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(goToLua(L, v, 0))
		return 1
	}))
	sessionState.RawSetString("set", L.NewFunction(func(L *lua.LState) int {
		if !sessionRequire(L, "set") {
			return 0
		}
		key := sessionKey(L, "set")
		if L.GetTop() < 2 {
			L.RaiseError("session.state.set: value is required")
			return 0
		}
		val := luaToGo(L.Get(2), 0)
		raw, err := json.Marshal(val)
		if err != nil || len(raw) > DefaultSessionStateValueBytes {
			L.RaiseError("session.state.set: value is too large")
			return 0
		}
		if r.opts.Capabilities.SessionStateSet == nil {
			L.RaiseError("session.state.set: unavailable")
			return 0
		}
		if err := r.opts.Capabilities.SessionStateSet(key, val); err != nil {
			L.RaiseError("session.state.set: %v", err)
			return 0
		}
		L.Push(lua.LTrue)
		return 1
	}))
	sessionState.RawSetString("delete", L.NewFunction(func(L *lua.LState) int {
		if !sessionRequire(L, "delete") {
			return 0
		}
		key := sessionKey(L, "delete")
		if r.opts.Capabilities.SessionStateDelete == nil {
			L.RaiseError("session.state.delete: unavailable")
			return 0
		}
		deleted, err := r.opts.Capabilities.SessionStateDelete(key)
		if err != nil {
			L.RaiseError("session.state.delete: %v", err)
			return 0
		}
		L.Push(lua.LBool(deleted))
		return 1
	}))
	sessionState.RawSetString("list", L.NewFunction(func(L *lua.LState) int {
		if !sessionRequire(L, "list") {
			return 0
		}
		if r.opts.Capabilities.SessionStateList == nil {
			L.RaiseError("session.state.list: unavailable")
			return 0
		}
		keys, err := r.opts.Capabilities.SessionStateList()
		if err != nil {
			L.RaiseError("session.state.list: %v", err)
			return 0
		}
		sort.Strings(keys)
		out := L.NewTable()
		for _, key := range keys {
			out.Append(lua.LString(key))
		}
		L.Push(out)
		return 1
	}))
	sessionTable.RawSetString("state", sessionState)
	r.installSessionTimers(sessionTable)

	// Storage capability API: per-extension key/value store.
	storageGet := func(key string) (any, bool, error) {
		if r.opts.Capabilities.StorageGet != nil {
			return r.opts.Capabilities.StorageGet(key)
		}
		v, ok := r.storage[key]
		return v, ok, nil
	}
	storageSet := func(key string, val any) error {
		if r.opts.Capabilities.StorageSet != nil {
			return r.opts.Capabilities.StorageSet(key, val)
		}
		r.storage[key] = val
		return nil
	}
	storageDelete := func(key string) (bool, error) {
		if r.opts.Capabilities.StorageDelete != nil {
			return r.opts.Capabilities.StorageDelete(key)
		}
		if _, ok := r.storage[key]; !ok {
			return false, nil
		}
		delete(r.storage, key)
		return true, nil
	}
	storageList := func(prefix string) ([]string, error) {
		if r.opts.Capabilities.StorageList != nil {
			return r.opts.Capabilities.StorageList(prefix)
		}
		keys := make([]string, 0, len(r.storage))
		for key := range r.storage {
			if prefix == "" || strings.HasPrefix(key, prefix) {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		return keys, nil
	}
	storageTable.RawSetString("get", L.NewFunction(func(L *lua.LState) int {
		key := strings.TrimSpace(L.CheckString(1))
		if key == "" {
			L.RaiseError("storage.get: key is required")
			return 0
		}
		v, ok, err := storageGet(key)
		if err != nil {
			L.RaiseError("storage.get: %v", err)
			return 0
		}
		if !ok {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(goToLua(L, v, 0))
		return 1
	}))
	storageTable.RawSetString("set", L.NewFunction(func(L *lua.LState) int {
		key := strings.TrimSpace(L.CheckString(1))
		if key == "" {
			L.RaiseError("storage.set: key is required")
			return 0
		}
		if err := storageSet(key, luaToGo(L.Get(2), 0)); err != nil {
			L.RaiseError("storage.set: %v", err)
			return 0
		}
		L.Push(lua.LTrue)
		return 1
	}))
	storageTable.RawSetString("delete", L.NewFunction(func(L *lua.LState) int {
		key := strings.TrimSpace(L.CheckString(1))
		if key == "" {
			L.RaiseError("storage.delete: key is required")
			return 0
		}
		deleted, err := storageDelete(key)
		if err != nil {
			L.RaiseError("storage.delete: %v", err)
			return 0
		}
		L.Push(lua.LBool(deleted))
		return 1
	}))
	storageTable.RawSetString("list", L.NewFunction(func(L *lua.LState) int {
		prefix := ""
		if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
			prefix = L.CheckString(1)
		}
		keys, err := storageList(prefix)
		if err != nil {
			L.RaiseError("storage.list: %v", err)
			return 0
		}
		out := L.NewTable()
		for _, key := range keys {
			out.Append(lua.LString(key))
		}
		L.Push(out)
		return 1
	}))
	storageTable.RawSetString("namespace", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(1))
		if !validStorageNamespace(name) {
			L.RaiseError("storage.namespace: invalid name")
			return 0
		}
		prefix := name + ":"
		ns := L.NewTable()
		keyArg := func(L *lua.LState, method string) (string, bool) {
			key := strings.TrimSpace(L.CheckString(1))
			if key == "" {
				L.RaiseError("storage.namespace.%s: key is required", method)
				return "", false
			}
			return prefix + key, true
		}
		ns.RawSetString("get", L.NewFunction(func(L *lua.LState) int {
			key, ok := keyArg(L, "get")
			if !ok {
				return 0
			}
			v, found, err := storageGet(key)
			if err != nil {
				L.RaiseError("storage.namespace.get: %v", err)
				return 0
			}
			if !found {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(goToLua(L, v, 0))
			return 1
		}))
		ns.RawSetString("set", L.NewFunction(func(L *lua.LState) int {
			key, ok := keyArg(L, "set")
			if !ok || L.GetTop() < 2 {
				L.RaiseError("storage.namespace.set: key and value are required")
				return 0
			}
			if err := storageSet(key, luaToGo(L.Get(2), 0)); err != nil {
				L.RaiseError("storage.namespace.set: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}))
		ns.RawSetString("delete", L.NewFunction(func(L *lua.LState) int {
			key, ok := keyArg(L, "delete")
			if !ok {
				return 0
			}
			deleted, err := storageDelete(key)
			if err != nil {
				L.RaiseError("storage.namespace.delete: %v", err)
				return 0
			}
			L.Push(lua.LBool(deleted))
			return 1
		}))
		ns.RawSetString("list", L.NewFunction(func(L *lua.LState) int {
			keys, err := storageList(prefix)
			if err != nil {
				L.RaiseError("storage.namespace.list: %v", err)
				return 0
			}
			out := L.NewTable()
			for _, key := range keys {
				out.Append(lua.LString(strings.TrimPrefix(key, prefix)))
			}
			L.Push(out)
			return 1
		}))
		r.fenceTimerFunctions(ns, false, false)
		L.Push(ns)
		return 1
	}))

	// Events capability API: emit internal events and register handlers.
	setLuaFields(eventsTable, map[string]lua.LValue{
		"emit": L.NewFunction(func(L *lua.LState) int {
			name := strings.TrimSpace(L.CheckString(1))
			if name == "" {
				L.RaiseError("events.emit: event name is required")
				return 0
			}
			var payload any
			if L.GetTop() >= 2 {
				payload = luaToGo(L.Get(2), 0)
			}
			if r.opts.Capabilities.EmitEvent != nil {
				if err := r.opts.Capabilities.EmitEvent(name, payload); err != nil {
					L.RaiseError("events.emit: %v", err)
					return 0
				}
			}
			L.Push(lua.LTrue)
			return 1
		}),
		"on": L.NewFunction(func(L *lua.LState) int {
			name := strings.TrimSpace(L.CheckString(1))
			fn := L.CheckFunction(2)
			if name == "" {
				L.RaiseError("events.on: event name is required")
				return 0
			}
			r.eventHandlers[name] = append(r.eventHandlers[name], fn)
			L.Push(lua.LTrue)
			return 1
		}),
	})

	// Global registration helpers (SPEC-D 5.2): registerTool/registerCommand/
	// registerShortcut/registerFlag plus on(event, handler).
	L.SetGlobal("registerTool", L.NewFunction(func(L *lua.LState) int {
		name, m, handler := r.luaNamedRegistration(L, 1, "")
		if name == "" {
			L.RaiseError("registerTool: name is required")
			return 0
		}
		if _, exists := r.toolHandlers[name]; exists {
			L.Push(lua.LFalse)
			return 1
		}
		m["name"] = name
		r.registeredTools = append(r.registeredTools, m)
		if handler != nil {
			r.toolHandlers[name] = handler
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetGlobal("registerCommand", L.NewFunction(func(L *lua.LState) int {
		completion := luaRegistrationCompletion(L, 1)
		name, m, handler := r.luaNamedRegistration(L, 1, "")
		if name == "" {
			L.RaiseError("registerCommand: name is required")
			return 0
		}
		if _, exists := r.commandHandlers[name]; exists {
			L.Push(lua.LFalse)
			return 1
		}
		m["name"] = name
		delete(m, "completion")
		if completion != nil {
			m["completion"] = true
			if r.commandCompletions == nil {
				r.commandCompletions = map[string]lua.LValue{}
			}
			r.commandCompletions[name] = completion
		}
		r.registeredCommands = append(r.registeredCommands, m)
		if handler != nil {
			r.commandHandlers[name] = handler
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetGlobal("registerShortcut", L.NewFunction(func(L *lua.LState) int {
		key := strings.TrimSpace(L.CheckString(1))
		if key == "" {
			L.RaiseError("registerShortcut: key is required")
			return 0
		}
		_, m, handler := r.luaNamedRegistration(L, 2, "")
		if handler != nil {
			if r.shortcutHandlers == nil {
				r.shortcutHandlers = make(map[string]lua.LValue)
			}
			if _, duplicate := r.shortcutHandlers[key]; duplicate {
				handler = nil
			}
			r.shortcutHandlers[key] = handler
		}
		m["key"] = key
		r.registeredShortcuts = append(r.registeredShortcuts, m)
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetGlobal("registerFlag", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(1))
		if name == "" {
			L.RaiseError("registerFlag: name is required")
			return 0
		}
		if !strings.HasPrefix(name, "--") {
			name = "--" + strings.TrimLeft(name, "-")
		}
		_, m, handler := r.luaNamedRegistration(L, 2, name)
		if m == nil {
			m = map[string]any{}
		}
		if _, exists := r.flagHandlers[name]; exists {
			L.Push(lua.LFalse)
			return 1
		}
		m["name"] = name
		r.registeredFlags = append(r.registeredFlags, m)
		if handler != nil {
			r.flagHandlers[name] = handler
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetGlobal("registerProvider", L.NewFunction(func(L *lua.LState) int {
		name, m, _ := r.luaNamedRegistration(L, 1, "")
		if name == "" {
			L.Push(lua.LFalse)
			return 1
		}
		if m == nil {
			m = map[string]any{}
		}
		if _, exists := m["name"]; exists {
			if s, ok := m["name"].(string); ok && strings.TrimSpace(s) != "" {
				name = strings.TrimSpace(s)
			}
		}
		for _, existing := range r.registeredProviders {
			if strings.TrimSpace(fmt.Sprint(existing["name"])) == name {
				L.Push(lua.LFalse)
				return 1
			}
		}
		m["name"] = name
		r.registeredProviders = append(r.registeredProviders, m)
		L.Push(lua.LTrue)
		return 1
	}))
	registerRenderer := func(kind string) *lua.LFunction {
		return L.NewFunction(func(L *lua.LState) int {
			name, m, handler := r.luaNamedRegistration(L, 1, "")
			if name == "" {
				L.RaiseError("register%sRenderer: name is required", kind)
				return 0
			}
			if m == nil {
				m = map[string]any{}
			}
			name = strings.TrimPrefix(strings.TrimSpace(name), "/")
			key := kind + ":" + name
			if _, exists := r.rendererHandlers[key]; exists {
				L.Push(lua.LFalse)
				return 1
			}
			if handler == nil && L.GetTop() >= 2 && L.Get(2).Type() == lua.LTFunction {
				handler = L.Get(2)
			}
			m["name"] = name
			m["kind"] = kind
			r.registeredRenderers = append(r.registeredRenderers, m)
			if handler != nil {
				r.rendererHandlers[key] = handler
			}
			L.Push(lua.LTrue)
			return 1
		})
	}
	L.SetGlobal("registerMessageRenderer", registerRenderer("message"))
	L.SetGlobal("registerEntryRenderer", registerRenderer("entry"))
	L.SetGlobal("registerToolRenderer", registerRenderer("tool"))
	L.SetGlobal("registerRenderer", L.NewFunction(func(L *lua.LState) int {
		kind := strings.ToLower(strings.TrimSpace(L.OptString(1, "message")))
		name, m, handler := r.luaNamedRegistration(L, 2, "")
		if name == "" {
			L.RaiseError("registerRenderer: name is required")
			return 0
		}
		if m == nil {
			m = map[string]any{}
		}
		name = strings.TrimPrefix(strings.TrimSpace(name), "/")
		key := kind + ":" + name
		if _, exists := r.rendererHandlers[key]; exists {
			L.Push(lua.LFalse)
			return 1
		}
		m["name"] = name
		m["kind"] = kind
		r.registeredRenderers = append(r.registeredRenderers, m)
		if handler != nil {
			r.rendererHandlers[key] = handler
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetGlobal("on", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(1))
		fn := L.CheckFunction(2)
		if name == "" {
			L.RaiseError("on: event name is required")
			return 0
		}
		r.eventHandlers[name] = append(r.eventHandlers[name], fn)
		L.Push(lua.LTrue)
		return 1
	}))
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
			// #nosec G304 -- Lua fs.read path is validated by luaFSPath and confined to the extension workspace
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
			// #nosec G301 -- Lua fs.write creates a workspace directory (0755)
			if err := os.MkdirAll(filepath.Dir(path), extensionDirPerm); err != nil {
				L.RaiseError("fs.write: %v", err)
				return 0
			}
			// #nosec G306 -- Lua fs.write writes a workspace file (0644)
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
	r.installExecTime(weTable)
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
		"getEditorText":    L.NewFunction(func(L *lua.LState) int { return r.editorMethod(L, "getEditorText") }),
		"insertEditorText": L.NewFunction(func(L *lua.LState) int { return r.editorMethod(L, "insertEditorText") }),
		"setEditorText":    L.NewFunction(func(L *lua.LState) int { return r.editorMethod(L, "setEditorText") }),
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
		"clearWidget": L.NewFunction(func(L *lua.LState) int {
			pos := "below"
			if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
				if s := strings.TrimSpace(L.CheckString(1)); s != "" {
					pos = s
				}
			}
			return uiCall(L, func(ui UI) { ui.SetWidget(pos, "") })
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
			out, err := r.opts.UI.Select(r.L.Context(), title, options)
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
			ok, err := r.opts.UI.Confirm(r.L.Context(), L.CheckString(1))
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
			out, err := r.opts.UI.Input(r.L.Context(), title, def)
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
			var out string
			var err error
			if eu, ok := r.opts.UI.(interface {
				Editor(context.Context, string, string) (string, error)
			}); ok {
				out, err = eu.Editor(r.L.Context(), title, def)
			} else {
				out, err = r.opts.UI.Input(r.L.Context(), title, def)
			}
			if err != nil {
				L.RaiseError("ui.editor: %v", err)
				return 0
			}
			L.Push(lua.LString(out))
			return 1
		}),
		"custom": L.NewFunction(func(L *lua.LState) int {
			if r.opts.UI == nil {
				L.RaiseError("ui unavailable")
				return 0
			}
			ou, ok := r.opts.UI.(interface {
				SetCustomOverlay(map[string]any) error
			})
			if !ok {
				L.RaiseError("ui.custom: unavailable")
				return 0
			}
			spec := map[string]any{}
			if L.GetTop() >= 2 && L.Get(1).Type() != lua.LTTable {
				spec["id"] = L.CheckString(1)
				spec = luaTableToMap(L.Get(2))
				spec["id"] = L.CheckString(1)
			} else {
				spec = luaTableToMap(L.Get(1))
			}
			if err := ou.SetCustomOverlay(spec); err != nil {
				L.RaiseError("ui.custom: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
		"removeCustom": L.NewFunction(func(L *lua.LState) int {
			if r.opts.UI == nil {
				L.RaiseError("ui unavailable")
				return 0
			}
			ou, ok := r.opts.UI.(interface {
				RemoveCustomOverlay(string)
			})
			if !ok {
				L.RaiseError("ui.removeCustom: unavailable")
				return 0
			}
			ou.RemoveCustomOverlay(strings.TrimSpace(L.CheckString(1)))
			L.Push(lua.LTrue)
			return 1
		}),
	})
	ctxTable := L.NewTable()
	ctxTable.RawSetString("timeout_ms", lua.LNumber(r.opts.Timeout.Milliseconds()))
	ctxTable.RawSetString("request_id", lua.LString(""))
	ctxTable.RawSetString("route", lua.LString(""))
	r.ctxTable = ctxTable
	r.updateCallContext()
	L.SetGlobal("json", jsonTable)
	L.SetGlobal("log", L.NewFunction(logFn))
	L.SetGlobal("print", L.NewFunction(logFn))
	L.SetGlobal("we", weTable)
	L.SetGlobal("ctx", ctxTable)
	// Sandboxed module loader for multi-file Lua extensions (REQ-EXT-075).
	L.SetGlobal("require", L.NewFunction(lua.LGFunction(luaload.New(r.dir, luaload.Options{
		MaxModuleBytes: r.opts.MaxModuleBytes,
		MaxTotalBytes:  r.opts.MaxTotalBytes,
		MaxModules:     r.opts.MaxModules,
		MaxDepth:       r.opts.MaxModuleDepth,
	}))))

	// The UI-thread model/state bridge is shared with raw and line mode, neither
	// of which can safely service a reentrant synchronous call from the worker.
	r.fenceTimerFunctions(weTable, false, false)
	weTable.ForEach(func(key, v lua.LValue) {
		table, ok := v.(*lua.LTable)
		if !ok {
			return
		}
		switch key.String() {
		case "session":
			r.fenceTimerFunctions(table, false, false)
			r.fenceTimerFunctions(sessionState, false, true)
		case "model":
			table.ForEach(func(key, value lua.LValue) {
				if fn, ok := value.(*lua.LFunction); ok && fn.IsG {
					r.fenceTimerFunction(fn, key.String() == "current" || key.String() == "select")
				}
			})
		case "events", "http":
			// These can enqueue work which would run beyond the timer's fence.
			r.fenceDeferredTimerFunctions(table)
		default:
			r.fenceTimerFunctions(table, true, false)
		}
	})
	r.fenceDeferredTimerFunction(oauthTable.RawGetString("authorize_start"))
	// Existing coroutines retain the context of their creator, not the timer's
	// deadline. Resume and wrap are unavailable in a timer invocation.
	if co, ok := L.GetGlobal("coroutine").(*lua.LTable); ok {
		r.fenceDeferredTimerFunction(co.RawGetString("resume"))
		wrap, ok := co.RawGetString("wrap").(*lua.LFunction)
		if ok && r.mu.timers != nil {
			create := wrap.GFunction
			wrap.GFunction = func(L *lua.LState) int {
				if r.isTimerCall() {
					L.RaiseError("coroutine wrap unavailable in timer callback")
					return 0
				}
				n := create(L)
				r.fenceDeferredTimerFunction(L.Get(-1))
				return n
			}
		}
	}
	for _, name := range []string{"on", "registerTool", "registerCommand", "registerShortcut", "registerFlag", "registerProvider", "registerRenderer", "registerMessageRenderer", "registerEntryRenderer", "registerToolRenderer"} {
		r.fenceDeferredTimerFunction(L.GetGlobal(name))
	}
}

func validSessionStateKey(key string) bool {
	if key == "" || len(key) > DefaultSessionStateKeyBytes {
		return false
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func validStorageNamespace(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case i > 0 && (r == '.' || r == '_' || r == '-'):
		default:
			return false
		}
	}
	return true
}

// updateCallContext refreshes ctx.session_id and ctx.workdir before a call.
func (r *LuaRuntime) updateCallContext() {
	if r.ctxTable == nil {
		return
	}
	sessionID := ""
	workdir := r.workDir()
	if r.opts.Capabilities.Context != nil {
		sid, wd := r.opts.Capabilities.Context()
		if s := strings.TrimSpace(sid); s != "" {
			sessionID = s
		}
		if s := strings.TrimSpace(wd); s != "" {
			workdir = s
		}
	}
	r.setCallContext(sessionID, workdir)
}

func (r *LuaRuntime) setCallContext(sessionID, workdir string) {
	r.ctxTable.RawSetString("session_id", lua.LString(sessionID))
	r.ctxTable.RawSetString("workdir", lua.LString(workdir))
	r.ctxTable.RawSetString("request_id", lua.LString(r.requestID))
	r.ctxTable.RawSetString("route", lua.LString(r.route))
}

func setLuaFields(t *lua.LTable, fields map[string]lua.LValue) {
	for k, v := range fields {
		t.RawSetString(k, v)
	}
}

func luaTableToMap(v lua.LValue) map[string]any {
	if v == nil || v == lua.LNil {
		return map[string]any{}
	}
	if m, ok := luaToGo(v, 0).(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func (r *LuaRuntime) luaNamedRegistration(L *lua.LState, idx int, defName string) (string, map[string]any, lua.LValue) {
	name := strings.TrimSpace(defName)
	m := map[string]any{}
	var handler lua.LValue
	var tbl *lua.LTable
	v := L.Get(idx)
	if v.Type() == lua.LTTable {
		tbl = v.(*lua.LTable)
	} else {
		name = strings.TrimSpace(L.CheckString(idx))
		if L.GetTop() >= idx+1 && L.Get(idx+1).Type() == lua.LTTable {
			tbl = L.Get(idx + 1).(*lua.LTable)
		}
	}
	if tbl != nil {
		tbl.ForEach(func(k, val lua.LValue) {
			key := strings.TrimSpace(lua.LVAsString(k))
			switch key {
			case "handler":
				if val.Type() == lua.LTFunction {
					handler = val
				}
			case "name":
				if s, ok := luaToGo(val, 0).(string); ok && strings.TrimSpace(s) != "" {
					name = strings.TrimSpace(s)
				}
			default:
				m[key] = luaToGo(val, 0)
			}
		})
	}
	return strings.TrimPrefix(strings.TrimSpace(name), "/"), m, handler
}

// captureLuaCommandCompletions extracts completion functions from commands
// returned by register() and replaces them with the boolean marker carried
// through JSON registration data.
func captureLuaCommandCompletions(v lua.LValue) map[string]lua.LValue {
	out := map[string]lua.LValue{}
	root, ok := v.(*lua.LTable)
	if !ok {
		return out
	}
	commands, ok := root.RawGetString("commands").(*lua.LTable)
	if !ok {
		return out
	}
	type update struct {
		tbl *lua.LTable
		fn  *lua.LFunction
	}
	var updates []update
	commands.ForEach(func(_, item lua.LValue) {
		tbl, ok := item.(*lua.LTable)
		if !ok {
			return
		}
		raw := tbl.RawGetString("completion")
		if raw == lua.LNil {
			return
		}
		fn, ok := raw.(*lua.LFunction)
		if !ok {
			updates = append(updates, update{tbl: tbl})
			return
		}
		updates = append(updates, update{tbl: tbl, fn: fn})
		name := strings.TrimPrefix(strings.TrimSpace(lua.LVAsString(tbl.RawGetString("name"))), "/")
		if name != "" {
			out[name] = fn
		}
	})
	for _, u := range updates {
		if u.fn == nil {
			u.tbl.RawSetString("completion", lua.LNil)
			continue
		}
		u.tbl.RawSetString("completion", lua.LTrue)
	}
	return out
}

// luaRegistrationCompletion returns the optional completion function from a
// registration table or the second argument. Other value types are ignored so
// malformed declarations do not fail the command registration.
func luaRegistrationCompletion(L *lua.LState, idx int) lua.LValue {
	var tbl *lua.LTable
	v := L.Get(idx)
	if v.Type() == lua.LTTable {
		tbl = v.(*lua.LTable)
	} else if L.GetTop() >= idx+1 && L.Get(idx+1).Type() == lua.LTTable {
		tbl = L.Get(idx + 1).(*lua.LTable)
	}
	if tbl == nil {
		return nil
	}
	if fn, ok := tbl.RawGetString("completion").(*lua.LFunction); ok {
		return fn
	}
	return nil
}

func luaNetRequest(L *lua.LState) (string, string, map[string]any, error) {
	if L.GetTop() < 1 {
		return "", "", nil, errors.New("request arguments are required")
	}
	if tbl, ok := L.Get(1).(*lua.LTable); ok {
		m := luaTableToMap(tbl)
		method := "GET"
		if raw, ok := m["method"]; ok {
			method = strings.ToUpper(strings.TrimSpace(fmt.Sprint(raw)))
		}
		rawURL := ""
		if raw, ok := m["url"]; ok && raw != nil {
			rawURL = strings.TrimSpace(fmt.Sprint(raw))
		}
		if rawURL == "" {
			return "", "", nil, errors.New("url is required")
		}
		delete(m, "url")
		delete(m, "method")
		return method, rawURL, m, nil
	}
	method := strings.ToUpper(strings.TrimSpace(L.CheckString(1)))
	if method == "" {
		method = "GET"
	}
	rawURL := strings.TrimSpace(L.CheckString(2))
	if rawURL == "" {
		return "", "", nil, errors.New("url is required")
	}
	opts := map[string]any{}
	if L.GetTop() >= 3 {
		opts = luaTableToMap(L.Get(3))
	}
	return method, rawURL, opts, nil
}

func permissionAllowsHost(perms map[string]any, kind, host string) bool {
	v, ok := perms[kind]
	if !ok || v == nil {
		return false
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return hostMatchesPattern(x, host)
	case []any:
		for _, item := range x {
			if hostMatchesPattern(fmt.Sprint(item), host) {
				return true
			}
		}
	case []string:
		for _, item := range x {
			if hostMatchesPattern(item, host) {
				return true
			}
		}
	}
	return false
}

func hostMatchesPattern(pattern, host string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}
	return host == pattern || strings.HasSuffix(host, "."+pattern)
}

func appendUniqueMaps(base []any, extra []any, key string) []any {
	seen := map[string]bool{}
	for _, raw := range base {
		if m, ok := raw.(map[string]any); ok {
			if k, _ := m[key].(string); k != "" {
				seen[k] = true
			}
		}
	}
	for _, raw := range extra {
		if m, ok := raw.(map[string]any); ok {
			if k, _ := m[key].(string); k != "" {
				if seen[k] {
					continue
				}
				seen[k] = true
			}
		}
		base = append(base, raw)
	}
	return base
}

func mapSliceToAny(in []map[string]any) []any {
	out := make([]any, 0, len(in))
	for _, m := range in {
		out = append(out, m)
	}
	return out
}

// PermissionAllowsName reports whether a manifest permission list allows name.
func PermissionAllowsName(perms map[string]any, kind, name string) bool {
	return permissionAllowsName(perms, kind, name)
}

// PermissionAllowsHost reports whether permissions.net allows host.
func PermissionAllowsHost(perms map[string]any, host string) bool {
	return permissionAllowsHost(perms, "net", host)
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
	if r.timerWorkDir != "" {
		return r.timerWorkDir
	}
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
	if b, ok := v.(bool); ok {
		return b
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
	var result = lua.LNil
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

func (r *LuaRuntime) callFunction(ctx context.Context, fn lua.LValue, args []lua.LValue, nret int) (lua.LValue, error) {
	return r.callFunctionWithTimeout(ctx, r.opts.Timeout, fn, args, nret)
}

// callFunctionWithTimeout runs one Lua function under an explicit budget derived
// from ctx; cancellation of ctx still propagates.
func (r *LuaRuntime) callFunctionWithTimeout(ctx context.Context, timeout time.Duration, fn lua.LValue, args []lua.LValue, nret int) (lua.LValue, error) {
	if fn == nil || fn == lua.LNil {
		return lua.LNil, errors.New("lua: function is nil")
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	r.L.SetContext(rctx)
	defer r.L.RemoveContext()
	r.L.SetTop(0)
	r.L.Push(fn)
	for _, a := range args {
		r.L.Push(a)
	}
	if err := r.L.PCall(len(args), nret, nil); err != nil {
		r.L.SetTop(0)
		return lua.LNil, err
	}
	var result = lua.LNil
	if nret > 0 {
		result = r.L.Get(-1)
	}
	r.L.SetTop(0)
	return result, nil
}

// Register calls the script's register() function if present and merges
// registrations collected via global register* helpers.
func (r *LuaRuntime) Register(ctx context.Context) (Registration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bindTimerCall()
	defer r.clearTimerCall()
	if r.L == nil {
		return Registration{}, errors.New("lua: runtime closed")
	}
	reg := Registration{
		Tools:     mapSliceToAny(r.registeredTools),
		Commands:  mapSliceToAny(r.registeredCommands),
		Shortcuts: mapSliceToAny(r.registeredShortcuts),
		Flags:     mapSliceToAny(r.registeredFlags),
		Providers: mapSliceToAny(r.registeredProviders),
		Renderers: mapSliceToAny(r.registeredRenderers),
	}
	if r.L.GetGlobal("register") == lua.LNil {
		return mergeManifestProvides(reg, r.man), nil
	}
	v, err := r.callGlobal(ctx, "register", nil, 1)
	if err != nil {
		return Registration{}, err
	}
	completions := captureLuaCommandCompletions(v)
	data, err := r.marshalResult(v)
	if err != nil {
		return Registration{}, err
	}
	var extra Registration
	if err := json.Unmarshal(data, &extra); err != nil {
		return Registration{}, fmt.Errorf("lua: register result: %w", err)
	}
	existingCommands := map[string]bool{}
	for _, raw := range reg.Commands {
		if m, ok := raw.(map[string]any); ok {
			if name, _ := m["name"].(string); name != "" {
				existingCommands[name] = true
			}
		}
	}
	reg.Tools = appendUniqueMaps(reg.Tools, extra.Tools, "name")
	reg.Commands = appendUniqueMaps(reg.Commands, extra.Commands, "name")
	for _, raw := range extra.Commands {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		name = strings.TrimPrefix(strings.TrimSpace(name), "/")
		if name == "" || existingCommands[name] {
			continue
		}
		existingCommands[name] = true
		if fn := completions[name]; fn != nil && r.commandCompletions[name] == nil {
			if r.commandCompletions == nil {
				r.commandCompletions = map[string]lua.LValue{}
			}
			r.commandCompletions[name] = fn
		}
	}
	reg.Shortcuts = appendUniqueMaps(reg.Shortcuts, extra.Shortcuts, "key")
	reg.Flags = appendUniqueMaps(reg.Flags, extra.Flags, "name")
	reg.Providers = appendUniqueMaps(reg.Providers, extra.Providers, "name")
	reg.Renderers = appendUniqueMaps(reg.Renderers, extra.Renderers, "name")
	reg.Hooks = append(reg.Hooks, extra.Hooks...)
	return mergeManifestProvides(reg, r.man), nil
}

// ShortcutEditor grants access only for the duration of one interactive call.
// Prepare validates the operation and returns a synchronous commit function.
type ShortcutEditor struct {
	Reserve  func() bool
	Schedule func(TaskDelivery)
	Recheck  func(context.Context, string) string
	Grant    func(permission string) string
	Read     func() string
	Prepare  func(method, text string) func()
}

type editorCall struct {
	processes map[string]bool
	rollback  func()
	ShortcutEditor
	permission, grant string
	commit            func()
}

type shortcutEditorKey struct{}

// WithShortcutEditor supplies the input owner's callbacks to a shortcut only.
func WithShortcutEditor(ctx context.Context, editor ShortcutEditor) context.Context {
	return context.WithValue(ctx, shortcutEditorKey{}, editor)
}

// validLiteralPrompt applies the literal submitText text rules.
func validLiteralPrompt(text string) bool {
	if len(text) == 0 || len(text) > 64<<10 || strings.TrimSpace(text) == "" || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if r != '\n' && unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// editorDeliveryPermission checks both manifest declarations and live grants
// needed for empty-editor submission and cursor insertion.
func (r *LuaRuntime) editorDeliveryPermission(method string, L *lua.LState) bool {
	if r.man.Permissions["editor-submit"] != true || r.man.Permissions["editor-write"] != true {
		L.RaiseError("permission denied: %s", method)
		return false
	}
	if r.opts.EditorGrant == nil || r.opts.EditorGrant("editor-submit") == "" || r.opts.EditorGrant("editor-write") == "" {
		L.RaiseError("permission denied: %s", method)
		return false
	}
	return true
}

// editorDeliveryUI returns the optional asynchronous editor delivery bridge.
func (r *LuaRuntime) editorDeliveryUI(method string, L *lua.LState) (AsyncEditorUI, bool) {
	ui, ok := r.opts.UI.(AsyncEditorUI)
	if !ok {
		L.RaiseError("%s: unavailable", method)
		return nil, false
	}
	return ui, true
}

// luaRequestEditorText queues verified text for the TUI editor: submit when
// the editor is empty, insert at the cursor when it already has a draft.
func (r *LuaRuntime) luaRequestEditorText(L *lua.LState) int {
	const method = "session.requestEditorText"
	if L.GetTop() != 1 || L.Get(1).Type() != lua.LTString {
		L.RaiseError("%s: invalid text", method)
		return 0
	}
	if !r.isTimerCall() {
		L.RaiseError("%s: timer callback required", method)
		return 0
	}
	if !r.editorDeliveryPermission(method, L) {
		return 0
	}
	text := L.CheckString(1)
	if !validLiteralPrompt(text) {
		L.RaiseError("%s: invalid text", method)
		return 0
	}
	ui, ok := r.editorDeliveryUI(method, L)
	if !ok {
		return 0
	}
	id := ui.RequestEditorText(text, func(submit bool) bool {
		permission := "editor-write"
		if submit {
			permission = "editor-submit"
		}
		return r.opts.EditorGrant != nil && r.opts.EditorGrant(permission) != ""
	})
	if id == 0 {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(lua.LNumber(id))
	return 1
}

// luaEditorTextStatus reports a delivery request's current state.
func (r *LuaRuntime) luaEditorTextStatus(L *lua.LState) int {
	const method = "session.editorTextStatus"
	if L.GetTop() != 1 || L.Get(1).Type() != lua.LTNumber {
		L.RaiseError("%s: invalid id", method)
		return 0
	}
	raw := float64(L.CheckNumber(1))
	id := uint64(raw)
	if id == 0 || float64(id) != raw || raw > 1<<53 {
		L.RaiseError("%s: invalid id", method)
		return 0
	}
	if !r.editorDeliveryPermission(method, L) {
		return 0
	}
	ui, ok := r.editorDeliveryUI(method, L)
	if !ok {
		return 0
	}
	status := ui.EditorTextStatus(id)
	if status != "pending" && status != "submitted" && status != "inserted" && status != "cancelled" && status != "failed" {
		status = "unknown"
	}
	L.Push(lua.LString(status))
	return 1
}

// luaCancelEditorText withdraws one queued editor delivery.
func (r *LuaRuntime) luaCancelEditorText(L *lua.LState) int {
	const method = "session.cancelEditorText"
	if L.GetTop() != 1 || L.Get(1).Type() != lua.LTNumber {
		L.RaiseError("%s: invalid id", method)
		return 0
	}
	raw := float64(L.CheckNumber(1))
	id := uint64(raw)
	if id == 0 || float64(id) != raw || raw > 1<<53 {
		L.RaiseError("%s: invalid id", method)
		return 0
	}
	if !r.editorDeliveryPermission(method, L) {
		return 0
	}
	ui, ok := r.editorDeliveryUI(method, L)
	if !ok {
		return 0
	}
	L.Push(lua.LBool(ui.CancelEditorText(id)))
	return 1
}

func (r *LuaRuntime) editorMethod(L *lua.LState, method string) int {
	call := r.editorCall
	permission := "editor-write"
	switch method {
	case "getEditorText":
		permission = "editor-read"
	case "submitText":
		permission = "editor-submit"
	}
	if call == nil || call.Grant == nil || r.man.Permissions[permission] != true || L.Context().Err() != nil {
		L.RaiseError("editor unavailable")
		return 0
	}
	grant := call.Grant(permission)
	if grant == "" || L.Context().Err() != nil {
		L.RaiseError("editor permission denied")
		return 0
	}
	if method == "getEditorText" && call.Read != nil {
		text := call.Read()
		if len(text) > 64<<10 || !utf8.ValidString(text) || strings.IndexFunc(text, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) >= 0 {
			L.RaiseError("invalid draft")
			return 0
		}
		L.Push(lua.LString(text))
		return 1
	}
	if method == "getEditorText" || call.Prepare == nil || call.commit != nil || L.Get(1).Type() != lua.LTString {
		L.RaiseError("editor operation unavailable")
		return 0
	}
	commit := call.Prepare(method, L.CheckString(1))
	if commit == nil {
		L.RaiseError("editor operation rejected")
		return 0
	}
	call.permission, call.grant, call.commit = permission, grant, commit
	L.Push(lua.LTrue)
	return 1
}

const (
	// A shortcut briefly waits for a running timer callback instead of losing
	// the key on the normal callback admission race.
	luaShortcutLockWait = 50 * time.Millisecond
	luaShortcutLockPoll = time.Millisecond
)

// waitShortcutVM waits briefly for a busy VM and defers newly due timers while
// waiting. It never queues a second Lua dispatch for a lost key.
func (r *LuaRuntime) waitShortcutVM(ctx context.Context) bool {
	r.shortcutWaiting.Store(true)
	defer func() {
		r.shortcutWaiting.Store(false)
		if h := r.timerOwner.host; h != nil {
			h.timers().signal()
		} else {
			processLuaTimers.signal()
		}
	}()
	deadline := time.Now().Add(luaShortcutLockWait)
	for {
		if r.mu.TryLock() {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		timer := time.NewTimer(min(remaining, luaShortcutLockPoll))
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return false
		}
	}
}

// ShortcutHandlers snapshots registered functions for interactive hosts only.
// The host supplies a canonical key, never editor contents or raw input. A
// handler may return true to claim the reserved escape key; the host consumes
// any other registered shortcut key regardless of the returned value.
func (r *LuaRuntime) ShortcutHandlers() map[string]func(context.Context, string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]func(context.Context, string) (bool, error), len(r.shortcutHandlers))
	for name, fn := range r.shortcutHandlers {
		if fn == nil {
			out[name] = nil
			continue
		}
		out[name] = func(ctx context.Context, key string) (bool, error) {
			if !r.waitShortcutVM(ctx) {
				return false, errors.New("lua: shortcut runtime busy")
			}
			defer r.mu.Unlock()
			if r.L == nil || r.shortcutHandlers[name] != fn {
				return false, errors.New("lua: shortcut unavailable")
			}
			r.bindTimerCall()
			defer r.clearTimerCall()
			r.updateCallContext()
			// Never synchronously dispatch a second VM from the input loop.
			emit := r.opts.Capabilities.EmitEvent
			r.opts.Capabilities.EmitEvent = func(string, any) error { return errors.New("unavailable in shortcut handler") }
			defer func() { r.opts.Capabilities.EmitEvent = emit }()
			arg := r.L.NewTable()
			arg.RawSetString("key", lua.LString(key))
			editor, _ := ctx.Value(shortcutEditorKey{}).(ShortcutEditor)
			call := &editorCall{ShortcutEditor: editor}
			r.editorCall = call
			defer func() {
				r.editorCall = nil
				if call.rollback != nil {
					call.rollback()
				}
			}()
			ret, err := r.callFunction(ctx, fn, []lua.LValue{arg}, 1)
			handled := false
			if err == nil {
				if b, ok := ret.(lua.LBool); ok {
					handled = bool(b)
				}
			}
			if err == nil && call.commit != nil {
				if call.Grant(call.permission) != call.grant || ctx.Err() != nil {
					return false, errors.New("lua: editor permission expired")
				}
				call.commit()
				call.rollback = nil
			}
			return handled, err
		}
	}
	return out
}

// Invoke calls invoke(name, arguments) and returns its JSON-encoded result.
func (r *LuaRuntime) Invoke(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("lua: invoke name is required")
	}
	if args == nil {
		args = map[string]any{}
	}
	completionCall := strings.HasPrefix(name, CommandCompletionInvokePrefix)
	if completionCall {
		if !r.waitShortcutVM(ctx) {
			return nil, errors.New("lua: completion runtime busy")
		}
	} else {
		r.mu.Lock()
	}
	defer r.mu.Unlock()
	r.bindTimerCall()
	defer r.clearTimerCall()
	if r.L == nil {
		return nil, errors.New("lua: runtime closed")
	}
	r.updateCallContext()
	callCtx := ctx
	if completionCall {
		cmdName := strings.TrimPrefix(name, CommandCompletionInvokePrefix)
		fn, ok := r.commandCompletions[cmdName]
		if !ok {
			return nil, fmt.Errorf("lua: completion function %q not defined", cmdName)
		}
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, DefaultCommandCompletionTimeout)
		defer cancel()
		v, err := r.callFunction(callCtx, fn, []lua.LValue{goToLua(r.L, args, 0)}, 1)
		if err != nil {
			return nil, err
		}
		return r.marshalResult(v)
	}
	if fn, ok := r.toolHandlers[name]; ok {
		v, err := r.callFunction(ctx, fn, []lua.LValue{goToLua(r.L, args, 0)}, 1)
		if err != nil {
			return nil, err
		}
		return r.marshalResult(v)
	}
	if strings.HasPrefix(name, "index:") {
		return r.luaIndexInvoke(ctx, strings.TrimPrefix(name, "index:"), args)
	}
	if strings.HasPrefix(name, "command:") {
		if fn, ok := r.commandHandlers[strings.TrimPrefix(name, "command:")]; ok {
			v, err := r.callFunction(ctx, fn, []lua.LValue{goToLua(r.L, args, 0)}, 1)
			if err != nil {
				return nil, err
			}
			return r.marshalResult(v)
		}
	}
	if strings.HasPrefix(name, "flag:") {
		flagName := strings.TrimPrefix(name, "flag:")
		if !strings.HasPrefix(flagName, "--") {
			flagName = "--" + strings.TrimLeft(flagName, "-")
		}
		if fn, ok := r.flagHandlers[flagName]; ok {
			v, err := r.callFunction(ctx, fn, []lua.LValue{goToLua(r.L, args, 0)}, 1)
			if err != nil {
				return nil, err
			}
			return r.marshalResult(v)
		}
	}
	if strings.HasPrefix(name, "renderer:") {
		if fn, ok := r.rendererHandlers[strings.TrimPrefix(name, "renderer:")]; ok {
			v, err := r.callFunction(ctx, fn, []lua.LValue{goToLua(r.L, args, 0)}, 1)
			if err != nil {
				return nil, err
			}
			return r.marshalResult(v)
		}
	}
	if r.L.GetGlobal("invoke") == lua.LNil {
		return nil, fmt.Errorf("lua: function %q not defined", "invoke")
	}
	v, err := r.callGlobal(callCtx, "invoke", []lua.LValue{lua.LString(name), goToLua(r.L, args, 0)}, 1)
	if err != nil {
		return nil, err
	}
	return r.marshalResult(v)
}

// Event invokes registered event handlers and event(name, payload) if present.
// Handler errors are collected without preventing remaining handlers from running.
func (r *LuaRuntime) Event(ctx context.Context, name string, payload any) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("lua: event name is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bindTimerCall()
	defer r.clearTimerCall()
	if r.L == nil {
		return errors.New("lua: runtime closed")
	}
	r.updateCallContext()
	var firstErr error
	for _, fn := range r.eventHandlers[name] {
		if _, err := r.callFunction(ctx, fn, []lua.LValue{goToLua(r.L, payload, 0)}, 0); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if r.L.GetGlobal("event") != lua.LNil {
		if _, err := r.callGlobal(ctx, "event", []lua.LValue{lua.LString(name), goToLua(r.L, payload, 0)}, 0); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Reload re-initializes the Lua state and re-runs the entry script.
func (r *LuaRuntime) Reload(ctx context.Context) error {
	generation := r.suspendTimers(false)
	r.closeHTTPServers(false)
	r.closeWSClientsNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.currentTimerReload(generation) {
		return errors.New("lua: reload superseded")
	}
	// Drain resources registered after the pre-lock snapshot, before replacing
	// their owning VM. The second sweep must not wait for Lua callbacks.
	r.closeHTTPServers(false)
	r.closeWSClientsNow()
	if r.L != nil {
		r.L.Close()
		r.L = nil
	}
	if err := r.init(ctx); err != nil {
		return err
	}
	r.resumeTimers(generation)
	return nil
}

// Logs returns retained extension log lines.
func (r *LuaRuntime) Logs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.logs...)
}

// Shutdown calls shutdown() if present and closes the Lua state.
func (r *LuaRuntime) Shutdown(ctx context.Context) error {
	r.suspendTimers(true)
	r.closeHTTPServers(true)
	r.closeWSClientsNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.L == nil {
		return nil
	}
	var callErr error
	if r.L.GetGlobal("shutdown") != lua.LNil {
		_, callErr = r.callGlobal(ctx, "shutdown", nil, 0)
	}
	r.closeHTTPServers(false)
	r.closeWSClientsNow()
	r.L.Close()
	r.L = nil
	return callErr
}

// Close closes the runtime without invoking shutdown().
func (r *LuaRuntime) Close() {
	r.suspendTimers(true)
	r.closeHTTPServers(false)
	r.closeWSClientsNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closeHTTPServers(false)
	r.closeWSClientsNow()
	for _, h := range r.dbHandles {
		_ = h.Close()
	}
	r.dbHandles = map[string]DBHandle{}
	r.dbTables = map[string]*lua.LTable{}
	r.closeIndexDB()
	if r.L != nil {
		r.L.Close()
		r.L = nil
	}
}

// EOF: "lua.go"
