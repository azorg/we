// File: "lua_jobs.go"

package ext

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

const (
	taskLifetime     = 5 * time.Minute
	taskRetention    = time.Minute
	taskOwnerLimit   = 4
	taskHostLimit    = 16
	taskProcessLimit = 32
)

// Policy reads may outlive their callers on slow filesystems. Never let an
// unresponsive store hold the VM or cutover indefinitely, or grow workers.
var taskPolicySlots = make(chan struct{}, 2*taskProcessLimit)

func checkTaskGrant(parent context.Context, verify func(string) string, dir string) string {
	ctx, cancel := context.WithTimeout(parent, 500*time.Millisecond)
	defer cancel()
	select {
	case taskPolicySlots <- struct{}{}:
	default:
		return ""
	}
	answer := make(chan string, 1)
	go func() {
		defer func() { <-taskPolicySlots }()
		defer func() {
			if recover() != nil {
				answer <- ""
			}
		}()
		answer <- verify(dir)
	}()
	select {
	case id := <-answer:
		return id
	case <-ctx.Done():
		return ""
	}
}

// A slow reader loses preview data, never the final response.
type taskStream struct {
	mu        sync.Mutex
	text      strings.Builder
	limit     int
	truncated bool
}

func (p *taskStream) append(text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.truncated {
		return
	}
	if !utf8.ValidString(text) || len(text) > p.limit-p.text.Len() {
		p.truncated = true
		return
	}
	p.text.WriteString(text)
}

func (p *taskStream) read() (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	text := p.text.String()
	p.text.Reset()
	return text, p.truncated
}

type taskRunner func(context.Context, string) (map[string]any, error)

// Only the scheduler lock protects task state. Workers never enter the VM.
type luaTask struct {
	pipes      *processPipes
	reserved   bool
	preview    *taskStream
	ctx        context.Context
	owner      luaTimerOwner
	rt         *LuaRuntime
	scope      *luaTimerScope
	grant      string
	cancel     context.CancelFunc
	done       chan struct{}
	status     string
	value      map[string]any
	discarded  bool
	cancelling bool
	finished   bool
	expiry     *time.Timer
}

func (s *luaTimerScheduler) discardTask(id string, j *luaTask) {
	j.discarded = true
	j.cancel()
	if j.status != "running" {
		if j.expiry != nil {
			j.expiry.Stop()
		}
		delete(s.tasks, id)
	}
}

// taskAccess returns with the scheduler lock held on success only.
func (r *LuaRuntime) taskAccess() (*luaTimerScheduler, *luaTimerScope, string, string) {
	if r.opts.TaskGrant == nil || r.man.Permissions["session-tasks"] != true || r.timerRestricted {
		return nil, nil, "", "permission_denied"
	}
	s := r.mu.timers
	scope := r.timerCall.scope
	if s == nil || scope == nil || r.L.Context() == nil || r.L.Context().Err() != nil || !r.timerBoundary(r.L.Context()) {
		return nil, nil, "", "unavailable"
	}
	grant := checkTaskGrant(r.L.Context(), r.opts.TaskGrant, scope.workdir)
	s.mu.Lock()
	if r.timerOwner.host.scope != scope || !r.timerEnabled || r.timerOwner.host.closed || r.L.Context().Err() != nil {
		s.mu.Unlock()
		return nil, nil, "", "unavailable"
	}
	for id, j := range s.tasks {
		if j.rt == r && j.grant != grant {
			s.discardTask(id, j)
		}
	}
	if !r.timerOwner.host.trusted || grant == "" {
		s.mu.Unlock()
		return nil, nil, "", "permission_denied"
	}
	return s, scope, grant, ""
}

func (r *LuaRuntime) luaTaskStart(L *lua.LState) int {
	name := strings.TrimSpace(L.CheckString(1))
	if L.Get(1).Type() != lua.LTString || name == "" || len(name) > 4096 || !permissionAllowsName(r.man.Permissions, "exec", name) {
		L.RaiseError("permission denied: exec.start")
		return 0
	}
	limit := min(r.opts.MaxResultBytes, 1<<20)
	args := captureArgs(L, limit)
	opts := parseCaptureOptions(L, limit, taskLifetime, true)
	if opts.pipes != nil && runtime.GOOS != "linux" {
		return luaTimerResult(L, lua.LNil, "unavailable")
	}
	if opts.timeout <= 0 {
		L.RaiseError("exec.start: expected positive timeout")
		return 0
	}
	for _, entry := range opts.env {
		if len(entry) > limit {
			L.RaiseError("exec.start: environment too large")
			return 0
		}
	}
	run := func(ctx context.Context, dir string) (map[string]any, error) {
		cmd, out, stderr, start, err := executeLuaCommand(ctx, dir, name, args, opts, limit, true)
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			return nil, err
		}
		return map[string]any{"stdout": out.text.String(), "stderr": stderr.text.String(), "exit_code": cmd.ProcessState.ExitCode(), "stdout_truncated": out.truncated, "stderr_truncated": stderr.truncated, "timed_out": false, "duration_ms": time.Since(start).Milliseconds()}, nil
	}
	n := r.startTask(L, opts.timeout, nil, opts.pipes, run)
	if call := r.editorCall; call != nil && n == 1 && opts.pipes == nil {
		if call.processes == nil {
			call.processes = map[string]bool{}
		}
		call.processes[L.Get(-1).String()] = true
	}
	return n
}

// Validate the shape before luaToGo expands shared subtrees. Charge every
// occurrence, not only distinct objects, and reject cycles and opaque values.
func taskInput(L *lua.LState, limit int) {
	var visit func(lua.LValue, int)
	visit = func(v lua.LValue, depth int) {
		limit--
		if limit < 0 || depth > maxLuaDepth {
			L.RaiseError("task: input exceeds limit")
			return
		}
		switch x := v.(type) {
		case lua.LString:
			limit -= len(x)
			if limit < 0 {
				L.RaiseError("task: input exceeds limit")
			}
		case lua.LNumber, lua.LBool:
		case *lua.LTable:
			x.ForEach(func(k, v lua.LValue) { visit(k, depth+1); visit(v, depth+1) })
		default:
			L.RaiseError("task: expected JSON data")
		}
	}
	for i := 1; i <= L.GetTop(); i++ {
		visit(L.Get(i), 0)
	}
}

func (r *LuaRuntime) luaHTTPTask(L *lua.LState) int {
	if L.GetTop() != 1 || L.Get(1).Type() != lua.LTTable {
		L.RaiseError("net.requestAsync: expected options")
		return 0
	}
	call := r.opts.Capabilities.NetRequest
	limit := min(r.opts.MaxResultBytes, 1<<20)
	taskInput(L, limit)
	method, raw, opts, err := luaNetRequest(L)
	u, parseErr := url.Parse(raw)
	if err != nil || parseErr != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || !permissionAllowsHost(r.man.Permissions, "net", u.Hostname()) || call == nil {
		L.RaiseError("net.requestAsync: invalid or unauthorized request")
		return 0
	}
	return r.startRequest(L, limit, []any{method, raw, opts}, opts, nil, func(ctx context.Context) (any, error) { return call(ctx, method, raw, opts) })
}

func (r *LuaRuntime) luaModelTask(L *lua.LState, stream bool) int {
	call := r.opts.Capabilities.ModelComplete
	var preview *taskStream
	if stream {
		send := r.opts.Capabilities.ModelStream
		if send == nil {
			L.RaiseError("model.stream: unavailable")
			return 0
		}
		preview = &taskStream{limit: min(r.opts.MaxResultBytes, 64<<10)}
		call = func(ctx context.Context, messages []any, opts map[string]any) (any, error) {
			return send(ctx, messages, opts, preview.append)
		}
	}
	if !permissionGranted(r.man.Permissions, "model") || call == nil {
		L.RaiseError("model.completeAsync: unavailable or denied")
		return 0
	}
	if L.GetTop() != 2 {
		L.RaiseError("model.completeAsync: expected messages and options")
		return 0
	}
	limit := min(r.opts.MaxResultBytes, 1<<20)
	taskInput(L, limit)
	messages, _ := luaToGo(L.Get(1), 0).([]any)
	opts := luaTableToMap(L.Get(2))
	ref, _ := opts["model"].(string)
	if len(messages) == 0 || strings.TrimSpace(ref) == "" {
		L.RaiseError("model.completeAsync: messages and explicit model required")
		return 0
	}
	return r.startRequest(L, limit, []any{messages, opts}, opts, preview, func(ctx context.Context) (any, error) { return call(ctx, messages, opts) })
}

func (r *LuaRuntime) startRequest(L *lua.LState, limit int, input []any, opts map[string]any, preview *taskStream, call func(context.Context) (any, error)) int {
	timeout := taskLifetime
	if ms, exists := opts["timeout_ms"]; exists {
		n, ok := ms.(float64)
		if !ok || n < 1 || n > float64(taskLifetime.Milliseconds()) || n != float64(int(n)) {
			L.RaiseError("task: invalid timeout_ms")
			return 0
		}
		timeout = time.Duration(n) * time.Millisecond
	}
	if data, err := json.Marshal(input); err != nil || len(data) > limit {
		L.RaiseError("task: invalid or oversized input")
		return 0
	}
	return r.startTask(L, timeout, preview, nil, func(ctx context.Context, _ string) (map[string]any, error) {
		raw, err := call(ctx)
		if err != nil {
			return nil, err
		}
		value, ok := raw.(map[string]any)
		if !ok || value == nil {
			return nil, errors.New("invalid task response")
		}
		if data, err := json.Marshal(value); err != nil || len(data) > limit {
			return nil, errors.New("invalid or oversized task response")
		}
		return value, nil
	})
}

func (r *LuaRuntime) startTask(L *lua.LState, timeout time.Duration, preview *taskStream, pipes *processPipes, run taskRunner) int {
	id := rand.Text()
	s, scope, grant, code := r.taskAccess()
	if code != "" {
		return luaTimerResult(L, lua.LNil, code)
	}
	owned, hosted := 0, 0
	for _, j := range s.tasks {
		if j.owner == r.timerOwner {
			owned++
		}
		if j.owner.host == r.timerOwner.host {
			hosted++
		}
	}
	if owned >= taskOwnerLimit || hosted >= taskHostLimit || len(s.tasks) >= taskProcessLimit {
		s.mu.Unlock()
		return luaTimerResult(L, lua.LNil, "quota_exceeded")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	j := &luaTask{ctx: ctx, pipes: pipes, preview: preview, owner: r.timerOwner, rt: r, scope: scope, grant: grant, cancel: cancel, done: make(chan struct{}), status: "running"}
	if s.tasks == nil {
		s.tasks = make(map[string]*luaTask)
	}
	s.tasks[id] = j
	s.mu.Unlock()
	go s.runTask(ctx, id, j, r.opts.TaskGrant, run)
	return luaTimerResult(L, lua.LString(id), "")
}

// Isolate host panics without retaining exception text in a Lua result.
func guardedTaskRun(ctx context.Context, dir string, run taskRunner) (value map[string]any, err error) {
	defer func() {
		if recover() != nil {
			value = nil
			err = errors.New("task callback failed")
		}
	}()
	return run(ctx, dir)
}

func (s *luaTimerScheduler) runTask(ctx context.Context, id string, j *luaTask, check func(string) string, run taskRunner) {
	defer close(j.done)
	defer j.cancel()
	// The worker snapshots the outcome before any potentially slow policy I/O.
	var value map[string]any
	var status string
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if checkTaskGrant(ctx, check, j.scope.workdir) != j.grant && ctx.Err() == nil {
			return
		}
		var err error
		if ctx.Err() == nil {
			value, err = guardedTaskRun(ctx, j.scope.workdir, run)
		}
		s.mu.Lock()
		j.finished = true
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			status = "timed_out"
		case ctx.Err() != nil:
			status = "cancelled"
		case err != nil:
			status = "failed"
		default:
			status = "completed"
		}
		if status != "completed" && j.preview != nil {
			j.preview.read()
		}
		s.mu.Unlock()
	}()
	tick := time.NewTicker(luaTimerPolicyPoll)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if checkTaskGrant(ctx, check, j.scope.workdir) != j.grant && ctx.Err() == nil {
				s.mu.Lock()
				s.discardTask(id, j)
				s.mu.Unlock()
			}
		case <-finished:
			// A cancelled task still needs an authorized terminal status.
			valid := status != "" && checkTaskGrant(context.WithoutCancel(ctx), check, j.scope.workdir) == j.grant
			s.mu.Lock()
			defer s.mu.Unlock()
			if j.discarded || !valid {
				delete(s.tasks, id)
				return
			}
			j.status = status
			if status == "completed" {
				j.value = value
			}
			j.expiry = time.AfterFunc(taskRetention, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.tasks[id] == j {
					delete(s.tasks, id)
				}
			})
			return
		}
	}
}

func (r *LuaRuntime) luaTaskOp(L *lua.LState, op string) int {
	raw, ok := L.Get(1).(lua.LString)
	arity := 1
	if op == "write" {
		arity = 2
		data, valid := L.Get(2).(lua.LString)
		if !valid || len(data) == 0 || len(data) > min(pipeWriteLimit, r.opts.MaxResultBytes) {
			return luaTimerResult(L, lua.LNil, "invalid_argument")
		}
	}
	if !ok || L.GetTop() != arity || len(raw) == 0 || len(raw) > 64 {
		return luaTimerResult(L, lua.LNil, "invalid_argument")
	}
	id := string(raw)
	s, scope, _, code := r.taskAccess()
	if code != "" {
		return luaTimerResult(L, lua.LNil, code)
	}
	j := s.tasks[id]
	if j == nil || j.rt != r || j.scope != scope || j.discarded {
		s.mu.Unlock()
		return luaTimerResult(L, lua.LNil, "not_found")
	}
	if op == "write" || op == "closeInput" || op == "readError" || (op == "read" && j.pipes != nil) {
		value, reason := pipeOperation(j, op, L.Get(2).String())
		s.mu.Unlock()
		return luaTimerResult(L, goToLua(L, value, 0), reason)
	}
	status := j.status
	switch op {
	case "read":
		if j.preview == nil {
			s.mu.Unlock()
			return luaTimerResult(L, lua.LNil, "not_stream")
		}
		text, truncated := j.preview.read()
		if status != "completed" && (status != "running" || j.cancelling || j.ctx.Err() != nil) {
			text = ""
		}
		s.mu.Unlock()
		return luaTimerResult(L, goToLua(L, map[string]any{"text": text, "truncated": truncated, "status": status}, 0), "")
	case "status":
		s.mu.Unlock()
		return luaTimerResult(L, lua.LString(status), "")
	case "cancel":
		requested := status == "running" && !j.cancelling && !j.finished && j.ctx.Err() == nil
		if requested {
			j.cancel()
			j.cancelling = true
		}
		s.mu.Unlock()
		return luaTimerResult(L, lua.LBool(requested), "")
	default:
		if j.reserved {
			s.mu.Unlock()
			return luaTimerResult(L, lua.LNil, "reserved")
		}
		if status == "running" {
			s.mu.Unlock()
			return luaTimerResult(L, lua.LNil, "pending")
		}
		j.expiry.Stop()
		delete(s.tasks, id)
		s.mu.Unlock()
		result := map[string]any{"status": status}
		if j.value != nil {
			result["value"] = j.value
		}
		return luaTimerResult(L, goToLua(L, result, 0), "")
	}
}

// TaskDelivery binds one process result to one invocation. Only the input
// owner may consume it. It holds no Lua values or editor mutation callbacks.
type TaskDelivery struct {
	Done   <-chan struct{}
	Method string
	Cancel func()
	Take   func(context.Context) (string, bool)
}

func (r *LuaRuntime) luaTaskDeliver(L *lua.LState) int {
	call := r.editorCall
	id, mode := L.CheckString(1), L.CheckString(2)
	if L.GetTop() != 2 || call == nil || call.commit != nil || !call.processes[id] || call.Grant == nil || call.Recheck == nil || call.Schedule == nil || call.Reserve == nil || !call.Reserve() {
		L.RaiseError("task.deliver: unavailable")
		return 0
	}
	method, permission := "insertEditorText", "editor-write"
	if mode == "submit" {
		method, permission = "submitText", "editor-submit"
	} else if mode != "insert" {
		L.RaiseError("task.deliver: invalid mode")
		return 0
	}
	if r.man.Permissions[permission] != true {
		L.RaiseError("task.deliver: denied")
		return 0
	}
	grant := call.Grant(permission)
	if grant == "" {
		L.RaiseError("task.deliver: denied")
		return 0
	}
	s, scope, taskGrant, code := r.taskAccess()
	if code != "" {
		L.RaiseError("task.deliver: unavailable")
		return 0
	}
	j := s.tasks[id]
	if j == nil || j.rt != r || j.scope != scope || j.discarded || j.cancelling || j.reserved {
		s.mu.Unlock()
		L.RaiseError("task.deliver: unavailable")
		return 0
	}
	j.reserved = true
	s.mu.Unlock()
	verify, recheck := r.opts.TaskGrant, call.Recheck
	discard := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.tasks[id] == j {
			s.discardTask(id, j)
		}
	}
	delivery := TaskDelivery{Done: j.done, Method: method, Cancel: discard, Take: func(ctx context.Context) (string, bool) {
		if checkTaskGrant(ctx, verify, scope.workdir) != taskGrant || recheck(ctx, permission) != grant {
			discard()
			return "", false
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.tasks[id] != j || j.discarded || j.status != "completed" || j.owner.host.scope != scope || ctx.Err() != nil {
			return "", false
		}
		j.expiry.Stop()
		delete(s.tasks, id)
		text, ok := j.value["stdout"].(string)
		if !ok || j.value["exit_code"] != 0 || j.value["stdout_truncated"] != false || j.value["stderr_truncated"] != false || len(text) > 64<<10 || strings.TrimSpace(text) == "" {
			return "", false
		}
		return text, true
	}}
	call.permission, call.grant, call.rollback = permission, grant, discard
	call.commit = func() { call.Schedule(delivery) }
	L.Push(lua.LTrue)
	return 1
}

// EOF: "lua_jobs.go"
