// File: "ui_test.go"

package ext

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeUI struct {
	notify, status, widgetPos, widgetText, header, footer, working, indicator, hidden string
	selected                                                                          string
	confirmed                                                                         bool
	input                                                                             string
	editor                                                                            string
	overlays                                                                          map[string]map[string]any
	submitID                                                                          uint64
	submitPending                                                                     bool
	submitText                                                                        string
	submitState                                                                       string
	submitValid                                                                       func(bool) bool
}

func (f *fakeUI) Notify(t string)                 { f.notify = t }
func (f *fakeUI) SetStatus(t string)              { f.status = t }
func (f *fakeUI) SetWidget(p, t string)           { f.widgetPos, f.widgetText = p, t }
func (f *fakeUI) SetHeader(t string)              { f.header = t }
func (f *fakeUI) SetFooter(t string)              { f.footer = t }
func (f *fakeUI) SetWorkingMessage(t string)      { f.working = t }
func (f *fakeUI) SetWorkingIndicator(t string)    { f.indicator = t }
func (f *fakeUI) SetHiddenThinkingLabel(t string) { f.hidden = t }
func (f *fakeUI) Select(_ context.Context, _ string, _ []string) (string, error) {
	return f.selected, nil
}
func (f *fakeUI) Confirm(_ context.Context, _ string) (bool, error)     { return f.confirmed, nil }
func (f *fakeUI) Input(_ context.Context, _, _ string) (string, error)  { return f.input, nil }
func (f *fakeUI) Editor(_ context.Context, _, _ string) (string, error) { return f.editor, nil }

func (f *fakeUI) RequestEditorText(text string, valid func(submit bool) bool) uint64 {
	if f.submitPending {
		return 0
	}
	f.submitPending = true
	f.submitText = text
	f.submitValid = valid
	f.submitID++
	f.submitState = "pending"
	return f.submitID
}

func (f *fakeUI) CancelEditorText(id uint64) bool {
	if id == 0 || id != f.submitID || f.submitState != "pending" {
		return false
	}
	f.submitPending = false
	f.submitState = "cancelled"
	return true
}

func (f *fakeUI) EditorTextStatus(id uint64) string {
	if id == 0 || id != f.submitID || f.submitState == "" {
		return "unknown"
	}
	return f.submitState
}
func (f *fakeUI) SetCustomOverlay(spec map[string]any) error {
	if f.overlays == nil {
		f.overlays = map[string]map[string]any{}
	}
	id := ""
	if v, ok := spec["id"]; ok {
		id = v.(string)
	}
	f.overlays[id] = spec
	return nil
}
func (f *fakeUI) RemoveCustomOverlay(id string) { delete(f.overlays, id) }

func TestLuaUIApi(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "uidemo", "lua")
	if err != nil {
		t.Fatal(err)
	}
	script := `
function register() return {tools={{name="ui"}}} end
function invoke(name, args)
  we.ui.notify("hello")
  we.ui.setStatus("busy")
  we.ui.setWidget("above", "widget")
  we.ui.setHeader("H")
  we.ui.setFooter("F")
  we.ui.setWorkingMessage("working")
  we.ui.setWorkingIndicator("spin")
  we.ui.setHiddenThinkingLabel("think")
  local sel = we.ui.select("pick", {"a", "b"})
  local ok = we.ui.confirm("sure?")
  local inp = we.ui.input("name", "def")
  return {sel=sel, ok=ok, inp=inp}
end
`
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	ui := &fakeUI{selected: "b", confirmed: true, input: "val"}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second, UI: ui})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "ui", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out["sel"] != "b" || out["ok"] != true || out["inp"] != "val" {
		t.Errorf("ui result = %+v", out)
	}
	if ui.notify != "hello" || ui.status != "busy" || ui.widgetPos != "above" || ui.widgetText != "widget" || ui.header != "H" || ui.footer != "F" || ui.working != "working" || ui.indicator != "spin" || ui.hidden != "think" {
		t.Errorf("ui calls = %+v", ui)
	}
	if !strings.Contains(string(raw), "val") {
		t.Errorf("raw = %s", raw)
	}
}

// EOF: "ui_test.go"

func TestLuaUIMultilineEditorAndCustomOverlay(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "uiext", "lua")
	if err != nil {
		t.Fatal(err)
	}
	script := `
function invoke(name, args)
  local ed = we.ui.editor("notes", "line1")
  we.ui.custom({id="panel", anchor="top-right", width=12, height=4, margin=1, visible=true, blocked=true, content={"one","two"}})
  we.ui.removeCustom("panel")
  return {ed=ed}
end
`
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	ui := &fakeUI{editor: "line1\nline2"}
	rt, err := StartLua(dir, m, LuaOptions{Timeout: time.Second, UI: ui})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "ui", nil)
	if err != nil || !strings.Contains(string(raw), `"ed":"line1\nline2"`) {
		t.Fatalf("editor result = %s err=%v", raw, err)
	}
	if len(ui.overlays) != 0 {
		t.Errorf("overlay not removed: %+v", ui.overlays)
	}
}
