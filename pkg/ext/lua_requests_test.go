// File: "lua_requests_test.go"

package ext

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLuaRequestTasks(t *testing.T) {
	dir, m := makeLuaExt(t, `
function invoke(name,args)
 local model=we.model.completeAsync
 local http=we.net.requestAsync
 if name=="invalid" then
  assert(not pcall(http,{url="https://denied.example/"}))
  assert(not pcall(http,{url="file:///missing"}))
  assert(not pcall(http,{url="https://allowed.example/",timeout_ms=0}))
  assert(not pcall(http,{url="https://allowed.example/",body=string.rep("x",5000)}))
  local t={url="https://allowed.example/"};t.body=t
  assert(not pcall(http,t))
  assert(not pcall(model,{}, {model="mock/m"}))
  assert(not pcall(model,{{role="user",content="hello"}},{}))
  return {ok=true}
 end
 if name=="model" then
  local input={{role="user",content="first"}}
  local id=model(input,{model="mock/m"})
  input[1].content="changed"
  return {id=id}
 end
 if name=="read" then
  local result,err=we.task.result(args.id)
  return {result=result,code=err and err.code}
 end
 local id,err=http({url="https://allowed.example/"..name,timeout_ms=100})
 return {id=id,code=err and err.code}
end`)
	m.Permissions = map[string]any{"session-tasks": true, "net": []string{"allowed.example"}, "net-ask": true, "model": true}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("a", "a", dir, true)
	var prompts atomic.Int32
	release := make(chan struct{})
	opts := LuaOptions{MaxResultBytes: 4096, TaskGrant: func(string) string { return "rule" }, Capabilities: LuaCapabilities{
		NetRequestUnlisted: func(context.Context, string, string, map[string]any) (any, error) { prompts.Add(1); return nil, nil },
		NetRequest: func(ctx context.Context, method, url string, opts map[string]any) (any, error) {
			switch {
			case strings.HasSuffix(url, "slow"):
				<-ctx.Done()
				return nil, ctx.Err()
			case strings.HasSuffix(url, "panic"):
				panic("private detail")
			case strings.HasSuffix(url, "large"):
				return map[string]any{"body": strings.Repeat("x", 5000)}, nil
			default:
				return nil, errors.New("private transport detail")
			}
		},
		ModelComplete: func(ctx context.Context, msg []any, opts map[string]any) (any, error) {
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return map[string]any{"text": msg[0].(map[string]any)["content"]}, nil
		},
	}}
	r := startTimerTest(t, h, dir, m, opts)
	defer r.Close()
	if out := timerInvoke(t, r, "invalid", nil); out["ok"] != true || prompts.Load() != 0 {
		t.Fatal("invalid call reached host")
	}
	for _, tc := range []struct{ name, status string }{{"model", "completed"}, {"slow", "timed_out"}, {"large", "failed"}, {"error", "failed"}, {"panic", "failed"}} {
		args := timerInvoke(t, r, tc.name, nil)
		if tc.name == "model" {
			close(release)
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			out := timerInvoke(t, r, "read", args)
			if out["code"] == "pending" && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
				continue
			}
			result, ok := out["result"].(map[string]any)
			if !ok || result["status"] != tc.status {
				t.Fatalf("%s: %v", tc.name, out)
			}
			if tc.name == "model" {
				if result["value"].(map[string]any)["text"] != "first" {
					t.Fatal("request not copied")
				}
			} else if len(result) != 1 {
				t.Fatal("exposed failed response")
			}
			break
		}
	}
}

func TestLuaStreamBuffer(t *testing.T) {
	p := taskStream{limit: 4}
	p.append("Я")
	p.append("ю")
	if text, lost := p.read(); text != "Яю" || lost {
		t.Fatalf("exact limit %q, lost=%t", text, lost)
	}
	p.append("abc")
	p.append("Я")
	p.append("x")
	if text, lost := p.read(); text != "abc" || !lost {
		t.Fatalf("overflow %q, lost=%t", text, lost)
	}
	p.append("more")
	if text, lost := p.read(); text != "" || !lost {
		t.Fatal("stream resumed across a gap")
	}
}

func TestLuaStreamOverflowResult(t *testing.T) {
	dir, m := makeLuaExt(t, `
local id
function invoke(name)
 if name=="start" then id=we.model.stream({{role="user",content="hi"}},{model="mock/m"});return {started=id~=nil} end
 local part=we.task.read(id)
 if part.status=="running" then return {waiting=true} end
 local result=we.task.result(id)
 return {lost=part.truncated, final=result.value.text}
end`)
	m.Permissions = map[string]any{"session-tasks": true, "model": true}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("s", "s", dir, true)
	rt := startTimerTest(t, h, dir, m, LuaOptions{TaskGrant: func(string) string { return "rule" }, Capabilities: LuaCapabilities{
		ModelStream: func(ctx context.Context, messages []any, opts map[string]any, emit func(string)) (any, error) {
			emit(strings.Repeat("x", 65537))
			return map[string]any{"text": "final"}, nil
		},
	}})
	defer rt.Close()
	if timerInvoke(t, rt, "start", nil)["started"] != true {
		t.Fatal("stream not started")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		out := timerInvoke(t, rt, "next", nil)
		if out["waiting"] == true && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
			continue
		}
		if out["lost"] != true || out["final"] != "final" {
			t.Fatal(out)
		}
		break
	}
}

func TestLuaStreamExpiredBeforeReturn(t *testing.T) {
	dir, m := makeLuaExt(t, `
local id
function invoke(name)
 if name=="start" then id=we.model.stream({{role="user",content="hi"}},{model="mock/m",timeout_ms=100});return {started=id~=nil} end
 return we.task.read(id)
end`)
	m.Permissions = map[string]any{"session-tasks": true, "model": true}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("s", "s", dir, true)
	expired, release := make(chan struct{}), make(chan struct{})
	rt := startTimerTest(t, h, dir, m, LuaOptions{TaskGrant: func(string) string { return "rule" }, Capabilities: LuaCapabilities{
		ModelStream: func(ctx context.Context, messages []any, opts map[string]any, emit func(string)) (any, error) {
			emit("expired")
			<-ctx.Done()
			close(expired)
			<-release
			return nil, ctx.Err()
		},
	}})
	defer rt.Close()
	defer close(release)
	timerInvoke(t, rt, "start", nil)
	select {
	case <-expired:
	case <-time.After(2 * time.Second):
		t.Fatal("missing deadline")
	}
	if out := timerInvoke(t, rt, "next", nil); out["text"] != "" {
		t.Fatal("returned expired preview")
	}
}

// EOF: "lua_requests_test.go"
