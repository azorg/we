// File: "lua_jobs_test.go"

package ext

import (
	"context"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const jobScript = `
function invoke(name,args)
 local v,e
 if name == "start" then
  v,e=we.exec.start(args.program,args.argv,{timeout_ms=args.ms or 2000, stdin=args.input or ""})
 else
  v,e=we.task[name](args.id)
 end
 return {v=v,code=e and e.code}
end`

func TestLuaTasks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux process fixtures")
	}
	dir, m := makeLuaExt(t, jobScript)
	m.Permissions = map[string]any{"session-tasks": true, "exec": []string{"cat", "sleep", "false", "pwd", "missing-task-fixture"}}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("session", "session", dir, true)
	r := startTimerTest(t, h, dir, m, LuaOptions{WorkDir: dir, TaskGrant: func(string) string { return "rule" }})
	defer r.Close()
	start := func(program string, argv []string, ms int) string {
		t.Helper()
		out := timerInvoke(t, r, "start", map[string]any{"program": program, "argv": argv, "input": "пример", "ms": ms})
		if out["code"] != nil {
			t.Fatal(out)
		}
		return out["v"].(string)
	}
	op := func(name, id string) map[string]any { return timerInvoke(t, r, name, map[string]any{"id": id}) }
	result := func(id, status string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			out := op("result", id)
			if out["code"] == "pending" {
				time.Sleep(time.Millisecond)
				continue
			}
			v, ok := out["v"].(map[string]any)
			if !ok || v["status"] != status {
				t.Fatalf("want %s: %v", status, out)
			}
			if op("result", id)["code"] != "not_found" {
				t.Fatal("result delivered twice")
			}
			return v
		}
		t.Fatal("missing result")
		return nil
	}
	id := start("sleep", []string{"10"}, 10000)
	if op("status", id)["v"] != "running" || op("result", id)["code"] != "pending" {
		t.Fatal("process blocked VM")
	}
	if op("cancel", id)["v"] != true || op("cancel", id)["v"] != false {
		t.Fatal("cancel not idempotent")
	}
	result(id, "cancelled")
	other := startTimerTest(t, h, dir, m, LuaOptions{WorkDir: dir, TaskGrant: func(string) string { return "rule" }})
	defer other.Close()
	id = start("cat", []string{}, 2000)
	if out := timerInvoke(t, other, "result", map[string]any{"id": id}); out["code"] != "not_found" {
		t.Fatal("foreign runtime consumed result")
	}
	result(id, "completed")
	if v := result(start("cat", []string{}, 2000), "completed")["value"].(map[string]any); v["stdout"] != "пример" {
		t.Fatal(v)
	}
	if v := result(start("false", []string{}, 2000), "completed")["value"].(map[string]any); v["exit_code"] != float64(1) {
		t.Fatal(v)
	}
	result(start("missing-task-fixture", []string{}, 2000), "failed")
	result(start("sleep", []string{"10"}, 30), "timed_out")
	for _, args := range []map[string]any{{"program": "unlisted", "argv": []string{}}, {"program": "cat", "argv": []string{}, "ms": 0}} {
		if _, err := r.Invoke(t.Context(), "start", args); err == nil {
			t.Fatal("accepted invalid request")
		}
	}
	for range 4 {
		id = start("sleep", []string{"10"}, 10000)
	}
	if out := timerInvoke(t, r, "start", map[string]any{"program": "cat", "argv": []string{}}); out["code"] != "quota_exceeded" {
		t.Fatal(out)
	}
	h.SetScope("session", "session", dir, true)
	if op("status", id)["code"] != "not_found" {
		t.Fatal("scope leaked")
	}
	otherDir := t.TempDir()
	h.SetScope("new", "new", otherDir, true)
	if v := result(start("pwd", []string{}, 2000), "completed")["value"].(map[string]any); strings.TrimSpace(v["stdout"].(string)) != otherDir {
		t.Fatal("task ran outside admitted workspace")
	}
	id = start("sleep", []string{"10"}, 10000)
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if op("status", id)["code"] != "not_found" {
		t.Fatal("reload leaked")
	}
}

func TestLuaTaskWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetScope("test", "test", "work", true)
		s := h.timers()
		var allow atomic.Bool
		check := func(string) string {
			if allow.Load() {
				return "id"
			}
			return ""
		}
		launch := func(run taskRunner) *luaTask {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			j := &luaTask{owner: luaTimerOwner{h, "ext"}, scope: h.scope, grant: "id", cancel: cancel, done: make(chan struct{}), status: "running"}
			s.tasks = map[string]*luaTask{"job": j}
			go s.runTask(ctx, "job", j, check, run)
			synctest.Wait()
			return j
		}
		j := launch(func(context.Context, string) (map[string]any, error) {
			t.Error("started after revocation")
			return nil, nil
		})
		<-j.done
		if len(s.tasks) != 0 {
			t.Fatal("revoked job retained")
		}
		allow.Store(true)
		j = launch(func(ctx context.Context, _ string) (map[string]any, error) { <-ctx.Done(); return nil, ctx.Err() })
		allow.Store(false)
		time.Sleep(2 * luaTimerPolicyPoll)
		synctest.Wait()
		<-j.done
		if len(s.tasks) != 0 || !j.discarded {
			t.Fatal("live revocation did not discard result")
		}
		allow.Store(true)
		j = launch(func(context.Context, string) (map[string]any, error) { return map[string]any{"text": "done"}, nil })
		<-j.done
		if j.status != "completed" {
			t.Fatal(j.status)
		}
		time.Sleep(taskRetention)
		synctest.Wait()
		if len(s.tasks) != 0 {
			t.Fatal("expired result retained")
		}
	})
}

func TestLuaTaskPolicyDeadline(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if checkTaskGrant(ctx, func(string) string { cancel(); <-block; return "late" }, "test") != "" {
		t.Fatal("accepted late grant")
	}
}

// EOF: "lua_jobs_test.go"
