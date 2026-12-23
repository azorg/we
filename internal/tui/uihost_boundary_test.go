// File: "uihost_boundary_test.go"

package tui

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestUIHostDialogOutcomes(t *testing.T) {
	type result struct {
		text string
		yes  bool
		err  error
	}
	type action struct {
		key  string
		line *string
	}
	line := func(text string) []action { return []action{{line: &text}} }
	keys := func(names ...string) []action {
		out := make([]action, 0, len(names))
		for _, name := range names {
			out = append(out, action{key: name})
		}
		return out
	}
	for _, tc := range []struct {
		name, kind string
		actions    []action
		wantText   string
		wantYes    bool
		wantError  string
		wantLines  []string
	}{
		{name: "select bounds", kind: "select", actions: keys("up", "9", "j", "down", "k", "down", "enter"), wantText: "Beta", wantLines: []string{"Choose", "→ Alpha", "  Beta"}},
		{name: "select digit", kind: "select", actions: keys("2"), wantText: "Beta"},
		{name: "select escape", kind: "select", actions: keys("escape"), wantError: "dialog cancelled"},
		{name: "select line index", kind: "select", actions: line(" 2 "), wantText: "Beta"},
		{name: "select line label", kind: "select", actions: line(" alpha "), wantText: "Alpha"},
		{name: "select line cancelled", kind: "select", actions: line("Cancel"), wantError: "dialog cancelled"},
		{name: "select line invalid", kind: "select", actions: line("3"), wantError: "invalid selection"},
		{name: "confirm no key", kind: "confirm", actions: keys("?", "N"), wantLines: []string{"confirm", "[y] yes  [n] no"}},
		{name: "confirm yes line", kind: "confirm", actions: line(" Yes "), wantYes: true},
		{name: "confirm no line", kind: "confirm", actions: line("no")},
		{name: "confirm invalid line", kind: "confirm", actions: line("maybe"), wantError: "answer y or n"},
		{name: "input key default", kind: "input", actions: keys("backspace", "é", "backspace", " ", "ctrl+x", "enter"), wantText: "base", wantLines: []string{"Name", "> "}},
		{name: "input cancelled", kind: "input", actions: keys("ctrl+c"), wantError: "dialog cancelled"},
		{name: "input blank line", kind: "input", actions: line("  "), wantText: "base"},
		{name: "input line", kind: "input", actions: line(" Ada "), wantText: "Ada"},
		{name: "editor keys", kind: "editor", actions: keys("backspace", "backspace", "ctrl+j", "é", "alt+x", "enter"), wantText: "a\né", wantLines: []string{"Notes", "> a", "  z"}},
		{name: "editor cancelled", kind: "editor", actions: keys("escape"), wantError: "dialog cancelled"},
		{name: "editor line", kind: "editor", actions: line(" new\nbody "), wantText: "new\nbody"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewUIHost()
			h.SetInteractive(true)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			results := make(chan result, 1)
			go func() {
				var r result
				switch tc.kind {
				case "select":
					r.text, r.err = h.Select(ctx, " Choose ", []string{"Alpha", "Beta"})
				case "confirm":
					r.yes, r.err = h.Confirm(ctx, "")
				case "input":
					r.text, r.err = h.Input(ctx, "Name", "base")
				case "editor":
					r.text, r.err = h.Editor(ctx, "Notes", "a\nz")
				}
				results <- r
			}()
			waitForBoundaryDialog(t, ctx, h)
			if tc.wantLines != nil {
				if got := h.snapshot().dialog.lines(); !reflect.DeepEqual(got, tc.wantLines) {
					t.Errorf("dialog lines = %q, want %q", got, tc.wantLines)
				}
			}
			for _, a := range tc.actions {
				if a.line != nil {
					if !h.handleDialogLine(*a.line) {
						t.Fatalf("dialog did not consume line %q", *a.line)
					}
				} else if !h.handleDialogKey(a.key) {
					t.Fatalf("dialog did not consume key %q", a.key)
				}
			}
			got := <-results
			if got.text != tc.wantText || got.yes != tc.wantYes || boundaryErrorText(got.err) != tc.wantError {
				t.Errorf("dialog result = (%q, %t, %v), want (%q, %t, %q)", got.text, got.yes, got.err, tc.wantText, tc.wantYes, tc.wantError)
			}
			if h.hasDialog() || h.handleDialogKey("enter") || h.handleDialogLine("yes") || h.resolveDialog(uiDialogResult{}) {
				t.Error("resolved dialog still owns input")
			}
		})
	}
}

func waitForBoundaryDialog(t *testing.T, ctx context.Context, h *UIHost) {
	t.Helper()
	for !h.hasDialog() {
		if ctx.Err() != nil {
			t.Fatalf("dialog did not open: %v", ctx.Err())
		}
		runtime.Gosched()
	}
}

func boundaryErrorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestUIHostDialogOwnershipAndContextCancellation(t *testing.T) {
	h := NewUIHost()
	if got, err := h.Confirm(context.Background(), "disabled"); got || boundaryErrorText(err) != "interactive dialog requires raw TUI mode" {
		t.Fatalf("noninteractive Confirm = %t, %v", got, err)
	}
	h.SetInteractive(true)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result := make(chan uiDialogResult, 1)
	go func() {
		value, err := h.Editor(ctx, "first", "draft")
		result <- uiDialogResult{value: value, err: err}
	}()
	waitForBoundaryDialog(t, ctx, h)
	if got, err := h.Input(ctx, "second", "fallback"); got != "" || boundaryErrorText(err) != "another dialog is already open" {
		t.Errorf("competing Input = %q, %v", got, err)
	}
	if got := h.snapshot().dialog; got == nil || got.title != "first" || got.input != "draft" {
		t.Errorf("competing dialog changed the active one: %+v", got)
	}
	cancel()
	if got := <-result; got.value != "" || !errors.Is(got.err, context.Canceled) || h.hasDialog() {
		t.Errorf("cancelled Editor = %q, %v, dialog open = %t", got.value, got.err, h.hasDialog())
	}
}

func TestUIHostOverlayReplacementAndVisibility(t *testing.T) {
	h := &UIHost{}
	set := func(spec map[string]any) {
		t.Helper()
		if err := h.SetCustomOverlay(spec); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.SetCustomOverlay(map[string]any{"id": nil}); boundaryErrorText(err) != "overlay id is required" {
		t.Errorf("missing overlay ID = %v", err)
	}
	set(map[string]any{"id": "panel", "blocked": true, "lines": []string{"original"}})
	set(map[string]any{"id": "middle", "visible": 1, "width": "invalid", "content": "one\ntwo"})
	set(map[string]any{"id": "hidden", "visible": "FALSE", "blocked": true})
	set(map[string]any{
		"id": "panel", "anchor": " bottom-right ", "width": "12", "height": int64(4),
		"margin": 2.0, "visible": "1", "blocked": " true ", "text": "new\ncontent",
	})
	want := []OverlaySpec{
		{ID: "middle", Visible: true, Content: []string{"one", "two"}},
		{ID: "panel", Anchor: "bottom-right", Width: 12, Height: 4, Margin: 2, Visible: true, Blocked: true, Content: []string{"new", "content"}},
	}
	if got := h.Overlays(); !reflect.DeepEqual(got, want) || !h.OverlayBlocking() {
		t.Fatalf("active overlays = %+v, blocking = %t", got, h.OverlayBlocking())
	}
	box, x, y := RenderOverlayBox(want[1], 20, 10, false, "")
	if want := []string{"┌──────────┐", "│ new      │", "│ content  │", "└──────────┘"}; x != 7 || y != 5 || !reflect.DeepEqual(box, want) {
		t.Errorf("overlay box at %d,%d = %q, want %q at 7,5", x, y, box, want)
	}
	h.RemoveCustomOverlay("panel")
	if got := h.Overlays(); !reflect.DeepEqual(got, want[:1]) || h.OverlayBlocking() {
		t.Errorf("removed overlay still visible or blocking: %+v", got)
	}
}

func TestUIHostRendererValidationAndIsolation(t *testing.T) {
	h := NewUIHost()
	fn := func(_ context.Context, input any) (string, error) { return input.(string), nil }
	if err := h.RegisterRenderer(" TOOL ", " /sample ", " description ", fn); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind, name, want string
		fn               func(context.Context, any) (string, error)
	}{
		{"unknown", "sample", `unknown renderer kind "unknown" (want message|entry|tool)`, fn},
		{"tool", "/", "renderer name is required", fn},
		{"tool", "other", "renderer callback is required", nil},
		{"tool", "sample", `duplicate tool renderer "sample"`, fn},
	} {
		if got := boundaryErrorText(h.RegisterRenderer(tc.kind, tc.name, "", tc.fn)); got != tc.want {
			t.Errorf("register %q %q = %q, want %q", tc.kind, tc.name, got, tc.want)
		}
	}
	copy := h.Renderers()
	if len(copy) != 1 || copy[0].Kind != "tool" || copy[0].Name != "sample" || copy[0].Description != "description" {
		t.Fatalf("renderer list = %+v", copy)
	}
	copy[0].Name = "changed"
	if got, ok := h.LookupRenderer(" TOOL ", " /sample "); !ok || got.Name != "sample" || got.Render == nil {
		t.Errorf("renderer after modifying copy = %+v, %t", got, ok)
	} else if output, err := got.Render(context.Background(), "sample output"); output != "sample output" || err != nil {
		t.Errorf("renderer callback = %q, %v", output, err)
	}
	if got, ok := h.LookupRenderer("tool", "changed"); ok || got.Name != "" || got.Kind != "" || got.Description != "" || got.Render != nil {
		t.Errorf("modified copy leaked into registry: %+v, %t", got, ok)
	}
}

// EOF: "uihost_boundary_test.go"
