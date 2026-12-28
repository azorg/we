// File: "lua_jobs.go"

package ext

import (
	"context"
	"crypto/rand"
	"errors"
	"os/exec"
	"strings"
	"time"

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
		answer <- verify(dir)
	}()
	select {
	case id := <-answer:
		return id
	case <-ctx.Done():
		return ""
	}
}

type taskRunner func(context.Context, string) (map[string]any, error)

// Only the scheduler lock protects task state. Workers never enter the VM.
type luaTask struct {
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
	opts := parseCaptureOptions(L, limit, taskLifetime)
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
	return r.startTask(L, opts.timeout, run)
}

func (r *LuaRuntime) startTask(L *lua.LState, timeout time.Duration, run taskRunner) int {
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
	j := &luaTask{owner: r.timerOwner, rt: r, scope: scope, grant: grant, cancel: cancel, done: make(chan struct{}), status: "running"}
	if s.tasks == nil {
		s.tasks = make(map[string]*luaTask)
	}
	s.tasks[id] = j
	s.mu.Unlock()
	go s.runTask(ctx, id, j, r.opts.TaskGrant, run)
	return luaTimerResult(L, lua.LString(id), "")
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
			value, err = run(ctx, j.scope.workdir)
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
	if !ok || L.GetTop() != 1 || len(raw) == 0 || len(raw) > 64 {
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
	status := j.status
	switch op {
	case "status":
		s.mu.Unlock()
		return luaTimerResult(L, lua.LString(status), "")
	case "cancel":
		requested := status == "running" && !j.cancelling && !j.finished
		if requested {
			j.cancel()
			j.cancelling = true
		}
		s.mu.Unlock()
		return luaTimerResult(L, lua.LBool(requested), "")
	default:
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

// EOF: "lua_jobs.go"
