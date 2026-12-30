// File: "lua_delivery_test.go"

package ext

import (
	"context"
	"runtime"
	"testing"
	"time"
)

func TestLuaTaskDelivery(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux process fixtures")
	}
	dir, m := makeLuaExt(t, `
local last
registerShortcut("insert", {handler=function()
 last=we.exec.start("cat",{},{stdin="draft"})
 assert(we.task.deliver(last,"insert"))
 assert(not pcall(we.task.deliver,last,"submit"))
 local _,err=we.task.result(last)
 assert(err.code=="reserved")
end})
registerShortcut("submit", {handler=function()
 last=we.exec.start("cat",{},{stdin="/help @missing"})
 we.task.deliver(last,"submit")
end})
registerShortcut("replay", {handler=function() we.task.deliver(last,"submit") end})
registerShortcut("abort", {handler=function()
 last=we.exec.start("cat",{},{stdin="aborted"})
 we.task.deliver(last,"insert")
 error("abort")
end})
registerShortcut("failed", {handler=function()
 last=we.exec.start("false",{})
 we.task.deliver(last,"insert")
end})
function invoke() return we.task.deliver(last,"insert") end`)
	m.Permissions = map[string]any{"session-tasks": true, "exec": []string{"cat", "false"}, "editor-write": true, "editor-submit": true}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("session", "session", dir, true)
	r := startTimerTest(t, h, dir, m, LuaOptions{TaskGrant: func(string) string { return "task" }})
	defer r.Close()
	handlers := r.ShortcutHandlers()
	var d TaskDelivery
	current := "rule"
	editor := ShortcutEditor{Reserve: func() bool { return true }, Grant: func(key string) string { return key + current }, Recheck: func(_ context.Context, key string) string { return key + current }, Schedule: func(item TaskDelivery) { d = item }}
	ctx := WithShortcutEditor(t.Context(), editor)
	run := func(key string) {
		t.Helper()
		d = TaskDelivery{}
		if _, err := handlers[key](ctx, key); err != nil {
			t.Fatal(err)
		}
		select {
		case <-d.Done:
		case <-time.After(2 * time.Second):
			t.Fatal("missing result")
		}
	}
	if _, err := handlers["abort"](ctx, "abort"); err == nil || d.Done != nil {
		t.Fatal("aborted handler scheduled a delivery")
	}
	run("insert")
	if _, err := handlers["replay"](ctx, "replay"); err == nil {
		t.Fatal("reused previous shortcut")
	}
	if _, err := r.Invoke(ctx, "attempt", nil); err == nil {
		t.Fatal("invoke inherited editor")
	}
	if text, ok := d.Take(t.Context()); !ok || text != "draft" || d.Method != "insertEditorText" {
		t.Fatal("draft not delivered")
	}
	if _, ok := d.Take(t.Context()); ok {
		t.Fatal("duplicate delivery")
	}
	run("submit")
	if text, ok := d.Take(t.Context()); !ok || text != "/help @missing" || d.Method != "submitText" {
		t.Fatal("literal prompt not delivered")
	}
	run("failed")
	if _, ok := d.Take(t.Context()); ok {
		t.Fatal("failed process delivered")
	}
	d.Cancel()
	run("insert")
	current = "replacement"
	if _, ok := d.Take(t.Context()); ok {
		t.Fatal("old grant delivered")
	}
	run("insert")
	h.SetScope("session", "session", dir, true)
	if _, ok := d.Take(t.Context()); ok {
		t.Fatal("old session delivered")
	}
	run("insert")
	d.Cancel()
	d.Cancel()
	if _, ok := d.Take(t.Context()); ok {
		t.Fatal("cancelled task delivered")
	}
}

// EOF: "lua_delivery_test.go"
