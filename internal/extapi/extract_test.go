// File: "extract_test.go"

package extapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFixture writes files under a temporary root.
func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// hasSymbol reports whether symbols contains want.
func hasSymbol(symbols []string, want string) bool {
	for _, s := range symbols {
		if s == want {
			return true
		}
	}
	return false
}

// TestLuaSymbolsCurrent verifies extraction against the repository runtime.
func TestLuaSymbolsCurrent(t *testing.T) {
	root := filepath.Join("..", "..")
	symbols, err := LuaSymbols(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"json.encode",
		"registerTool",
		"we.db.open",
		"we.exec.capture",
		"we.exec.run",
		"we.logger.warn",
		"we.session.state.get",
		"we.session.timer",
		"we.session.timer.after",
		"we.session.timer.cancel",
		"we.settings.get",
		"we.storage.get",
		"we.time.sleep_ms",
		"we.time.unix_ms",
		"we.ui.setWidget",
	} {
		if !hasSymbol(symbols, want) {
			t.Errorf("missing symbol %q in %v", want, symbols)
		}
	}
	if hasSymbol(symbols, "we.unix_ms") {
		t.Errorf("clock methods must be mapped under we.time: %v", symbols)
	}
}

// TestLuaSymbolsRegistrations checks global, table and constructor patterns.
func TestLuaSymbolsRegistrations(t *testing.T) {
	const source = `package ext

func setup(L *lua.LState, weTable *lua.LTable, we *lua.LTable, clock *lua.LTable) {
	setLuaFields(weTable, map[string]lua.LValue{
		"alpha": L.NewFunction(nil),
	})
	setLuaFields(clock, map[string]lua.LValue{
		"now": L.NewFunction(nil),
	})
	we.RawSetString("time", clock)
	we.RawSetString("module", L.NewTable())
	exec := we.RawGetString("exec").(*lua.LTable)
	setLuaFields(exec, map[string]lua.LValue{
		"run": L.NewFunction(nil),
	})
	sessionState := L.NewTable()
	sessionState.RawSetString("get", L.NewFunction(nil))
	L.SetGlobal("registerTool", L.NewFunction(nil))
}

func (r *LuaRuntime) settingsTable() *lua.LTable {
	t := r.L.NewTable()
	setLuaFields(t, map[string]lua.LValue{
		"get": L.NewFunction(nil),
	})
	return t
}

func (r *LuaRuntime) dbTable() *lua.LTable {
	table := r.L.NewTable()
	table.RawSetString("open", L.NewFunction(nil))
	return table
}

func (r *LuaRuntime) loggerTable() *lua.LTable {
	t := r.L.NewTable()
	for _, level := range []string{"info", "warn"} {
		lvl := level
		t.RawSetString(lvl, L.NewFunction(nil))
	}
	return t
}

func (r *LuaRuntime) indexWorkspaceTable() *lua.LTable {
	table := r.L.NewTable()
	table.RawSetString("scan", L.NewFunction(nil))
	return table
}

func (r *LuaRuntime) indexDBLuaTable() *lua.LTable {
	table := r.L.NewTable()
	table.RawSetString("open", L.NewFunction(nil))
	return table
}
`
	got := ExtractLuaSymbols(source)
	for _, want := range []string{
		"registerTool", "we.alpha", "we.db.open", "we.exec.run",
		"we.index.db.open", "we.index.workspace.scan",
		"we.logger.info", "we.logger.warn", "we.module", "we.session.state",
		"we.session.state.get", "we.settings.get", "we.time", "we.time.now",
	} {
		if !hasSymbol(got, want) {
			t.Errorf("missing symbol %q in %v", want, got)
		}
	}
}

// TestEvents checks event extraction from core and extension sources.
func TestEvents(t *testing.T) {
	root := writeFixture(t, map[string]string{
		"internal/core/events.go": `package core
const (
	EventSettled EventType = "agent_settled"
	EventStart EventType = "session_start"
)
func emit() { emitExtension("custom_event", nil) }
func collect() { collect("session_before_compact") }
`,
		"pkg/ext/const.go": `package ext
const ToolFilterHook = "tool_call_before"
const ResponsePresentedHook = "response_presented"
`,
		"pkg/ext/lua_recovery.go": `package ext
const LuaRecoveryHook = "provider_recovery_proposal"
`,
	})
	events, err := Events(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"agent_settled", "session_start", "custom_event", "session_before_compact", "tool_call_before", "provider_recovery_proposal"} {
		if !hasSymbol(events, want) {
			t.Errorf("missing event %q in %v", want, events)
		}
	}
	if strings.Join(events, ",") != "agent_settled,custom_event,provider_recovery_proposal,response_presented,session_before_compact,session_start,tool_call_before" {
		t.Errorf("events = %v", events)
	}
}

// EOF: "extract_test.go"
