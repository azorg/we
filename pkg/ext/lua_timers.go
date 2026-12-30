// File: "lua_timers.go"

package ext

import (
	"context"
	"crypto/rand"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	luaTimerPermission   = "session-timers"
	luaTimerOwnerLimit   = 16
	luaTimerSessionLimit = 64
	luaTimerProcessLimit = 256
	luaTimerReadyLimit   = 64
	luaTimerProcessRate  = 128
	luaTimerMaxAge       = 2 * time.Second
	luaTimerTimeout      = time.Second
	luaTimerPolicyPoll   = 50 * time.Millisecond
)

// LuaTimerHost is the explicit host-side timer authority. Its zero value has
// neither a live scope nor grants. Use one instance per host, not per Lua VM.
// Before mutating live host state, clear the scope; publish the new scope only
// when the session, branch, workspace and capability sinks are ready. Canceling
// a callback does not roll back its effects. Hosts must fence their capability
// sinks against stale session state and honor callback cancellation. A name grant
// must be bound by the host to a verified, unambiguous extension identity.
type LuaTimerHost struct {
	scheduler *luaTimerScheduler // Immutable; nil selects the process scheduler.
	closed    bool
	scope     *luaTimerScope
	trusted   bool
	grants    map[string]*luaTimerGrant
}

// The token must have nonzero size so different grants have distinct addresses.
type luaTimerGrant struct{ _ byte }

type luaTimerScope struct {
	session, branch, workdir string
}

// SetScope replaces the live scope and invalidates all previous work, even
// when reopening the same session or branch. Empty fields clear the scope.
// It cancels and drains previously admitted callbacks. Do not call it from
// those callbacks or while holding a lock needed by their capability sinks.
func (h *LuaTimerHost) SetScope(sessionID, branch, workdir string, trusted bool) {
	s := h.timers()
	s.mu.Lock()
	var running []<-chan struct{}
	if !h.closed {
		if sessionID == "" || branch == "" || workdir == "" {
			h.scope = nil
		} else {
			h.scope = &luaTimerScope{sessionID, branch, workdir}
		}
		h.trusted = trusted
		running = s.invalidate(h, "", nil)
	}
	s.mu.Unlock()
	waitLuaTimers(running)
}

// SetGrant changes the explicit grant for a manifest name. Revocation cancels
// pending and executing work and cannot be undone for already scheduled timers.
func (h *LuaTimerHost) SetGrant(name string, allowed bool) {
	s := h.timers()
	s.mu.Lock()
	defer s.mu.Unlock()
	if h.closed || name == "" {
		return
	}
	if allowed {
		if h.grants == nil {
			h.grants = make(map[string]*luaTimerGrant)
		}
		if h.grants[name] == nil {
			h.grants[name] = new(luaTimerGrant)
		}
	} else {
		delete(h.grants, name)
		s.invalidate(h, name, nil)
	}
}

// Close permanently stops scheduling and cancels and drains admitted callbacks.
// It has the same calling restrictions as SetScope.
func (h *LuaTimerHost) Close() {
	s := h.timers()
	s.mu.Lock()
	h.closed = true
	h.scope = nil
	h.grants = nil
	running := s.invalidate(h, "", nil)
	s.mu.Unlock()
	waitLuaTimers(running)
}

func waitLuaTimers(running []<-chan struct{}) {
	for _, done := range running {
		<-done
	}
}

// RunningTasks reports whether any session task for the active scope is still
// running. Pending timers alone do not count; a one-shot CLI waits only for
// work already launched for the current presentation.
func (h *LuaTimerHost) RunningTasks() bool {
	s := h.timers()
	s.mu.Lock()
	defer s.mu.Unlock()
	if h.closed || h.scope == nil {
		return false
	}
	for _, t := range s.tasks {
		if t.owner.host == h && t.scope == h.scope && t.status == "running" && !t.discarded {
			return true
		}
	}
	return false
}

func (h *LuaTimerHost) timers() *luaTimerScheduler {
	if h.scheduler != nil {
		return h.scheduler
	}
	return &processLuaTimers
}

type luaVMLock struct {
	sync.Mutex
	timers *luaTimerScheduler
}

func (m *luaVMLock) Unlock() {
	m.Mutex.Unlock()
	if m.timers != nil {
		m.timers.signal()
	}
}

type luaTimerOwner struct {
	host *LuaTimerHost
	name string
}

type luaTimerRate struct {
	owner luaTimerOwner
	at    time.Time
}

type luaTimerCall struct {
	scope *luaTimerScope
	grant *luaTimerGrant
}

type luaTimerContextKey struct{}

type luaTimer struct {
	owner      luaTimerOwner
	rt         *LuaRuntime
	scope      *luaTimerScope
	generation uint64
	due        time.Time
	fn         *lua.LFunction
	grantID    string
	ready      bool
	cancel     context.CancelFunc // Non-nil from final admission until actual VM exit.
	ctx        context.Context
	done       chan struct{}
}

type luaTimerScheduler struct {
	mu    sync.Mutex
	jobs  map[uint64]*luaTimer
	tasks map[string]*luaTask

	// Rate history is bounded process-wide and independent of branch/VM lifetime.
	rates   []luaTimerRate
	seq     uint64
	ready   int // Includes admitted executions.
	workers int // Includes admission checks whose jobs were already invalidated.
	wake    chan struct{}
	running bool
	now     func() time.Time
}

var processLuaTimers = luaTimerScheduler{wake: make(chan struct{}, 1), now: time.Now}

// A process prefix prevents IDs saved by Lua from aliasing new jobs after restart.
var luaTimerIDPrefix = rand.Text() + "-"

func formatLuaTimerID(id uint64) string {
	return luaTimerIDPrefix + strconv.FormatUint(id, 36)
}

func parseLuaTimerID(raw string) uint64 {
	seq, matches := strings.CutPrefix(raw, luaTimerIDPrefix)
	if !matches {
		return 0
	}
	if id, err := strconv.ParseUint(seq, 36, 64); err == nil && strconv.FormatUint(id, 36) == seq {
		return id
	}
	return 0
}

func (s *luaTimerScheduler) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// invalidate is called with the scheduler lock held; executing jobs retain
// their quota until they actually leave Lua. No host callback runs here.
func (s *luaTimerScheduler) invalidate(host *LuaTimerHost, name string, rt *LuaRuntime) []<-chan struct{} {
	var running []<-chan struct{}
	if name == "" {
		for id, job := range s.tasks {
			if job.owner.host == host && (rt == nil || job.rt == rt) {
				s.discardTask(id, job)
				running = append(running, job.done)
			}
		}
	}
	for id, j := range s.jobs {
		if j.owner.host != host || (name != "" && j.owner.name != name) || (rt != nil && j.rt != rt) {
			continue
		}
		if j.cancel != nil {
			j.cancel()
			running = append(running, j.done)
		} else {
			s.remove(id)
		}
	}
	s.signal()
	return running
}

func (s *luaTimerScheduler) remove(id uint64) {
	if s.jobs[id].ready {
		s.ready--
	}
	delete(s.jobs, id)
}

// timerDenial is called under the scheduler lock, without reading Lua state.
func (r *LuaRuntime) timerDenial() string {
	h := r.timerOwner.host
	switch {
	case h.closed || !r.timerEnabled:
		return "unavailable"
	case !h.trusted || h.grants[r.timerOwner.name] == nil:
		return "permission_denied"
	case h.scope == nil || h.scope.session == "" || h.scope.branch == "" || h.scope.workdir == "":
		return "unavailable"
	}
	return ""
}

// bindTimerCall snapshots the authority of the current VM invocation, so an
// ordinary call that straddles a cutover cannot schedule into the new scope.
func (r *LuaRuntime) bindTimerCall() {
	if s := r.mu.timers; s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		h := r.timerOwner.host
		r.timerCall = luaTimerCall{h.scope, h.grants[r.timerOwner.name]}
	}
}

func (r *LuaRuntime) clearTimerCall() {
	r.timerCall = luaTimerCall{}
}

func (r *LuaRuntime) timerCallMatches() bool {
	h := r.timerOwner.host
	return r.timerCall.scope == h.scope && r.timerCall.grant == h.grants[r.timerOwner.name]
}

func (r *LuaRuntime) timerGrantID(scope *luaTimerScope) string {
	if scope == nil {
		return ""
	}
	if r.opts.TimerGrant != nil {
		return r.opts.TimerGrant(scope.workdir)
	}
	return "local"
}

func (s *luaTimerScheduler) after(r *LuaRuntime, ctx context.Context, delay time.Duration, fn *lua.LFunction) (string, string) {
	grantID := r.timerGrantID(r.timerCall.scope)
	s.mu.Lock()
	defer s.mu.Unlock()
	if code := r.timerDenial(); code != "" {
		return "", code
	}
	if ctx.Err() != nil || !r.timerCallMatches() {
		return "", "unavailable"
	}
	if grantID == "" {
		return "", "permission_denied"
	}
	owner, scope := r.timerOwner, r.timerOwner.host.scope
	now := s.now()
	if len(s.jobs) >= luaTimerProcessLimit || s.seq == math.MaxUint64 {
		return "", "quota_exceeded"
	}
	var owned, session int
	for _, j := range s.jobs {
		if j.owner == owner {
			owned++
		}
		if j.scope.session == scope.session {
			session++
		}
	}
	if owned >= luaTimerOwnerLimit || session >= luaTimerSessionLimit {
		return "", "quota_exceeded"
	}
	stale := 0
	for stale < len(s.rates) && now.Sub(s.rates[stale].at) >= time.Second {
		stale++
	}
	s.rates = slices.Delete(s.rates, 0, stale)
	if len(s.rates) >= luaTimerProcessRate {
		return "", "quota_exceeded"
	}
	owned = 0
	for _, rate := range s.rates {
		if rate.owner == owner {
			owned++
		}
	}
	if owned >= luaTimerOwnerLimit {
		return "", "quota_exceeded"
	}
	if s.jobs == nil {
		s.jobs = make(map[uint64]*luaTimer)
	}
	s.seq++
	s.jobs[s.seq] = &luaTimer{owner: owner, rt: r, scope: scope, generation: r.timerGeneration, due: now.Add(delay), fn: fn, grantID: grantID}
	s.rates = append(s.rates, luaTimerRate{owner, now})
	if !s.running {
		s.running = true
		go s.run()
	}
	s.signal()
	return formatLuaTimerID(s.seq), ""
}

func (s *luaTimerScheduler) cancelPending(r *LuaRuntime, ctx context.Context, id uint64) string {
	grantID := r.timerGrantID(r.timerCall.scope)
	s.mu.Lock()
	defer s.mu.Unlock()
	if code := r.timerDenial(); code != "" {
		return code
	}
	if ctx.Err() != nil || !r.timerCallMatches() {
		return "unavailable"
	}
	if grantID == "" {
		return "permission_denied"
	}
	j := s.jobs[id]
	if j == nil || j.rt != r || j.generation != r.timerGeneration || j.scope != r.timerOwner.host.scope || j.grantID != grantID || j.cancel != nil || s.now().Sub(j.due) >= luaTimerMaxAge {
		return "not_pending"
	}
	s.remove(id)
	s.signal()
	return ""
}

// advance has one caller in production (run). It is separate from admission:
// expiration does not grant permission to start Lua, even with an idle VM.
func (s *luaTimerScheduler) advance() ([]uint64, time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var due [luaTimerProcessLimit]uint64
	n := 0
	var next time.Time
	for id, j := range s.jobs {
		if j.cancel != nil {
			continue
		}
		if now.Sub(j.due) >= luaTimerMaxAge {
			s.remove(id)
			continue
		}
		if !now.Before(j.due) {
			due[n] = id
			n++
			continue
		}
		if next.IsZero() || j.due.Before(next) {
			next = j.due
		}
	}
	ids := due[:n]
	slices.SortFunc(ids, func(a, b uint64) int {
		if order := s.jobs[a].due.Compare(s.jobs[b].due); order != 0 {
			return order
		}
		if a < b {
			return -1
		}
		return 1
	})
	ready := ids[:0]
	for _, id := range ids {
		j := s.jobs[id]
		if !j.ready {
			if s.ready >= luaTimerReadyLimit {
				s.remove(id)
				continue
			}
			j.ready = true
			s.ready++
		}
		ready = append(ready, id)
		expires := j.due.Add(luaTimerMaxAge)
		if next.IsZero() || expires.Before(next) {
			next = expires
		}
	}
	if len(s.jobs) == 0 {
		s.running = false
		return nil, time.Time{}, false
	}
	return ready, next, true
}

func (s *luaTimerScheduler) run() {
	for {
		ready, next, live := s.advance()
		if !live {
			return
		}
		for _, id := range ready {
			if r := s.tryVM(id); r != nil {
				s.mu.Lock()
				if s.workers >= luaTimerReadyLimit {
					s.mu.Unlock()
					// Do not signal ourselves when no worker can be started.
					r.mu.Mutex.Unlock()
					break
				}
				s.workers++
				s.mu.Unlock()
				go s.runReady(r, id)
			}
		}
		nextPolicy := s.checkRunningGrants()
		if !nextPolicy.IsZero() && (next.IsZero() || nextPolicy.Before(next)) {
			next = nextPolicy
		}
		if next.IsZero() {
			<-s.wake
			continue
		}
		t := time.NewTimer(next.Sub(s.now()))
		select {
		case <-t.C:
		case <-s.wake:
		}
		t.Stop()
	}
}

// checkRunningGrants cancels context-aware calls which are already blocked
// inside a capability when a live grant is revoked. It never holds a Lua or
// scheduler lock during host policy IO. Admission and capability calls still
// recheck synchronously; the poll is not an authorization cache.
func (s *luaTimerScheduler) checkRunningGrants() time.Time {
	s.mu.Lock()
	var active []*luaTimer
	for _, j := range s.jobs {
		if j.ctx != nil && j.ctx.Err() == nil && j.rt.opts.TimerGrant != nil {
			active = append(active, j)
		}
	}
	s.mu.Unlock()
	var next time.Time
	for _, j := range active {
		if j.rt.timerGrantID(j.scope) != j.grantID {
			j.cancel()
		} else {
			next = s.now().Add(luaTimerPolicyPoll)
		}
	}
	return next
}

func (s *luaTimerScheduler) tryVM(id uint64) *LuaRuntime {
	s.mu.Lock()
	j := s.jobs[id]
	s.mu.Unlock()
	// Interactive cancellation gets priority over a newly admitted callback.
	// Recheck after locking the VM so a shortcut that starts waiting between
	// the first load and TryLock still prevents timer admission.
	if j == nil || j.rt.shortcutWaiting.Load() || !j.rt.mu.TryLock() {
		return nil
	}
	if j.rt.shortcutWaiting.Load() {
		j.rt.mu.Unlock()
		return nil
	}
	return j.rt
}

func (s *luaTimerScheduler) runReady(r *LuaRuntime, id uint64) {
	defer func() {
		s.mu.Lock()
		s.workers--
		s.mu.Unlock()
		s.signal()
	}()
	s.mu.Lock()
	j := s.jobs[id]
	s.mu.Unlock()
	if j != nil {
		if j, ctx := s.admitGrant(r, id, r.timerGrantID(j.scope)); j != nil {
			s.deliver(j, id, ctx)
			return
		}
	}
	r.mu.Unlock()
}

func (s *luaTimerScheduler) admit(r *LuaRuntime, id uint64) (*luaTimer, context.Context) {
	return s.admitGrant(r, id, "local")
}

// admitGrant is the last check with the VM slot held. It never calls back into
// the host. Cancellation and scope changes linearize against this check.
func (s *luaTimerScheduler) admitGrant(r *LuaRuntime, id uint64, grantID string) (*luaTimer, context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || !j.ready || j.cancel != nil {
		return nil, nil
	}
	if r.L == nil || r.timerDenial() != "" || j.generation != r.timerGeneration || j.scope != r.timerOwner.host.scope || j.grantID != grantID || s.now().Sub(j.due) >= luaTimerMaxAge {
		s.remove(id)
		return nil, nil
	}
	base := context.WithValue(context.Background(), luaTimerContextKey{}, j)
	ctx, cancel := context.WithTimeout(base, min(luaTimerTimeout, r.opts.Timeout))
	j.cancel = cancel
	j.ctx = ctx
	j.done = make(chan struct{})
	if r.opts.TimerGrant != nil {
		s.signal()
	}
	return j, ctx
}

func (s *luaTimerScheduler) deliver(j *luaTimer, id uint64, ctx context.Context) {
	r := j.rt
	defer r.mu.Unlock()
	defer func() {
		j.cancel()
		s.mu.Lock()
		s.remove(id)
		close(j.done)
		s.mu.Unlock()
	}()
	r.timerWorkDir = j.scope.workdir
	defer func() { r.timerWorkDir = "" }()
	r.setCallContext(j.scope.session, j.scope.workdir)
	r.ctxTable.RawSetString("timeout_ms", lua.LNumber(min(luaTimerTimeout, r.opts.Timeout).Milliseconds()))
	defer r.ctxTable.RawSetString("timeout_ms", lua.LNumber(r.opts.Timeout.Milliseconds()))
	// Retain the admitted scope, never a new snapshot acquired after cutover.
	r.bindTimerCall()
	r.timerCall.scope = j.scope
	defer r.clearTimerCall()
	if ctx.Err() == nil {
		if _, err := r.callFunction(ctx, j.fn, []lua.LValue{lua.LString(formatLuaTimerID(id))}, 0); err != nil {
			// Callback errors are terminal. Do not include Lua payload in diagnostics.
			return
		}
	}
}

// timerBoundary checks immutable callback authority at the actual host call,
// including through a Lua closure or handle captured in an earlier invocation.
func (r *LuaRuntime) timerBoundary(ctx context.Context) bool {
	if ctx == nil {
		return true
	}
	j, _ := ctx.Value(luaTimerContextKey{}).(*luaTimer)
	if j == nil {
		return true
	}
	if ctx.Err() != nil || r.timerGrantID(j.scope) != j.grantID {
		return false
	}
	s := r.mu.timers
	s.mu.Lock()
	defer s.mu.Unlock()
	return ctx.Err() == nil && j.rt == r && j.scope == r.timerOwner.host.scope && j.generation == r.timerGeneration && r.timerDenial() == ""
}

func (r *LuaRuntime) isTimerCall() bool {
	ctx := r.L.Context()
	return ctx != nil && ctx.Value(luaTimerContextKey{}) != nil
}

// fenceTimerFunctions only walks host-created tables before they reach Lua.
// Wrapping the function itself also covers aliases captured by scripts.
func (r *LuaRuntime) fenceTimerFunctions(t *lua.LTable, recursive, frontendOwned bool) {
	if r.mu.timers == nil {
		return
	}
	t.ForEach(func(_, v lua.LValue) {
		switch x := v.(type) {
		case *lua.LFunction:
			if x.IsG {
				r.fenceTimerFunction(x, frontendOwned)
			}
		case *lua.LTable:
			if recursive {
				r.fenceTimerFunctions(x, true, frontendOwned)
			}
		}
	})
}

func (r *LuaRuntime) fenceTimerFunction(fn *lua.LFunction, frontendOwned bool) {
	call := fn.GFunction
	fn.GFunction = func(L *lua.LState) int {
		if !r.timerBoundary(r.L.Context()) || (frontendOwned && r.opts.TimerFrontendOwned && r.isTimerCall()) {
			L.RaiseError("capability unavailable in timer callback")
			return 0
		}
		return call(L)
	}
}

func (r *LuaRuntime) fenceDeferredTimerFunctions(table *lua.LTable) {
	table.ForEach(func(_, v lua.LValue) { r.fenceDeferredTimerFunction(v) })
}

func (r *LuaRuntime) fenceDeferredTimerFunction(v lua.LValue) {
	fn, ok := v.(*lua.LFunction)
	if r.mu.timers == nil || !ok || !fn.IsG {
		return
	}
	call := fn.GFunction
	fn.GFunction = func(L *lua.LState) int {
		if r.isTimerCall() {
			L.RaiseError("deferred effects unavailable in timer callback")
			return 0
		}
		return call(L)
	}
}

func (r *LuaRuntime) suspendTimers(terminal bool) uint64 {
	s := r.mu.timers
	if s == nil {
		return 0
	}
	s.mu.Lock()
	r.timerGeneration++
	r.timerEnabled = false
	r.timerClosed = r.timerClosed || terminal
	generation := r.timerGeneration
	s.invalidate(r.timerOwner.host, "", r)
	var done []<-chan struct{}
	for _, job := range s.tasks {
		if job.rt == r {
			done = append(done, job.done)
		}
	}
	s.mu.Unlock()
	waitLuaTimers(done)
	return generation
}

func (r *LuaRuntime) currentTimerReload(generation uint64) bool {
	if s := r.mu.timers; s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return !r.timerClosed && r.timerGeneration == generation
	}
	return true
}

func (r *LuaRuntime) resumeTimers(generation uint64) {
	if s := r.mu.timers; s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !r.timerClosed && r.timerGeneration == generation {
			r.timerEnabled = true
		}
	}
}

func luaTimerDelay(v lua.LValue) (time.Duration, bool) {
	n, ok := v.(lua.LNumber)
	if !ok || n < 100 || n > 86_400_000 || float64(n) != math.Trunc(float64(n)) {
		return 0, false
	}
	return time.Duration(n) * time.Millisecond, true
}

func luaTimerResult(L *lua.LState, result lua.LValue, code string) int {
	L.Push(result)
	if code == "" {
		return 1
	}
	err := L.NewTable()
	err.RawSetString("code", lua.LString(code))
	L.Push(err)
	return 2
}

func (r *LuaRuntime) installSessionTimers(sessionTable *lua.LTable) {
	L := r.L
	sessionTimers := L.NewTable()
	sessionTable.RawSetString("timer", sessionTimers)
	setLuaFields(sessionTimers, map[string]lua.LValue{
		"after": L.NewFunction(func(L *lua.LState) int {
			delay, ok := luaTimerDelay(L.Get(1))
			fn, isFunction := L.Get(2).(*lua.LFunction)
			if L.GetTop() != 2 || !ok || !isFunction {
				return luaTimerResult(L, lua.LNil, "invalid_argument")
			}
			if code := r.timerCallDenial(); code != "" {
				return luaTimerResult(L, lua.LNil, code)
			}
			id, code := r.mu.timers.after(r, r.L.Context(), delay, fn)
			if code != "" {
				return luaTimerResult(L, lua.LNil, code)
			}
			return luaTimerResult(L, lua.LString(id), "")
		}),
		"cancel": L.NewFunction(func(L *lua.LState) int {
			raw, ok := L.Get(1).(lua.LString)
			if L.GetTop() != 1 || !ok || len(raw) == 0 || len(raw) > 64 {
				return luaTimerResult(L, lua.LNil, "invalid_argument")
			}
			if code := r.timerCallDenial(); code != "" {
				return luaTimerResult(L, lua.LNil, code)
			}
			code := r.mu.timers.cancelPending(r, r.L.Context(), parseLuaTimerID(string(raw)))
			if code == "not_pending" {
				return luaTimerResult(L, lua.LFalse, code)
			}
			if code != "" {
				return luaTimerResult(L, lua.LNil, code)
			}
			return luaTimerResult(L, lua.LTrue, "")
		}),
	})
}

func (r *LuaRuntime) timerCallDenial() string {
	if !r.timerDeclared || r.timerRestricted {
		return "permission_denied"
	}
	if r.mu.timers == nil || r.L.Context() == nil || !r.timerBoundary(r.L.Context()) {
		return "unavailable"
	}
	return ""
}

// EOF: "lua_timers.go"
