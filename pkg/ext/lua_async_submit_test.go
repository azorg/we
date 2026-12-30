// File: "lua_async_submit_test.go"

package ext

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const asyncSubmitScript = `
local out
function invoke(name, args)
  if name == "schedule" then
    local id, err = we.session.timer.after(100, function()
      local ok, request = pcall(we.session.requestEditorText, args.text or "send from timer")
      if not ok then out = {code=tostring(request)}
      else out = {id=request} end
    end)
    return {timer=id}
  end
  if name == "direct" then
    return {id=we.session.requestEditorText("direct")}
  end
  if name == "read" then return out or {} end
  if name == "status" then return {status=we.session.editorTextStatus(args.id)} end
  if name == "cancel" then return {ok=we.session.cancelEditorText(args.id)} end
  return {}
end
`

func toString(v any) string {
	s, _ := v.(string)
	return s
}

func TestLuaAsyncSubmitAPI(t *testing.T) {
	dir, m := makeLuaExt(t, asyncSubmitScript)
	m.Permissions["editor-submit"] = true
	m.Permissions["editor-write"] = true
	m.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m.Name, true)
		h.SetScope("session", "branch", dir, true)
		ui := &fakeUI{}
		grant := "g1"
		r := startTimerTest(t, h, dir, m, LuaOptions{
			WorkDir: dir, UI: ui,
			EditorGrant: func(string) string { return grant },
		})
		defer r.Close()

		if out := timerInvoke(t, r, "schedule", nil); out["timer"] == nil {
			t.Fatal("missing timer id")
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		out := timerInvoke(t, r, "read", nil)
		if out["id"] == nil || uint64(out["id"].(float64)) != 1 || ui.submitText != "send from timer" || ui.submitState != "pending" {
			t.Fatalf("timer submit: out=%v ui=%+v", out, ui)
		}
		if ui.submitValid == nil || !ui.submitValid(false) || !ui.submitValid(true) {
			t.Fatal("valid callback rejected live grant")
		}
		grant = ""
		if ui.submitValid == nil || ui.submitValid(false) || ui.submitValid(true) {
			t.Fatal("valid callback accepted revoked grant")
		}
		grant = "g1"
		if status := timerInvoke(t, r, "status", map[string]any{"id": 1})["status"]; status != "pending" {
			t.Fatalf("status = %v", status)
		}
		if ok := timerInvoke(t, r, "cancel", map[string]any{"id": 1})["ok"]; ok != true {
			t.Fatalf("cancel = %v", ok)
		}
		if status := timerInvoke(t, r, "status", map[string]any{"id": 1})["status"]; status != "cancelled" {
			t.Fatalf("status after cancel = %v", status)
		}
		if status := timerInvoke(t, r, "status", map[string]any{"id": 99})["status"]; status != "unknown" {
			t.Fatalf("unknown status = %v", status)
		}
		if _, err := r.Invoke(t.Context(), "direct", nil); err == nil || !strings.Contains(err.Error(), "timer callback required") {
			t.Fatalf("direct request error = %v", err)
		}
	})
}

func TestLuaAsyncSubmitDeniedAndValidation(t *testing.T) {
	dir, m := makeLuaExt(t, asyncSubmitScript)
	m.Permissions["editor-submit"] = true
	m.Permissions["editor-write"] = true
	m.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m.Name, true)
		h.SetScope("session", "branch", dir, true)
		ui := &fakeUI{}
		r := startTimerTest(t, h, dir, m, LuaOptions{
			WorkDir: dir, UI: ui,
			EditorGrant: func(string) string { return "" },
		})
		defer r.Close()
		if out := timerInvoke(t, r, "schedule", map[string]any{"text": "blocked"}); out["timer"] == nil {
			t.Fatal("missing timer id")
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		out := timerInvoke(t, r, "read", nil)
		if out["id"] != nil || !strings.Contains(toString(out["code"]), "permission denied") {
			t.Fatalf("denied submit: %v", out)
		}
		if ui.submitText != "" || ui.submitPending {
			t.Fatalf("denied request reached UI: %+v", ui)
		}
	})

	// Invalid literal text is rejected before it reaches the UI bridge.
	dir2, m2 := makeLuaExt(t, asyncSubmitScript)
	m2.Permissions["editor-submit"] = true
	m2.Permissions["editor-write"] = true
	m2.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m2.Name, true)
		h.SetScope("session", "branch", dir2, true)
		ui := &fakeUI{}
		r := startTimerTest(t, h, dir2, m2, LuaOptions{
			WorkDir: dir2, UI: ui,
			EditorGrant: func(string) string { return "g1" },
		})
		defer r.Close()
		if out := timerInvoke(t, r, "schedule", map[string]any{"text": "  "}); out["timer"] == nil {
			t.Fatal("missing timer id")
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		out := timerInvoke(t, r, "read", nil)
		if out["id"] != nil || !strings.Contains(toString(out["code"]), "invalid text") {
			t.Fatalf("invalid submit: %v", out)
		}
		if ui.submitText != "" || ui.submitPending {
			t.Fatalf("invalid request reached UI: %+v", ui)
		}
	})

	// Either manifest declaration is required.
	dir3, m3 := makeLuaExt(t, asyncSubmitScript)
	m3.Permissions[luaTimerPermission] = true
	synctest.Test(t, func(t *testing.T) {
		h := timerTestHost()
		defer h.Close()
		h.SetGrant(m3.Name, true)
		h.SetScope("session", "branch", dir3, true)
		ui := &fakeUI{}
		r := startTimerTest(t, h, dir3, m3, LuaOptions{
			WorkDir: dir3, UI: ui,
			EditorGrant: func(string) string { return "g1" },
		})
		defer r.Close()
		if out := timerInvoke(t, r, "schedule", map[string]any{"text": "x"}); out["timer"] == nil {
			t.Fatal("missing timer id")
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		out := timerInvoke(t, r, "read", nil)
		if out["id"] != nil || !strings.Contains(toString(out["code"]), "permission denied") {
			t.Fatalf("manifest denial: %v", out)
		}
		if ui.submitText != "" || ui.submitPending {
			t.Fatalf("manifest-denied request reached UI: %+v", ui)
		}
	})
}
