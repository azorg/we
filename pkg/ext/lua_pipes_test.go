// File: "lua_pipes_test.go"

package ext

import (
	"context"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLuaInteractive(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux pipe fixture")
	}
	dir, m := makeLuaExt(t, `
function invoke(name,args)
 local v,e
 if name=="start" then v,e=we.exec.start(args.program,args.argv,{interactive=true,timeout_ms=5000})
 elseif name=="plain" then v,e=we.exec.start("cat",{})
 elseif name=="invalid" then
  assert(not pcall(we.exec.start,"cat",{},{interactive="true"}))
  assert(not pcall(we.exec.start,"cat",{},{interactive=true,stdin=""}))
  assert(not pcall(we.exec.capture,"cat",{},{interactive=true}))
  assert(not pcall(we.exec.start,"unlisted",{},{interactive=true}))
  return {v=true}
 elseif name=="write" then v,e=we.task.write(args.id,args.data)
 else v,e=we.task[name](args.id) end
 return {v=v,code=e and e.code}
end`)
	m.Permissions = map[string]any{"session-tasks": true, "exec": []string{"cat", "sh", "sleep"}}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("s", "s", dir, true)
	opts := LuaOptions{TaskGrant: func(string) string { return "grant" }}
	r := startTimerTest(t, h, dir, m, opts)
	defer r.Close()
	other := startTimerTest(t, h, dir, m, opts)
	defer other.Close()
	var id string
	start := func(program string, args ...string) {
		t.Helper()
		id = timerInvoke(t, r, "start", map[string]any{"program": program, "argv": args})["v"].(string)
	}
	op := func(name string) map[string]any { return timerInvoke(t, r, name, map[string]any{"id": id}) }
	write := func(data string) map[string]any {
		return timerInvoke(t, r, "write", map[string]any{"id": id, "data": data})
	}
	read := func(name, want string, eof bool) {
		t.Helper()
		var got string
		for until := time.Now().Add(2 * time.Second); time.Now().Before(until); time.Sleep(time.Millisecond) {
			part := op(name)["v"].(map[string]any)
			got += part["data"].(string)
			if part["truncated"] != false || !strings.HasPrefix(want, got) {
				t.Fatalf("%s: %q", name, got)
			}
			if got == want && part["eof"] == eof {
				return
			}
		}
		t.Fatalf("%s: missing output or EOF: %q", name, got)
	}
	timerInvoke(t, r, "invalid", nil)
	start("sh", "-c", `read a; echo "$a"; echo diagnostic >&2; exec 2>&-; cat`)
	for _, method := range []string{"write", "read", "readError", "closeInput"} {
		if got := timerInvoke(t, other, method, map[string]any{"id": id, "data": "x"}); got["code"] != "not_found" {
			t.Fatal(got)
		}
	}
	if write("привет\n")["v"] != true {
		t.Fatal("write")
	}
	read("read", "привет\n", false)
	read("readError", "diagnostic\n", true)
	if op("status")["v"] != "running" {
		t.Fatal("stderr EOF stopped child")
	}
	if write("2")["v"] != true || write("3")["v"] != true || op("closeInput")["v"] != true || op("closeInput")["v"] != false || write("4")["code"] != "input_closed" {
		t.Fatal("stdin lifecycle")
	}
	read("read", "23", true)
	for until := time.Now().Add(2 * time.Second); op("status")["v"] == "running" && time.Now().Before(until); {
		time.Sleep(time.Millisecond)
	}
	result := op("result")["v"].(map[string]any)["value"].(map[string]any)
	if result["stdout"] != "привет\n23" || result["stderr"] != "diagnostic\n" {
		t.Fatal(result)
	}
	id = timerInvoke(t, r, "plain", nil)["v"].(string)
	if write("x")["code"] != "not_interactive" || op("read")["code"] != "not_stream" {
		t.Fatal("legacy task changed")
	}
	start("sleep", "10")
	if write(strings.Repeat("x", 16385))["code"] != "invalid_argument" {
		t.Fatal("oversized write accepted")
	}
	full := false
	for range 40 {
		if write(strings.Repeat("x", 16384))["code"] == "would_block" {
			full = true
			break
		}
	}
	if !full {
		t.Fatal("input queue did not fill")
	}
	before := time.Now()
	h.SetScope("s", "s", dir, true)
	if time.Since(before) > 2*time.Second || op("read")["code"] != "not_found" {
		t.Fatal("cutover blocked or leaked")
	}
}

func TestProcessPipes(t *testing.T) {
	p := newProcessPipes(4)
	for _, v := range []string{"a", "b", "c", "d"} {
		if p.enqueue(v) != "" {
			t.Fatal("early backpressure")
		}
	}
	if p.enqueue("x") != "would_block" || <-p.input != "a" || p.enqueue("e") != "" {
		t.Fatal("queue recovery")
	}
	p.seal()
	var got string
	for v := range p.input {
		got += v
	}
	if got != "bcde" || p.enqueue("f") != "input_closed" {
		t.Fatal("non-atomic writes or unexpected order")
	}
	for _, v := range []string{"abc", "de"} {
		if _, err := io.WriteString(&p.out, v); err != nil {
			t.Fatal(err)
		}
	}
	if text, _, lost := p.out.read(); text != "abcd" || !lost {
		t.Fatal("missing overflow marker")
	}
	if _, err := io.WriteString(&p.out, "more"); err != nil {
		t.Fatal(err)
	}
	if text, _, lost := p.out.read(); text != "" || !lost {
		t.Fatal("spliced across gap")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	j := &luaTask{ctx: ctx, pipes: p, status: "running", finished: true}
	if _, err := io.WriteString(&p.stderr, "ok"); err != nil {
		t.Fatal(err)
	}
	v, _ := pipeOperation(j, "readError", "")
	if v.(map[string]any)["data"] != "" {
		t.Fatal("leaked data before final check")
	}
	j.status = "completed"
	v, _ = pipeOperation(j, "readError", "")
	if v.(map[string]any)["data"] != "ok" {
		t.Fatal("dropped successful result during final check")
	}
}

// EOF: "lua_pipes_test.go"
