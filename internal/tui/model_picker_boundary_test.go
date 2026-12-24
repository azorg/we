// File: "model_picker_boundary_test.go"

package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestRawModelPickerFilterWrapCancelAndSelect(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	var selected []string
	s := &session{
		cfg: cliSurfaceTestConfig(), rawMode: true, modelRef: "p1/m1", modelPatterns: []string{"p1/*", "p2/a"},
		opts: Options{ExtensionEvent: func(name string, payload map[string]any) {
			if name != "model_select" || len(payload) != 1 {
				t.Errorf("unexpected extension event: %q %+v", name, payload)
			}
			ref, _ := payload["model"].(string)
			selected = append(selected, ref)
		}},
	}
	open := func() {
		t.Helper()
		if got := s.openModelPicker(); got != "" || s.modelMenu == nil {
			t.Fatalf("raw picker open = %q, menu = %v", got, s.modelMenu)
		}
	}
	press := func(key, want string) {
		t.Helper()
		if got := s.modelMenuKey(key); got != want {
			t.Fatalf("picker key %s = %q, want %q", key, got, want)
		}
	}
	checkView := func(values []string, active int, position string) {
		t.Helper()
		view := s.modelMenuView()
		var actual []string
		for i, item := range view.Items {
			actual = append(actual, item.Value)
			if active >= 0 && item.Selected != (i == active) {
				t.Errorf("item %q selected = %t, active index = %d", item.Value, item.Selected, active)
			}
		}
		if !slices.Equal(actual, values) || active >= 0 && (view.Selected != active || view.Position != position) {
			t.Fatalf("picker view = %v, selected %d %q; want %v, selected %d %q", actual, view.Selected, view.Position, values, active, position)
		}
	}
	open()
	all := []string{"p1/m1", "p1/m2", "p2/a"}
	press("shift+tab", "")
	checkView(all, 2, "(3/3)")
	press("tab", "")
	checkView(all, 0, "(1/3)")
	for _, r := range "p2/b" {
		if !s.modelMenuChar(r) {
			t.Fatalf("picker did not consume %q", r)
		}
	}
	press("down", "")
	checkView(nil, -1, "")
	press("backspace", "")
	checkView([]string{"p2/a"}, -1, "")
	press("escape", "model selection cancelled")
	if s.modelMenu != nil || s.modelRef != "p1/m1" || len(selected) != 0 || s.modelMenuChar('x') {
		t.Fatal("cancel changed active model or kept the picker open")
	}
	open()
	press("enter", "model: p1/m1")
	open()
	press("shift+tab", "")
	press("enter", "model: p2/a")
	if s.modelMenu != nil || s.modelRef != "p2/a" || s.cfg.DefaultModel != "p1/m1" || !reflect.DeepEqual(selected, []string{"p1/m1", "p2/a"}) {
		t.Errorf("selection = %q, default = %q, events = %v, picker open = %t", s.modelRef, s.cfg.DefaultModel, selected, s.modelMenu != nil)
	}
}

func TestModelPickerLineErrorsNoModelsAndExit(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	s := &session{}
	if got := s.openModelPicker(); got != "models: none configured" || s.modelMenu != nil {
		t.Errorf("empty picker = %q, state = %v", got, s.modelMenu)
	}
	s.cfg = cliSurfaceTestConfig()
	s.modelPatterns = []string{"nonexistent/*"}
	if got := s.openModelPicker(); got != "models: none match --models patterns (configured: 4)" || s.modelMenu != nil {
		t.Errorf("unmatched picker = %q, state = %v", got, s.modelMenu)
	}
	s.modelPatterns = nil
	if got := s.openModelPicker(); !strings.HasPrefix(got, "model> Select model (1/4)\n") {
		t.Fatalf("line picker = %q", got)
	}
	if got := s.handleModelMenuLine(""); got != "model: p1/m1" || s.modelRef != "p1/m1" || s.modelMenu != nil {
		t.Errorf("blank line without current model = %q, ref = %q, state = %v", got, s.modelRef, s.modelMenu)
	}
	if got := s.openModelPicker(); !strings.HasPrefix(got, "model> Select model (1/4) current=p1/m1\n") {
		t.Fatalf("line picker = %q", got)
	}
	if got := s.handleModelMenuLine("???"); !strings.HasPrefix(got, "error: ") || !strings.Contains(got, "???") || s.modelMenu == nil || s.modelRef != "p1/m1" {
		t.Errorf("invalid selection = %q, ref = %q, picker open = %t", got, s.modelRef, s.modelMenu != nil)
	}
	if got := s.handleModelMenuLine(" /EXIT "); got != "" || !s.exited || s.modelMenu != nil {
		t.Errorf("exit = %q, exited = %t, state = %v", got, s.exited, s.modelMenu)
	}
	m := modelMenuSource{s: s}
	if got, err := m.Get("model"); got != "p1/m1" || err != nil {
		t.Errorf("model source Get = %q, %v", got, err)
	}
	if err := m.Set("model", "p2/b"); boundaryErrorText(err) != "model selection uses Select, not Set" {
		t.Errorf("model source Set = %v", err)
	}
	if err := m.Unset("model"); boundaryErrorText(err) != "model selection cannot unset a model" || s.modelRef != "p1/m1" {
		t.Errorf("model source Unset = %v, active model = %q", err, s.modelRef)
	}
	if s.cfg.DefaultModel != "p1/m1" {
		t.Errorf("session selection replaced default model: %q", s.cfg.DefaultModel)
	}
}

// EOF: "model_picker_boundary_test.go"
