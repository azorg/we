// File: "lua_recovery_test.go"

package ext

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"
)

func mustCompileLuaRecovery(t *testing.T, source string) *LuaRecoveryProgram {
	t.Helper()
	program, err := CompileLuaRecoveryProgram([]byte(source))
	if err != nil {
		t.Fatalf("CompileLuaRecoveryProgram(%q): %v", source, err)
	}
	if program == nil || program.proto == nil || !program.valid {
		t.Fatalf("CompileLuaRecoveryProgram(%q) returned invalid program", source)
	}
	return program
}

func evalLuaRecovery(t *testing.T, program *LuaRecoveryProgram, reason string, attempt int) (string, int64, error) {
	t.Helper()
	return evaluateLuaRecoveryProgram(t.Context(), program, reason, attempt)
}

func TestLuaRecoveryCompileAllowedAndEvaluation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		source  string
		reason  string
		attempt int
		kind    string
		delay   int64
	}{
		{"deny", `return {kind="deny"}`, "network", 1, "deny", 0},
		{"delay", `return {kind="delay", delay_ms=250}`, "network", 1, "delay", 250},
		{"nil abstain", `return nil`, "network", 1, "", 0},
		{"empty body", ``, "network", 1, "", 0},
		{"implicit abstain", `local reason = input.reason`, "network", 1, "", 0},
		{"condition and table", `if input.reason == "network" and input.attempt >= 2 then return {kind="delay", delay_ms=500} end return nil`, "network", 2, "delay", 500},
		{"condition not matched", `if input.reason == "network" and input.attempt >= 2 then return {kind="delay", delay_ms=500} end return nil`, "network", 1, "", 0},
		{"or and elseif", `if input.reason == "network" or input.reason == "header_timeout" then return {kind="delay", delay_ms=100} elseif input.attempt > 3 then return {kind="deny"} end return nil`, "header_timeout", 1, "delay", 100},
		{"elseif deny", `if input.reason == "network" then return {kind="delay", delay_ms=100} elseif input.attempt > 3 then return {kind="deny"} end return nil`, "provider_unavailable", 4, "deny", 0},
		{"not condition", `if not (input.attempt > 1) then return {kind="deny"} end return nil`, "network", 1, "deny", 0},
		{"boolean literal", `if input.reason == "network" and true then return {kind="deny"} end return nil`, "network", 1, "deny", 0},
		{"local table", `local t = {kind="delay", delay_ms=42} if input.attempt > 1 then return t end return nil`, "network", 2, "delay", 42},
		{"unary minus compiles", `local n = -5 if input.attempt == 1 then return {kind="deny"} end return nil`, "network", 1, "deny", 0},
		{"input fields only", `if input.kind ~= nil or input.extra ~= nil then return {kind="deny"} end if input.reason == "network" then return {kind="delay", delay_ms=11} end return nil`, "network", 1, "delay", 11},
		{"condition assigned", `local x = input.reason == "network" if x then return {kind="deny"} end return nil`, "network", 1, "deny", 0},
		{"boolean and input", `if input.reason and input.attempt then return {kind="deny"} end return nil`, "network", 1, "deny", 0},
		{"not input branch", `if not input.reason then return nil end return {kind="deny"}`, "network", 1, "deny", 0},
		{"mutate local table", `local t = {} if input.attempt == 1 then t.kind="deny" end if t.kind then return t end return nil`, "network", 1, "deny", 0},
		{"boolean locals", `local b = false if not b then return {kind="deny"} end return nil`, "network", 1, "deny", 0},
		{"or branches", `if input.attempt == 1 or input.attempt == 2 then return {kind="delay", delay_ms=5} end return nil`, "network", 2, "delay", 5},
		{"local aliases", `local a = input.reason local b = input.attempt if a == "network" and b > 1 then return {kind="deny"} end return nil`, "network", 2, "deny", 0},
		{"chained local aliases", `local a = input.reason local b = a local c = b if c == "network" then return {kind="deny"} end return nil`, "network", 1, "deny", 0},
		{"mutate returned table", `local t = {kind="delay", delay_ms=1} t.delay_ms = 2 return t`, "network", 1, "delay", 2},
		{"range condition", `if (input.attempt >= 1 and input.attempt <= 10) then return {kind="delay", delay_ms=2} end return nil`, "network", 1, "delay", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := mustCompileLuaRecovery(t, tc.source)
			kind, delay, err := evalLuaRecovery(t, program, tc.reason, tc.attempt)
			if err != nil || kind != tc.kind || delay != tc.delay {
				t.Fatalf("evaluation = (%q, %d, %v), want (%q, %d, nil)", kind, delay, err, tc.kind, tc.delay)
			}
		})
	}
}

func TestLuaRecoveryCompileSourceBoundary(t *testing.T) {
	body := "return nil"
	pad := strings.Repeat(" ", maxLuaRecoverySourceBytes-len(body))
	if len(body+pad) != maxLuaRecoverySourceBytes {
		t.Fatal("bad boundary fixture")
	}
	if _, err := CompileLuaRecoveryProgram([]byte(body + pad)); err != nil {
		t.Fatalf("exact 2 KiB source rejected: %v", err)
	}
	if _, err := CompileLuaRecoveryProgram([]byte(body + pad + " ")); err == nil {
		t.Fatal("oversized source accepted")
	}
	longConst := `local x = "` + strings.Repeat("a", maxLuaRecoveryConstantStringBytes) + `" return nil`
	if _, err := CompileLuaRecoveryProgram([]byte(longConst)); err != nil {
		t.Fatalf("64-byte constant rejected: %v", err)
	}
	tooLongConst := `local x = "` + strings.Repeat("a", maxLuaRecoveryConstantStringBytes+1) + `" return nil`
	if _, err := CompileLuaRecoveryProgram([]byte(tooLongConst)); err == nil {
		t.Fatal("long string constant accepted")
	}
}

func TestLuaRecoveryCompileForbidden(t *testing.T) {
	var manyCode strings.Builder
	for range 70 {
		manyCode.WriteString("input.attempt = 1\n")
	}
	manyCode.WriteString("return nil")

	var manyConstants strings.Builder
	manyConstants.WriteString("local t = {")
	for i := range 35 {
		fmt.Fprintf(&manyConstants, "f%d=%d,", i, i)
	}
	manyConstants.WriteString("} return nil")

	var manyTableFields strings.Builder
	manyTableFields.WriteString("local t = {")
	for range 70 {
		manyTableFields.WriteString("nil,")
	}
	manyTableFields.WriteString("} return nil")

	for _, tc := range []struct {
		name   string
		source string
	}{
		{"backward jump while loop", `while input.attempt < 2 do input.attempt = input.attempt end return nil`},
		{"repeat loop", `local i = 1 repeat input.attempt = input.attempt until input.attempt > 3 return nil`},
		{"numeric for loop", `for i = 1, 2 do end return nil`},
		{"generic for loop", `for k in input.reason do end return nil`},
		{"call input", `return input()`},
		{"call local function", `local function f() return nil end return f()`},
		{"method call", `return input:foo()`},
		{"global read", `return missing_global`},
		{"global write", `missing_global = 1 return nil`},
		{"global library call", `return string.rep("a", 2)`},
		{"global function call", `return type(1)`},
		{"vararg", `return ...`},
		{"nested function", `return function() return nil end`},
		{"string concatenation", `local s = "a" .. input.reason return nil`},
		{"string length", `local n = #input.reason return nil`},
		{"arithmetic", `local n = input.attempt + 1 return nil`},
		{"dynamic key read", `local x = input[input.reason] return nil`},
		{"dynamic key write", `local t = {} t[input.reason] = 1 return nil`},
		{"array table allocation", `return {kind="deny", false}`},
		{"many table fields", manyTableFields.String()},
		{"long string constant", `local x = "` + strings.Repeat("a", maxLuaRecoveryConstantStringBytes+1) + `" return nil`},
		{"non-finite constant", `local x = 1e999 return nil`},
		{"too many constants", manyConstants.String()},
		{"too many instructions", manyCode.String()},
		{"oversized source", `return nil` + strings.Repeat(" ", maxLuaRecoverySourceBytes+1)},
		{"malformed table", `return {`},
		{"malformed if", `if then return nil end`},
		{"malformed end", `end`},
		{"unterminated string", `return "`},
		{"nop opcode empty branch", `if input.reason then end return nil`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if program, err := CompileLuaRecoveryProgram([]byte(tc.source)); err == nil || program != nil {
				t.Fatalf("forbidden source accepted: err=%v program=%v", err, program)
			}
		})
	}
	if _, err := CompileLuaRecoveryProgram(nil); err != nil {
		t.Fatalf("nil source (empty body) rejected: %v", err)
	}
}

func TestLuaRecoveryEvaluationStrictReplies(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{"unknown kind", `return {kind="retry"}`},
		{"zero delay", `return {kind="delay", delay_ms=0}`},
		{"negative delay", `return {kind="delay", delay_ms=-1}`},
		{"fraction delay", `return {kind="delay", delay_ms=1.5}`},
		{"above maximum", `return {kind="delay", delay_ms=300001}`},
		{"extra field", `return {kind="deny", extra=true}`},
		{"non table", `return "deny"`},
		{"multiple results", `return nil, nil`},
		{"runtime type error", `if input.reason > 1 then return {kind="deny"} end return nil`},
		{"runtime index error", `return input.missing.deep`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := mustCompileLuaRecovery(t, tc.source)
			if kind, delay, err := evalLuaRecovery(t, program, "network", 1); err == nil || kind != "" || delay != 0 {
				t.Fatalf("invalid reply accepted: kind=%q delay=%d err=%v", kind, delay, err)
			}
		})
	}
}

func TestLuaRecoveryEvaluationIsolation(t *testing.T) {
	program := mustCompileLuaRecovery(t, `
if input.reason == "network" then
  input.reason = "mutated"
  return {kind="delay", delay_ms=7}
end
return {kind="deny"}
`)
	for i := range 5 {
		kind, delay, err := evalLuaRecovery(t, program, "network", 1)
		if err != nil || kind != "delay" || delay != 7 {
			t.Fatalf("call %d = (%q, %d, %v)", i, kind, delay, err)
		}
	}
	if kind, delay, err := evalLuaRecovery(t, program, "other", 1); err != nil || kind != "deny" || delay != 0 {
		t.Fatalf("other reason = (%q, %d, %v)", kind, delay, err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := range 32 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			kind, delay, err := evaluateLuaRecoveryProgram(t.Context(), program, "network", i+1)
			if err != nil || kind != "delay" || delay != 7 {
				errs <- fmt.Errorf("call %d = (%q, %d, %v)", i, kind, delay, err)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestLuaRecoveryEvaluationDeadlineAndGate(t *testing.T) {
	program := mustCompileLuaRecovery(t, `return {kind="delay", delay_ms=5}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := evaluateLuaRecoveryProgram(ctx, program, "network", 1); err == nil {
		t.Fatal("canceled evaluation succeeded")
	}
	if cap(luaRecoverySlots) != maxLuaRecoveryEvaluations || maxLuaRecoveryEvaluations != 16 {
		t.Fatalf("evaluation gate = %d/%d, want 16", cap(luaRecoverySlots), maxLuaRecoveryEvaluations)
	}
	host := &LuaRecoveryHost{}
	host.SetScope("session", "branch", "/work", true)
	grant := func(string) string { return "grant-1" }
	if err := host.Register("ext", program, "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	snapshot, err := host.Snapshot(t.Context())
	if err != nil || len(snapshot.Calls) != 1 {
		t.Fatalf("Snapshot: %v calls=%d", err, len(snapshot.Calls))
	}
	if _, err := host.Snapshot(ctx); err == nil {
		t.Fatal("Snapshot with canceled context succeeded")
	}
	if snapshot.Current(ctx) {
		t.Fatal("Current accepted canceled context")
	}
	if _, _, err := snapshot.Calls[0](ctx, "network", 1); err == nil {
		t.Fatal("Call accepted canceled context")
	}
	for range maxLuaRecoveryEvaluations {
		luaRecoverySlots <- struct{}{}
	}
	releaseSlots := func() {
		for range maxLuaRecoveryEvaluations {
			<-luaRecoverySlots
		}
	}
	func() {
		defer releaseSlots()
		queueCtx, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer stop()
		start := time.Now()
		if _, _, err := snapshot.Calls[0](queueCtx, "network", 1); err == nil {
			t.Fatal("queued evaluation ignored context deadline")
		}
		if time.Since(start) > time.Second {
			t.Fatal("queued evaluation did not honor context deadline")
		}
	}()
	kind, delay, err := snapshot.Calls[0](t.Context(), "network", 1)
	if err != nil || kind != "delay" || delay != 5 {
		t.Fatalf("Call after gate release = (%q, %d, %v)", kind, delay, err)
	}
	if !snapshot.Current(t.Context()) {
		t.Fatal("snapshot unexpectedly invalid after gate release")
	}
}

func TestLuaRecoveryHostSnapshotOrderAndLimit(t *testing.T) {
	host := &LuaRecoveryHost{}
	host.SetScope("session", "branch", "/work", true)
	grant := func(string) string { return "grant-1" }
	if err := host.Register("early", mustCompileLuaRecovery(t, `return {kind="delay", delay_ms=1}`), "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	if err := host.Register("second", mustCompileLuaRecovery(t, `return {kind="deny"}`), "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		delay := 10 + i
		src := fmt.Sprintf(`if input.reason == "network" then return {kind="delay", delay_ms=%d} end return nil`, delay)
		name := fmt.Sprintf("p%d", i)
		if err := host.Register(name, mustCompileLuaRecovery(t, src), "grant-1", grant); err != nil {
			t.Fatal(err)
		}
	}
	before, err := host.Snapshot(t.Context())
	if err != nil || len(before.Calls) != 8 || !before.Current(t.Context()) {
		t.Fatalf("eight participant snapshot: err=%v calls=%d current=%t", err, len(before.Calls), before.Current(t.Context()))
	}
	if kind, delay, err := before.Calls[0](t.Context(), "network", 1); err != nil || kind != "delay" || delay != 1 {
		t.Fatalf("first call = (%q, %d, %v)", kind, delay, err)
	}
	if kind, delay, err := before.Calls[1](t.Context(), "network", 1); err != nil || kind != "deny" || delay != 0 {
		t.Fatalf("second call = (%q, %d, %v)", kind, delay, err)
	}
	for i := range 6 {
		kind, delay, err := before.Calls[i+2](t.Context(), "network", 1)
		if err != nil || kind != "delay" || delay != int64(10+i) {
			t.Fatalf("call %d = (%q, %d, %v), want delay %d", i+2, kind, delay, err, 10+i)
		}
	}
	limitProgram := mustCompileLuaRecovery(t, `return nil`)
	if err := host.Register("ninth", limitProgram, "grant-1", grant); !errors.Is(err, errLuaRecoveryLimit) {
		t.Fatalf("ninth registration error = %v", err)
	}
	if !before.Current(t.Context()) {
		t.Fatal("rejected limit registration invalidated existing snapshot")
	}
	if err := host.Register("early", limitProgram, "grant-1", grant); !errors.Is(err, errLuaRecoveryDuplicate) {
		t.Fatalf("duplicate registration error = %v", err)
	}
	if !before.Current(t.Context()) {
		t.Fatal("rejected duplicate registration invalidated existing snapshot")
	}
	if err := host.Register("", limitProgram, "grant-1", grant); err == nil {
		t.Fatal("empty name accepted")
	}
	emptyHost := &LuaRecoveryHost{}
	emptyHost.SetScope("session", "branch", "/work", true)
	empty, err := emptyHost.Snapshot(t.Context())
	if err != nil || len(empty.Calls) != 0 || empty.Current == nil || !empty.Current(t.Context()) {
		t.Fatalf("empty snapshot: err=%v calls=%d", err, len(empty.Calls))
	}
	untrustedHost := &LuaRecoveryHost{}
	untrusted, err := untrustedHost.Snapshot(t.Context())
	if err != nil || len(untrusted.Calls) != 0 || untrusted.Current == nil || !untrusted.Current(t.Context()) {
		t.Fatalf("untrusted empty snapshot: err=%v calls=%d", err, len(untrusted.Calls))
	}
}

func TestLuaRecoveryHostLifecycleAndScopeInvalidation(t *testing.T) {
	host := &LuaRecoveryHost{}
	host.SetScope("session", "branch", "/work", true)
	grant := func(string) string { return "grant-1" }
	if err := host.Register("ext", mustCompileLuaRecovery(t, `return {kind="delay", delay_ms=9}`), "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	snapshot, err := host.Snapshot(t.Context())
	if err != nil || len(snapshot.Calls) != 1 || !snapshot.Current(t.Context()) {
		t.Fatalf("Snapshot: err=%v calls=%d", err, len(snapshot.Calls))
	}
	host.SetScope("session", "other-branch", "/work", true)
	if snapshot.Current(t.Context()) {
		t.Fatal("old snapshot survived scope change")
	}
	if _, _, err := snapshot.Calls[0](t.Context(), "network", 1); err == nil {
		t.Fatal("old call survived scope change")
	}
	next, err := host.Snapshot(t.Context())
	if err != nil || !next.Current(t.Context()) {
		t.Fatalf("new scope snapshot: %v", err)
	}
	if kind, delay, err := next.Calls[0](t.Context(), "network", 1); err != nil || kind != "delay" || delay != 9 {
		t.Fatalf("new scope call = (%q, %d, %v)", kind, delay, err)
	}
	host.SetScope("session", "other-branch", "/work", false)
	if next.Current(t.Context()) {
		t.Fatal("snapshot survived trust loss")
	}
	if _, err := host.Snapshot(t.Context()); err == nil {
		t.Fatal("untrusted snapshot succeeded")
	}
	host.SetScope("", "", "", true)
	if _, err := host.Snapshot(t.Context()); err == nil {
		t.Fatal("missing scope snapshot succeeded")
	}
	host.SetScope("session", "branch", "/work", true)
	beforeRemove, err := host.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	host.Remove("ext")
	if beforeRemove.Current(t.Context()) {
		t.Fatal("snapshot survived participant removal")
	}
	if _, _, err := beforeRemove.Calls[0](t.Context(), "network", 1); err == nil {
		t.Fatal("call survived participant removal")
	}
	afterRemove, err := host.Snapshot(t.Context())
	if err != nil || len(afterRemove.Calls) != 0 || !afterRemove.Current(t.Context()) {
		t.Fatalf("snapshot after remove: err=%v calls=%d", err, len(afterRemove.Calls))
	}
	host.Remove("unknown")
	if afterRemove.Current(t.Context()) {
		t.Fatal("unknown remove did not invalidate epoch")
	}
	if err := host.Register("ext", mustCompileLuaRecovery(t, `return {kind="deny"}`), "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	beforeClose, err := host.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	host.Close()
	if beforeClose.Current(t.Context()) {
		t.Fatal("snapshot survived close")
	}
	if _, err := host.Snapshot(t.Context()); err == nil {
		t.Fatal("closed host snapshot succeeded")
	}
	if err := host.Register("late", mustCompileLuaRecovery(t, `return nil`), "grant-1", grant); err == nil {
		t.Fatal("registration after close succeeded")
	}
	host.SetScope("session", "branch", "/work", true)
	if _, err := host.Snapshot(t.Context()); err == nil {
		t.Fatal("closed host revived by SetScope")
	}
}

func TestLuaRecoveryHostGrantAndFailClosed(t *testing.T) {
	host := &LuaRecoveryHost{}
	host.SetScope("session", "branch", "/work", true)
	program := mustCompileLuaRecovery(t, `return {kind="delay", delay_ms=3}`)
	var grantID atomic.Value
	grantID.Store("grant-1")
	grant := func(string) string {
		value, _ := grantID.Load().(string)
		return value
	}
	if err := host.Register("ext", program, "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	snapshot, err := host.Snapshot(t.Context())
	if err != nil || !snapshot.Current(t.Context()) {
		t.Fatalf("Snapshot: %v", err)
	}
	grantID.Store("")
	if snapshot.Current(t.Context()) {
		t.Fatal("Current accepted revoked grant")
	}
	if _, _, err := snapshot.Calls[0](t.Context(), "network", 1); err == nil {
		t.Fatal("Call accepted revoked grant")
	}
	if _, err := host.Snapshot(t.Context()); err == nil {
		t.Fatal("Snapshot accepted revoked grant")
	}
	grantID.Store("grant-1")
	if snapshot.Current(t.Context()) {
		t.Fatal("revoked snapshot was revived by restoring grant")
	}
	fresh, err := host.Snapshot(t.Context())
	if err != nil || !fresh.Current(t.Context()) {
		t.Fatalf("fresh snapshot after grant restore: %v", err)
	}

	panicHost := &LuaRecoveryHost{}
	panicHost.SetScope("session", "branch", "/work", true)
	if err := panicHost.Register("ext", program, "grant-1", func(string) string { panic("boom") }); err != nil {
		t.Fatal(err)
	}
	if _, err := panicHost.Snapshot(t.Context()); err == nil {
		t.Fatal("panicking grant produced snapshot")
	}

	for _, tc := range []struct {
		name    string
		program *LuaRecoveryProgram
		grantID string
		grant   func(string) string
	}{
		{"nil program", nil, "grant-1", grant},
		{"zero program", &LuaRecoveryProgram{}, "grant-1", grant},
		{"empty grant id", program, "", grant},
		{"nil grant", program, "grant-1", nil},
	} {
		t.Run("bad registration "+tc.name, func(t *testing.T) {
			h := &LuaRecoveryHost{}
			h.SetScope("session", "branch", "/work", true)
			if err := h.Register("ext", tc.program, tc.grantID, tc.grant); err == nil {
				t.Fatal("invalid registration accepted")
			}
			if _, err := h.Snapshot(t.Context()); err == nil {
				t.Fatal("invalid registration did not fail closed")
			}
		})
	}

	failHost := &LuaRecoveryHost{}
	failHost.SetScope("session", "branch", "/work", true)
	if err := failHost.Register("ext", program, "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	beforeFail, err := failHost.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	failHost.FailClosed()
	if beforeFail.Current(t.Context()) {
		t.Fatal("snapshot survived FailClosed")
	}
	if _, _, err := beforeFail.Calls[0](t.Context(), "network", 1); err == nil {
		t.Fatal("call survived FailClosed")
	}
	if _, err := failHost.Snapshot(t.Context()); err == nil {
		t.Fatal("Snapshot succeeded after FailClosed")
	}
	failHost.SetScope("session", "branch", "/work", true)
	if _, err := failHost.Snapshot(t.Context()); err == nil {
		t.Fatal("FailClosed cleared by SetScope")
	}
}

func TestLuaRecoveryHostRevalidatesBeforeAndAfterCall(t *testing.T) {
	program := mustCompileLuaRecovery(t, `return {kind="delay", delay_ms=4}`)
	host := &LuaRecoveryHost{}
	host.SetScope("session", "branch", "/work", true)

	// A Snapshot performs one grant check. A call performs checks before the
	// slot, after acquiring the slot, and after evaluation; the final check
	// sees the revocation and discards the result.
	var calls atomic.Int64
	grant := func(string) string {
		if calls.Add(1) <= 4 {
			return "grant-1"
		}
		return ""
	}
	if err := host.Register("ext", program, "grant-1", grant); err != nil {
		t.Fatal(err)
	}
	snapshot, err := host.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := snapshot.Calls[0](t.Context(), "network", 1); err == nil {
		t.Fatal("call result survived post-call grant revocation")
	}
	if snapshot.Current(t.Context()) {
		t.Fatal("snapshot survived post-call grant revocation")
	}

	// Removal between snapshot and call fails before entering Lua.
	host2 := &LuaRecoveryHost{}
	host2.SetScope("session", "branch", "/work", true)
	grant2 := func(string) string { return "grant-1" }
	if err := host2.Register("ext", program, "grant-1", grant2); err != nil {
		t.Fatal(err)
	}
	snap2, err := host2.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	host2.Remove("ext")
	if _, _, err := snap2.Calls[0](t.Context(), "network", 1); err == nil {
		t.Fatal("call after removal succeeded")
	}
}

func TestLuaRecoveryHostConcurrentCallsAndMutation(t *testing.T) {
	host := &LuaRecoveryHost{}
	host.SetScope("session", "branch", "/work", true)
	grant := func(string) string { return "grant-1" }
	for i := range 4 {
		src := fmt.Sprintf(`if input.reason == "network" then return {kind="delay", delay_ms=%d} end return {kind="deny"}`, i+1)
		if err := host.Register(fmt.Sprintf("ext%d", i), mustCompileLuaRecovery(t, src), "grant-1", grant); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := host.Snapshot(t.Context())
	if err != nil || len(snapshot.Calls) != 4 {
		t.Fatalf("Snapshot: err=%v calls=%d", err, len(snapshot.Calls))
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := range 64 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%17 == 0 {
				host.SetScope("session", fmt.Sprintf("branch-%d", i), "/work", true)
			}
			if i%29 == 0 {
				host.Remove("ext0")
			}
			if !snapshot.Current(t.Context()) {
				return
			}
			kind, delay, err := snapshot.Calls[i%len(snapshot.Calls)](t.Context(), "network", i+1)
			if err == nil && (kind != "delay" || delay <= 0) {
				errs <- fmt.Errorf("unexpected reply (%q, %d)", kind, delay)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestLuaRecoveryEvaluationRecoversPanics(t *testing.T) {
	if _, _, err := evaluateLuaRecoveryProgram(t.Context(), &LuaRecoveryProgram{proto: nil, valid: true}, "network", 1); err == nil {
		t.Fatal("nil prototype program succeeded")
	}
	// Invalid opcode in a crafted prototype must be converted to an error.
	bad := &LuaRecoveryProgram{
		proto: &lua.FunctionProto{
			NumParameters:    1,
			NumUsedRegisters: 2,
			Code:             []uint32{0xffffffff},
		},
		valid: true,
	}
	if _, _, err := evaluateLuaRecoveryProgram(t.Context(), bad, "network", 1); err == nil {
		t.Fatal("crafted invalid program succeeded")
	}
}

func TestLuaRecoveryPermissionMustBeBoolean(t *testing.T) {
	for _, value := range []any{"true", 1, []any{}, map[string]any{}} {
		m := Manifest{Name: "recovery", Version: "1.0.0", APIVersion: "1", Runtime: "lua", Permissions: map[string]any{LuaRecoveryPermission: value}}
		found := false
		for _, d := range Validate(m) {
			if d.Field == "permissions."+LuaRecoveryPermission && strings.Contains(d.Message, "expected boolean") {
				found = true
			}
		}
		if !found {
			t.Fatalf("permission %v did not return boolean diagnostic: %+v", value, Validate(m))
		}
	}
}

// EOF: "lua_recovery_test.go"
