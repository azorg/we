// File: "lua_exec.go"

package ext

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// Both pipes drain continuously but share one retention budget.
type captureBudget struct {
	mu   sync.Mutex
	left int
}

type captureStream struct {
	budget    *captureBudget
	text      strings.Builder
	truncated bool
}

func (w *captureStream) Write(p []byte) (int, error) {
	w.budget.mu.Lock()
	defer w.budget.mu.Unlock()
	n := min(len(p), w.budget.left)
	w.text.Write(p[:n])
	w.budget.left -= n
	w.truncated = w.truncated || n < len(p)
	return len(p), nil
}

func luaMilliseconds(L *lua.LState, v lua.LValue) time.Duration {
	n, ok := v.(lua.LNumber)
	if !ok || n < 0 || n > lua.LNumber(math.MaxInt64/int64(time.Millisecond)) || float64(n) != math.Trunc(float64(n)) {
		L.RaiseError("expected non-negative integer milliseconds")
	}
	return time.Duration(n) * time.Millisecond
}

func (r *LuaRuntime) installExecTime(we *lua.LTable) {
	L := r.L
	start := time.Now()
	clock := L.NewTable()
	setLuaFields(clock, map[string]lua.LValue{
		"unix_ms":      L.NewFunction(func(L *lua.LState) int { L.Push(lua.LNumber(time.Now().UnixMilli())); return 1 }),
		"monotonic_ms": L.NewFunction(func(L *lua.LState) int { L.Push(lua.LNumber(time.Since(start).Milliseconds())); return 1 }),
		"sleep_ms": L.NewFunction(func(L *lua.LState) int {
			d := luaMilliseconds(L, L.Get(1))
			timer := time.NewTimer(d)
			defer timer.Stop()
			ctx := r.L.Context()
			select {
			case <-timer.C:
			case <-ctx.Done():
				L.RaiseError("sleep_ms: %v", ctx.Err())
			}
			return 0
		}),
	})
	we.RawSetString("time", clock)
	taskTable := L.NewTable()
	we.RawSetString("task", taskTable)
	setLuaFields(taskTable, map[string]lua.LValue{
		"deliver":    L.NewFunction(r.luaTaskDeliver),
		"write":      L.NewFunction(func(L *lua.LState) int { return r.luaTaskOp(L, "write") }),
		"readError":  L.NewFunction(func(L *lua.LState) int { return r.luaTaskOp(L, "readError") }),
		"closeInput": L.NewFunction(func(L *lua.LState) int { return r.luaTaskOp(L, "closeInput") }),
		"read":       L.NewFunction(func(L *lua.LState) int { return r.luaTaskOp(L, "read") }),
		"status":     L.NewFunction(func(L *lua.LState) int { return r.luaTaskOp(L, "status") }),
		"cancel":     L.NewFunction(func(L *lua.LState) int { return r.luaTaskOp(L, "cancel") }),
		"result":     L.NewFunction(func(L *lua.LState) int { return r.luaTaskOp(L, "result") }),
	})
	setLuaFields(we.RawGetString("exec").(*lua.LTable), map[string]lua.LValue{
		"run":     L.NewFunction(func(L *lua.LState) int { return r.luaExec(L, false) }),
		"start":   L.NewFunction(r.luaTaskStart),
		"capture": L.NewFunction(func(L *lua.LState) int { return r.luaExec(L, true) }),
	})
}

func captureArgs(L *lua.LState, limit int) []string {
	t := L.CheckTable(2)
	count := 0
	t.ForEach(func(k, v lua.LValue) {
		index, ok := k.(lua.LNumber)
		if !ok || index < 1 || float64(index) != math.Trunc(float64(index)) || v.Type() != lua.LTString {
			L.RaiseError("capture: expected a list of strings")
		}
		limit -= len(v.String()) + 1
		if limit < 0 {
			L.RaiseError("capture: argument list too large")
		}
		count++
	})
	args := make([]string, count)
	for i := range args {
		v, ok := t.RawGetInt(i + 1).(lua.LString)
		if !ok || strings.ContainsRune(string(v), 0) {
			L.RaiseError("capture: invalid argument list")
		}
		args[i] = string(v)
	}
	return args
}

type captureOptions struct {
	pipes   *processPipes
	stdin   string
	env     []string
	timeout time.Duration
}

func parseCaptureOptions(L *lua.LState, limit int, timeout time.Duration, async bool) captureOptions {
	opts := captureOptions{timeout: timeout}
	if L.GetTop() > 3 {
		L.RaiseError("capture: too many arguments")
	}
	if L.Get(3) == lua.LNil {
		return opts
	}
	table := L.CheckTable(3)
	table.ForEach(func(k, v lua.LValue) {
		switch k {
		case lua.LString("interactive"):
			b, ok := v.(lua.LBool)
			if !async || !ok || (bool(b) && table.RawGetString("stdin") != lua.LNil) {
				L.RaiseError("exec.start: invalid interactive option")
				return
			}
			if b {
				opts.pipes = newProcessPipes(limit)
			}
		case lua.LString("stdin"):
			s, ok := v.(lua.LString)
			if !ok || len(s) > limit {
				L.RaiseError("capture: invalid or oversized stdin")
			}
			opts.stdin = string(s)
		case lua.LString("timeout_ms"):
			opts.timeout = min(timeout, luaMilliseconds(L, v))
		case lua.LString("env"):
			env, ok := v.(*lua.LTable)
			if !ok {
				L.RaiseError("capture: invalid environment")
			}
			env.ForEach(func(key, value lua.LValue) {
				switch key {
				case lua.LString("LANG"), lua.LString("LC_ALL"), lua.LString("TZ"):
				default:
					L.RaiseError("capture: environment key denied")
				}
				s, ok := value.(lua.LString)
				if !ok || strings.ContainsRune(string(s), 0) {
					L.RaiseError("capture: invalid environment value")
				}
				opts.env = append(opts.env, key.String()+"="+string(s))
			})
		default:
			L.RaiseError("capture: unknown option")
		}
	})
	return opts
}

func (r *LuaRuntime) luaExec(L *lua.LState, capture bool) int {
	if capture && L.Get(1).Type() != lua.LTString {
		L.RaiseError("capture: expected a command name")
	}
	name := strings.TrimSpace(L.CheckString(1))
	if name == "" || !permissionAllowsName(r.man.Permissions, "exec", name) {
		if capture {
			L.RaiseError("permission denied: exec.capture")
		} else {
			L.RaiseError("permission denied: exec.run(%s)", name)
		}
		return 0
	}
	opts := captureOptions{timeout: r.opts.Timeout}
	var args []string
	if capture {
		args = captureArgs(L, r.opts.MaxResultBytes)
		opts = parseCaptureOptions(L, r.opts.MaxResultBytes, r.opts.Timeout, false)
	} else if items, ok := luaToGo(L.Get(2), 0).([]any); ok {
		for _, item := range items {
			args = append(args, fmt.Sprint(item))
		}
	}
	parent := r.L.Context()
	ctx, cancel := context.WithTimeout(parent, opts.timeout)
	defer cancel()
	cmd, stdout, stderr, start, err := executeLuaCommand(ctx, r.workDir(), name, args, opts, r.opts.MaxResultBytes, capture)
	if !capture {
		if err != nil {
			L.RaiseError("exec.run: %v: %s", err, strings.TrimSpace(stdout.text.String()))
			return 0
		}
		L.Push(lua.LString(stdout.text.String()))
		return 1
	}
	if parent.Err() != nil {
		L.RaiseError("capture: %v", parent.Err())
		return 0
	}
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	var exit *exec.ExitError
	if err != nil && !timedOut && !errors.As(err, &exit) {
		L.RaiseError("capture: process failed to start or finish")
		return 0
	}
	code := -1
	if !timedOut {
		code = cmd.ProcessState.ExitCode()
	}
	L.Push(goToLua(L, map[string]any{
		"exit_code": code, "stdout": stdout.text.String(), "stderr": stderr.text.String(),
		"stdout_truncated": stdout.truncated, "stderr_truncated": stderr.truncated,
		"timed_out": timedOut, "duration_ms": time.Since(start).Milliseconds(),
	}, 0))
	return 1
}

func executeLuaCommand(ctx context.Context, dir, name string, args []string, opts captureOptions, limit int, capture bool) (*exec.Cmd, *captureStream, *captureStream, time.Time, error) {
	// #nosec G204 -- Lua exec permission runs the configured command without a shell
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/bin:/usr/bin:/bin"
	}
	cmd.Env = append([]string{"PATH=" + path, "HOME=/tmp", "TMPDIR=/tmp", "LANG=C.UTF-8"}, opts.env...)
	if opts.stdin != "" {
		cmd.Stdin = strings.NewReader(opts.stdin)
	}
	configureLuaProcess(cmd)
	cmd.WaitDelay = luaPipeGrace
	budget := &captureBudget{left: limit}
	stdout, stderr := &captureStream{budget: budget}, &captureStream{budget: budget}
	cmd.Stdout = stdout
	cmd.Stderr = stdout
	if capture {
		cmd.Stderr = stderr
	}
	start := time.Now()
	var err error
	if opts.pipes != nil {
		err = opts.pipes.run(ctx, cmd, stdout, stderr)
	} else {
		err = cmd.Run()
	}
	return cmd, stdout, stderr, start, err
}

// EOF: "lua_exec.go"
