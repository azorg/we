// File: "ui_clear_test.go"

package ext

import (
	"context"
	"testing"
)

func TestLuaUIClearWidget(t *testing.T) {
	script := `
function invoke(name, args)
  we.ui.setWidget("above", "status")
  we.ui.clearWidget("above")
  return "ok"
end
`
	dir, m := makeLuaExt(t, script)
	ui := &fakeUI{}
	rt, err := StartLua(dir, m, LuaOptions{UI: ui})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if _, err := rt.Invoke(context.Background(), "x", nil); err != nil {
		t.Fatal(err)
	}
	if ui.widgetPos != "above" || ui.widgetText != "" {
		t.Fatalf("widget = %q %q", ui.widgetPos, ui.widgetText)
	}
	ui.widgetPos, ui.widgetText = "", "keep"
	dir2, m2 := makeLuaExt(t, `function invoke() we.ui.clearWidget() return true end`)
	rt2, err := StartLua(dir2, m2, LuaOptions{UI: ui})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	if _, err := rt2.Invoke(context.Background(), "x", nil); err != nil {
		t.Fatal(err)
	}
	if ui.widgetPos != "below" || ui.widgetText != "" {
		t.Fatalf("default clear widget = %q %q", ui.widgetPos, ui.widgetText)
	}
}

// EOF: "ui_clear_test.go"
