// File: "lua_timers_test.go"

package ext

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const timerTestScript = `
local timer = we.session.timer
local count = 0
local last
local function fire(id)
  count = count + 1
  last = {id=id, session=ctx.session_id, workdir=ctx.workdir, budget=ctx.timeout_ms}
end
function invoke(name, args)
  if name == "read" then return {count=count, last=last} end
  if name == "cancel" then
    local ok, err = timer.cancel(args.id)
    return {ok=ok, code=err and err.code}
  end
  local id, err = timer.after(args.delay or 100, fire)
  return {id=id, code=err and err.code}
end
`

func timerTestHost() *LuaTimerHost {
	return &LuaTimerHost{scheduler: &luaTimerScheduler{wake: make(chan struct{}, 1), now: time.Now}}
}

func startTimerTest(t *testing.T, host *LuaTimerHost, dir string, m Manifest, opts LuaOptions) *LuaRuntime {
	t.Helper()
	opts.TimerHost = host
	r, err := StartLua(dir, m, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func timerInvoke(t *testing.T, r *LuaRuntime, name string, args map[string]any) map[string]any {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	raw, err := r.Invoke(ctx, name, args)
	var out map[string]any
	if err != nil || json.Unmarshal(raw, &out) != nil {
		t.Fatalf("%s: result=%s error=%v", name, raw, err)
	}
	return out
}

func timerCounts(s *luaTimerScheduler) (live, ready int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobs), s.ready
}

func TestLuaTimersAddressAndAdmission(t *testing.T) {
	dir, m := makeLuaExt(t, timerTestScript)
	m.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m.Name, true)
		workdir := filepath.Join(dir, "current")
		h.SetScope("session", "branch", workdir, true)
		r := startTimerTest(t, h, dir, m, LuaOptions{WorkDir: dir})
		defer r.Close()
		other := startTimerTest(t, h, dir, m, LuaOptions{})
		defer other.Close()
		id := timerInvoke(t, r, "schedule", nil)["id"]
		if id == nil || timerInvoke(t, r, "read", nil)["count"] != float64(0) {
			t.Fatal("failed to schedule or VM did not remain idle")
		}
		if out := timerInvoke(t, other, "cancel", map[string]any{"id": id}); out["ok"] != false || out["code"] != "not_pending" {
			t.Fatalf("cancel in another VM: %v", out)
		}
		h2 := &LuaTimerHost{scheduler: h.scheduler}
		defer h2.Close()
		h2.SetGrant(m.Name, true)
		h2.SetScope("session", "branch", workdir, true)
		remote := startTimerTest(t, h2, dir, m, LuaOptions{})
		defer remote.Close()
		if out := timerInvoke(t, remote, "cancel", map[string]any{"id": id}); out["ok"] != false || out["code"] != "not_pending" {
			t.Fatalf("cancel in another host: %v", out)
		}
		early := timerInvoke(t, r, "schedule", nil)["id"]
		if out := timerInvoke(t, r, "cancel", map[string]any{"id": early}); out["ok"] != true {
			t.Fatalf("cancel before expiry: %v", out)
		}

		// Keep the VM busy until expiry, then cancel while it still owns the slot.
		r.mu.Lock()
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		live, ready := timerCounts(h.scheduler)
		fn := r.L.GetGlobal("we").(*lua.LTable).RawGetString("session").(*lua.LTable).RawGetString("timer").(*lua.LTable).RawGetString("cancel")
		r.bindTimerCall()
		value, err := r.callFunction(t.Context(), fn, []lua.LValue{lua.LString(id.(string))}, 1)
		r.clearTimerCall()
		r.mu.Unlock()
		if live != 1 || ready != 1 || value != lua.LTrue || err != nil {
			t.Fatalf("cancel ready work: live=%d ready=%d value=%v error=%v", live, ready, value, err)
		}
		synctest.Wait()
		if out := timerInvoke(t, r, "read", nil); out["count"] != float64(0) {
			t.Fatalf("canceled work ran: %v", out)
		}
		id = timerInvoke(t, r, "schedule", nil)["id"]
		time.Sleep(99 * time.Millisecond)
		if out := timerInvoke(t, r, "read", nil); out["count"] != float64(0) {
			t.Fatalf("callback ran early: %v", out)
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		out := timerInvoke(t, r, "read", nil)
		last, _ := out["last"].(map[string]any)
		if out["count"] != float64(1) || last["id"] != id || last["session"] != "session" || last["workdir"] != workdir || last["budget"] != float64(1000) {
			t.Fatalf("addressed callback: %v", out)
		}
		time.Sleep(3 * time.Second)
		if timerInvoke(t, r, "read", nil)["count"] != float64(1) || timerInvoke(t, other, "read", nil)["count"] != float64(0) {
			t.Fatal("timer was repeated or broadcast")
		}
		if out := timerInvoke(t, r, "cancel", map[string]any{"id": id}); out["ok"] != false || out["code"] != "not_pending" {
			t.Fatalf("cancel completed: %v", out)
		}
	})
}

func TestLuaTimersStrictAndFailClosed(t *testing.T) {
	dir, m := makeLuaExt(t, timerTestScript)
	ctx := t.Context()
	for _, value := range []any{nil, "true", 1, []any{}, map[string]any{}} {
		m.Permissions[luaTimerPermission] = value
		if _, err := StartLua(dir, m, LuaOptions{}); err == nil || !strings.Contains(err.Error(), "permissions.session-timers: expected boolean") {
			t.Fatalf("invalid permission %v: %v", value, err)
		}
	}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("session", "branch", dir, true)
	h.SetGrant(m.Name, true)
	for _, tc := range []struct {
		name     string
		declared any
		host     *LuaTimerHost
		want     string
	}{
		{"absent", nil, h, "permission_denied"},
		{"false", false, h, "permission_denied"},
		{"no_host", true, nil, "unavailable"},
		{"no_grant", true, timerTestHost(), "permission_denied"},
		{"no_scope", true, h, "unavailable"},
		{"no_trust", true, h, "permission_denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			delete(m.Permissions, luaTimerPermission)
			if tc.declared != nil {
				m.Permissions[luaTimerPermission] = tc.declared
			}
			switch tc.name {
			case "no_grant":
				tc.host.SetScope("session", "branch", dir, true)
			case "no_scope":
				h.SetScope("", "", "", true)
			case "no_trust":
				h.SetScope("session", "branch", dir, false)
			}
			r := startTimerTest(t, tc.host, dir, m, LuaOptions{})
			defer r.Close()
			for _, name := range []string{"schedule", "cancel"} {
				if out := timerInvoke(t, r, name, map[string]any{"id": "1"}); out["code"] != tc.want || out["id"] != nil || out["ok"] != nil {
					t.Fatalf("%s = %v, want %s", name, out, tc.want)
				}
			}
		})
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(`
function invoke()
  local timer = we.session.timer
  local callback = function() error("must not run") end
  local cases = {
    function() return timer.after() end,
    function() return timer.after("100", callback) end,
    function() return timer.after(100, nil) end,
    function() return timer.after(100, callback, nil) end,
    function() return timer.after(100, setmetatable({}, {__call=callback})) end,
    function() return timer.cancel(1) end,
    function() return timer.cancel("") end,
    function() return timer.cancel(string.rep("a", 65)) end,
    function() return timer.cancel("a", nil) end,
  }
  for _, f in ipairs(cases) do
    local value, err = f()
    assert(value == nil and err.code == "invalid_argument")
  end
  return true
end`), 0o600); err != nil {
		t.Fatal(err)
	}
	r := startTimerTest(t, h, dir, m, LuaOptions{})
	defer r.Close()
	if got, err := r.Invoke(ctx, "types", nil); err != nil || string(got) != "true" {
		t.Fatalf("strict arguments: %s %v", got, err)
	}
	for _, n := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 99, 100.5, 86_400_001, math.MaxFloat64} {
		if _, ok := luaTimerDelay(lua.LNumber(n)); ok {
			t.Errorf("accepted invalid delay %v", n)
		}
	}
	for _, n := range []float64{100, 86_400_000} {
		if got, ok := luaTimerDelay(lua.LNumber(n)); !ok || got != time.Duration(n)*time.Millisecond {
			t.Errorf("delay %v = %v, %v", n, got, ok)
		}
	}
}

func TestLuaTimersRunningCancelAndLifecycle(t *testing.T) {
	script := `
local timer = we.session.timer
local function fire(id)
  local ok, err = timer.cancel(id)
  assert(ok == false and err.code == "not_pending")
  we.net.request("GET", "https://example.com")
  error("raw callback error must not escape")
end
function invoke()
  local id, err = timer.after(100, fire)
  return {id=id, code=err and err.code}
end
function shutdown()
  local id, err = timer.after(100, fire)
  assert(id == nil and err.code == "unavailable")
end
`
	for _, action := range []string{"branch", "workdir", "revoke", "close_host", "reload", "bad_reload", "shutdown", "unload", "timeout"} {
		t.Run(action, func(t *testing.T) {
			dir, m := makeLuaExt(t, script)
			m.Permissions[luaTimerPermission] = true
			synctest.Test(t, func(t *testing.T) {
				h := timerTestHost()
				defer h.Close()
				h.SetScope("session", "branch", dir, true)
				h.SetGrant(m.Name, true)
				started := make(chan context.Context, 1)
				r := startTimerTest(t, h, dir, m, LuaOptions{Capabilities: LuaCapabilities{
					NetRequest: func(ctx context.Context, _, _ string, _ map[string]any) (any, error) {
						started <- ctx
						<-ctx.Done()
						return nil, ctx.Err()
					},
				}})
				defer r.Close()
				if action == "bad_reload" {
					if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("invalid!"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				jobs := 2
				if action == "timeout" {
					jobs = 1
				}
				for i := range jobs {
					if out := timerInvoke(t, r, "schedule", nil); out["id"] == nil {
						t.Fatalf("schedule %d: %v", i, out)
					}
				}
				time.Sleep(100 * time.Millisecond)
				synctest.Wait()
				var callbackCtx context.Context
				select {
				case callbackCtx = <-started:
				default:
					t.Fatal("callback did not enter; after-admission cancel may have succeeded")
				}
				if callbackCtx.Err() != nil {
					t.Fatal("cancel by ID interrupted the admitted callback")
				}
				switch action {
				case "branch":
					h.SetScope("session", "new-branch", dir, true)
				case "workdir":
					h.SetScope("session", "branch", filepath.Join(dir, "new"), true)
				case "revoke":
					h.SetGrant(m.Name, false)
					h.SetGrant(m.Name, true)
				case "close_host":
					h.Close()
				case "reload", "bad_reload":
					if err := r.Reload(t.Context()); (err != nil) != (action == "bad_reload") {
						t.Fatalf("Reload: %v", err)
					}
				case "shutdown":
					if err := r.Shutdown(t.Context()); err != nil {
						t.Fatal(err)
					}
				case "unload":
					r.Close()
				case "timeout":
					time.Sleep(time.Second - time.Nanosecond)
					if callbackCtx.Err() != nil {
						t.Fatal("deadline started before admission")
					}
					time.Sleep(time.Nanosecond)
				}
				synctest.Wait()
				want := context.Canceled
				if action == "timeout" {
					want = context.DeadlineExceeded
				}
				if live, ready := timerCounts(h.scheduler); live != 0 || ready != 0 || callbackCtx.Err() != want || len(started) != 0 {
					t.Fatalf("lifecycle failed: live=%d ready=%d callback=%v extra=%d", live, ready, callbackCtx.Err(), len(started))
				}
				if logs := r.Logs(); len(logs) != 0 {
					t.Fatalf("unexpected callback diagnostics: %q", logs)
				}
			})
		})
	}
}

func TestLuaTimersQueueLimitAndStaleAdmission(t *testing.T) {
	dir, m := makeLuaExt(t, timerTestScript)
	m.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		var runtimes []*LuaRuntime
		defer func() {
			for _, r := range runtimes {
				r.Close()
			}
		}()
		for n := range 5 {
			// Use distinct owner names and disjoint scope snapshots under one clock.
			host := &LuaTimerHost{scheduler: h.scheduler}
			defer host.Close()
			manifest := m
			manifest.Name = fmt.Sprintf("timer-%d", n)
			host.SetGrant(manifest.Name, true)
			host.SetScope(manifest.Name, "branch", dir, true)
			r := startTimerTest(t, host, dir, manifest, LuaOptions{})
			runtimes = append(runtimes, r)
			for range luaTimerOwnerLimit {
				if out := timerInvoke(t, r, "schedule", nil); out["id"] == nil {
					t.Fatalf("schedule within limits: %v", out)
				}
			}
			if out := timerInvoke(t, r, "schedule", nil); out["code"] != "quota_exceeded" {
				t.Fatalf("live owner limit: %v", out)
			}
		}
		for _, r := range runtimes {
			r.mu.Lock()
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		live, ready := timerCounts(h.scheduler)
		// Simulate a dispatcher that obtained a VM slot after queue expiry,
		// before its next sweep. The final admission must recheck the age.
		s := h.scheduler
		s.mu.Lock()
		first, readyJob := s.jobs[1], s.jobs[1] != nil && s.jobs[1].ready
		if readyJob {
			first.due = time.Now().Add(-luaTimerMaxAge)
		}
		s.mu.Unlock()
		job, ctx := s.admit(runtimes[0], 1)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		stale, staleReady := timerCounts(s)
		if job != nil {
			s.deliver(job, 1, ctx)
		} else {
			runtimes[0].mu.Unlock()
		}
		for _, r := range runtimes[1:] {
			r.mu.Unlock()
		}
		if live != luaTimerReadyLimit || ready != luaTimerReadyLimit || !readyJob || job != nil || stale != 0 || staleReady != 0 {
			t.Fatalf("queue: live=%d ready=%d after expiry=%d/%d", live, ready, stale, staleReady)
		}
		for _, r := range runtimes {
			if out := timerInvoke(t, r, "read", nil); out["count"] != float64(0) {
				t.Fatalf("stale job ran: %v", out)
			}
		}
	})
}

func TestLuaTimersCutoverDuringOrdinaryCall(t *testing.T) {
	dir, m := makeLuaExt(t, `
function invoke()
  we.net.request("GET", "https://example.com")
  local id, err = we.session.timer.after(100, function() end)
  return err and err.code or id
end
`)
	m.Permissions[luaTimerPermission] = true
	for _, cutover := range []string{"scope", "grant"} {
		t.Run(cutover, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := timerTestHost()
				defer h.Close()
				h.SetScope("session", "branch", dir, true)
				h.SetGrant(m.Name, true)
				entered := make(chan struct{})
				resume := make(chan struct{})
				r := startTimerTest(t, h, dir, m, LuaOptions{Capabilities: LuaCapabilities{
					NetRequest: func(context.Context, string, string, map[string]any) (any, error) {
						close(entered)
						<-resume
						return nil, nil
					},
				}})
				defer r.Close()
				done := make(chan string, 1)
				go func() {
					v, err := r.Invoke(t.Context(), "schedule", nil)
					if err != nil {
						done <- err.Error()
						return
					}
					done <- string(v)
				}()
				<-entered
				if cutover == "scope" {
					h.SetScope("session", "branch", dir, true)
				} else {
					h.SetGrant(m.Name, false)
					h.SetGrant(m.Name, true)
				}
				close(resume)
				if got := <-done; got != `"unavailable"` {
					t.Fatalf("stale invocation scheduled work in the new scope: %s", got)
				}
			})
		})
	}
}

func TestLuaTimersQuotaWindows(t *testing.T) {
	// Exercise quota boundaries without constructing hundreds of Lua closures.
	now := time.Now()
	s := &luaTimerScheduler{now: func() time.Time { return now }, running: true}
	ctx := t.Context()
	var hosts []*LuaTimerHost
	for i := range 20 {
		h := &LuaTimerHost{scheduler: s}
		h.SetGrant("timer", true)
		h.SetScope(fmt.Sprintf("session-%d", i/4), "branch", "/scope", true)
		hosts = append(hosts, h)
	}
	r := func(i int) *LuaRuntime {
		vm := &LuaRuntime{timerOwner: luaTimerOwner{hosts[i], "timer"}, timerEnabled: true}
		vm.mu.timers = s
		vm.bindTimerCall()
		return vm
	}
	post := func(vm *LuaRuntime, want string) {
		t.Helper()
		if _, code := s.after(vm, ctx, time.Hour, nil); code != want {
			t.Fatalf("schedule = %q, want %q", code, want)
		}
	}
	for i := range 8 {
		vm := r(i)
		for range luaTimerOwnerLimit {
			post(vm, "")
		}
	}
	post(r(8), "quota_exceeded") // Process rate, only 128 live.
	now = now.Add(time.Second)
	for i := 8; i < 16; i++ {
		vm := r(i)
		for range luaTimerOwnerLimit {
			post(vm, "")
		}
	}
	now = now.Add(time.Second)
	post(r(16), "quota_exceeded") // Process live, rate window has elapsed.
	hosts[4].Close()
	hosts[0].SetGrant("extra", true)
	vm := r(0)
	vm.timerOwner.name = "extra"
	vm.bindTimerCall()
	post(vm, "quota_exceeded") // Same session even across hosts.
	hosts[1].Close()
	hosts[0].SetScope("reopened", "branch", "/scope", true)
	vm = r(0)
	for range luaTimerOwnerLimit {
		post(vm, "")
	}
	hosts[0].SetScope("reopened", "new-branch", "/scope", true)
	post(r(0), "quota_exceeded") // Owner rate survives replacement VM and branch.
	now = now.Add(time.Second)
	post(r(0), "")
}

func TestLuaTimersDeferForShortcutWait(t *testing.T) {
	dir, m := makeLuaExt(t, timerTestScript)
	m.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m.Name, true)
		h.SetScope("session", "branch", dir, true)
		r := startTimerTest(t, h, dir, m, LuaOptions{})
		defer r.Close()
		raw := timerInvoke(t, r, "schedule", nil)["id"]
		id, ok := raw.(string)
		if !ok {
			t.Fatalf("timer id: %v", raw)
		}
		// The shortcut wins the next admission race; the ready timer waits and
		// the bounded shortcut still gets a plain VM lock without a queue.
		r.shortcutWaiting.Store(true)
		time.Sleep(luaTimerTimeout + 10*time.Millisecond)
		synctest.Wait()
		if got := h.scheduler.tryVM(parseLuaTimerID(id)); got != nil {
			got.mu.Unlock()
			t.Fatal("timer admission overtook waiting shortcut")
		}
		if !r.mu.TryLock() {
			t.Fatal("shortcut did not get the deferred VM slot")
		}
		r.shortcutWaiting.Store(false)
		r.mu.Unlock()
	})
}

func TestLuaTimersSelfSchedulingIsBounded(t *testing.T) {
	dir, m := makeLuaExt(t, `
local timer = we.session.timer
local fired, rejected = 0, nil
local function fire()
  fired = fired + 1
  local id, err = timer.after(100, function() end)
  assert(id == nil)
  rejected = err.code
end
function invoke(name)
  if name == "read" then return {fired=fired, rejected=rejected} end
  local id, err = timer.after(100, fire)
  return {id=id, code=err and err.code}
end
`)
	m.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m.Name, true)
		h.SetScope("session", "branch", dir, true)
		r := startTimerTest(t, h, dir, m, LuaOptions{})
		defer r.Close()
		for range luaTimerOwnerLimit {
			if out := timerInvoke(t, r, "schedule", nil); out["id"] == nil {
				t.Fatalf("schedule: %v", out)
			}
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		if out := timerInvoke(t, r, "read", nil); out["fired"] != float64(luaTimerOwnerLimit) || out["rejected"] != "quota_exceeded" {
			t.Fatalf("self-scheduling: %v", out)
		}
		if live, ready := timerCounts(h.scheduler); live != 0 || ready != 0 {
			t.Fatalf("quota retained after callback exit: %d/%d", live, ready)
		}
	})
}

func TestLuaTimersCannotResumeCapturedCoroutine(t *testing.T) {
	dir, m := makeLuaExt(t, `
local wrap, resume = coroutine.wrap, coroutine.resume
local thread = coroutine.create(function() error("coroutine ran") end)
local wrapped = wrap(function() error("wrapped coroutine ran") end)
local rejected = false
function invoke(name)
  if name == "read" then return {rejected=rejected} end
  local id = we.session.timer.after(100, function()
    local a, aerr = pcall(resume, thread)
    local b, berr = pcall(wrapped)
    rejected = not a and not b and string.find(aerr, "unavailable") ~= nil
      and string.find(berr, "unavailable") ~= nil
  end)
  return {id=id}
end
`)
	m.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m.Name, true)
		h.SetScope("session", "branch", dir, true)
		r := startTimerTest(t, h, dir, m, LuaOptions{})
		defer r.Close()
		if out := timerInvoke(t, r, "schedule", nil); out["id"] == nil {
			t.Fatalf("schedule: %v", out)
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		if out := timerInvoke(t, r, "read", nil); out["rejected"] != true {
			t.Fatalf("timer used coroutine context: %v", out)
		}
	})
}

// EOF: "lua_timers_test.go"
