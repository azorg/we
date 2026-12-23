// File: "runtime_bridge_test.go"

package ext

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

type bridgeCase struct {
	method string
	params map[string]any
	want   any
	fail   string
	calls  []any
}

func checkBridge(t *testing.T, ctx context.Context, c *RuntimeClient, tc bridgeCase) {
	t.Helper()
	got, err := c.handleServerMethod(ctx, tc.method, tc.params)
	if !reflect.DeepEqual(got, tc.want) || (tc.fail == "" && err != nil) ||
		(tc.fail != "" && (err == nil || err.Error() != tc.fail)) {
		t.Fatalf("%s = %#v, %v; want %#v, %q", tc.method, got, err, tc.want, tc.fail)
	}
}

func bridgeOK(v bool) map[string]any   { return map[string]any{"ok": v} }
func bridgeValue(v any) map[string]any { return map[string]any{"value": v} }

type bridgeUI struct {
	fakeUI
	ctx   context.Context
	calls []any
	err   error
}

func (u *bridgeUI) dialog(ctx context.Context, name, title string, value any) {
	u.calls = append(u.calls, name, ctx == u.ctx, title, value)
}

func (u *bridgeUI) Select(ctx context.Context, title string, options []string) (string, error) {
	u.dialog(ctx, "select", title, options)
	return "blue", u.err
}

func (u *bridgeUI) Confirm(ctx context.Context, title string) (bool, error) {
	u.dialog(ctx, "confirm", title, nil)
	return false, u.err
}

func (u *bridgeUI) Input(ctx context.Context, title, def string) (string, error) {
	u.dialog(ctx, "input", title, def)
	return "typed", u.err
}

func (u *bridgeUI) Editor(ctx context.Context, title, def string) (string, error) {
	u.dialog(ctx, "editor", title, def)
	return "first\nsecond", u.err
}

func (u *bridgeUI) SetCustomOverlay(spec map[string]any) error {
	u.calls = append(u.calls, "overlay", spec)
	if u.err != nil {
		return u.err
	}
	return u.fakeUI.SetCustomOverlay(spec)
}

func TestProcessRuntimeBridgeUI(t *testing.T) {
	ctx := t.Context()
	ui := &bridgeUI{ctx: ctx}
	c := &RuntimeClient{}
	updates := []bridgeCase{
		{method: " UI/Prompt ", params: map[string]any{"message": "ready"}},
		{method: "ui.setStatus", params: map[string]any{"status": "busy"}},
		{method: "ui.widget", params: map[string]any{"pos": "above", "text": 12}},
		{method: "ui.header", params: map[string]any{"text": "header"}},
		{method: "ui.footer", params: map[string]any{"text": "footer"}},
		{method: "ui.workingMessage", params: map[string]any{"text": "waiting"}},
		{method: "ui.workingIndicator", params: map[string]any{"text": "spin"}},
		{method: "ui.hiddenThinkingLabel", params: map[string]any{"label": "think"}},
	}
	spec := map[string]any{"id": "panel", "width": 10}
	overlay := map[string]any{"spec": map[string]any{"id": "panel"}, "id": "fallback", "width": 10}
	dialogs := []bridgeCase{
		{method: "ui.select", params: map[string]any{"title": "Color", "options": []any{"blue", 7}}, want: bridgeValue("blue"), calls: []any{"select", true, "Color", []string{"blue", "7"}}},
		{method: "ui.confirm", params: map[string]any{"title": "Continue?"}, want: bridgeOK(false), calls: []any{"confirm", true, "Continue?", nil}},
		{method: "ui.input", params: map[string]any{"title": "Name", "defaultValue": "draft"}, want: bridgeValue("typed"), calls: []any{"input", true, "Name", "draft"}},
		{method: "ui.editor", params: map[string]any{"title": "Notes", "default": "first"}, want: bridgeValue("first\nsecond"), calls: []any{"editor", true, "Notes", "first"}},
		{method: "ui.custom", params: overlay, want: bridgeOK(true), calls: []any{"overlay", spec}},
	}
	for _, tc := range append(append([]bridgeCase{}, updates...), dialogs...) {
		checkBridge(t, ctx, c, bridgeCase{method: tc.method, params: tc.params, fail: "ui unavailable"})
	}
	checkBridge(t, ctx, c, bridgeCase{method: "ui.removeCustom", fail: "ui unavailable"})
	c.SetUI(ui)
	for _, tc := range updates {
		tc.want = bridgeOK(true)
		checkBridge(t, ctx, c, tc)
	}
	wantUI := fakeUI{notify: "ready", status: "busy", widgetPos: "above", widgetText: "12", header: "header", footer: "footer", working: "waiting", indicator: "spin", hidden: "think"}
	if !reflect.DeepEqual(ui.fakeUI, wantUI) || ui.calls != nil {
		t.Fatalf("UI updates = %+v, calls=%#v; want %+v without dialogs", ui.fakeUI, ui.calls, wantUI)
	}
	for _, tc := range dialogs {
		t.Run(tc.method, func(t *testing.T) {
			ui.err, ui.calls = nil, nil
			checkBridge(t, ctx, c, tc)
			if !reflect.DeepEqual(ui.calls, tc.calls) {
				t.Fatalf("calls = %#v, want %#v", ui.calls, tc.calls)
			}
			if tc.method == "ui.custom" {
				wantUI.overlays = map[string]map[string]any{"panel": spec}
			}
			if !reflect.DeepEqual(ui.fakeUI, wantUI) {
				t.Fatalf("UI state = %+v, want %+v", ui.fakeUI, wantUI)
			}
			ui.err, ui.calls = errors.New("dialog canceled"), nil
			checkBridge(t, ctx, c, bridgeCase{method: tc.method, params: tc.params, fail: "dialog canceled"})
			if !reflect.DeepEqual(ui.calls, tc.calls) || !reflect.DeepEqual(ui.fakeUI, wantUI) {
				t.Fatalf("error path calls = %#v, UI = %+v; want %#v, %+v", ui.calls, ui.fakeUI, tc.calls, wantUI)
			}
		})
	}
	checkBridge(t, ctx, c, bridgeCase{method: "ui.removeCustomOverlay", params: map[string]any{"id": "panel"}, want: bridgeOK(true)})
	wantUI.overlays = map[string]map[string]any{}
	if !reflect.DeepEqual(ui.fakeUI, wantUI) || !reflect.DeepEqual(ui.calls, dialogs[4].calls) {
		t.Fatalf("UI state after removal = %+v, calls=%#v", ui.fakeUI, ui.calls)
	}
	// Expose only the base interface to exercise optional UI feature fallback.
	c.SetUI(struct{ UI }{ui})
	ui.err, ui.calls = nil, nil
	checkBridge(t, ctx, c, bridgeCase{method: "ui.editor", params: dialogs[3].params, want: bridgeValue("typed")})
	checkBridge(t, ctx, c, bridgeCase{method: "ui.custom", params: overlay, fail: "ui.custom: unavailable"})
	checkBridge(t, ctx, c, bridgeCase{method: "ui.removeCustom", fail: "ui.removeCustom: unavailable"})
	if want := []any{"input", true, "Notes", "first"}; !reflect.DeepEqual(ui.calls, want) || !reflect.DeepEqual(ui.fakeUI, wantUI) {
		t.Fatalf("fallback calls = %#v, UI = %+v; want %#v, %+v", ui.calls, ui.fakeUI, want, wantUI)
	}
	if want := (map[string]any{"spec": map[string]any{"id": "panel"}, "id": "fallback", "width": 10}); !reflect.DeepEqual(overlay, want) {
		t.Fatalf("overlay arguments mutated: %#v, want %#v", overlay, want)
	}
}

func TestProcessRuntimeBridgeCapabilities(t *testing.T) {
	ctx := t.Context()
	c := &RuntimeClient{storage: map[string]any{}}
	key := map[string]any{"key": "theme"}
	set := map[string]any{"key": "theme", "value": "light"}
	request := map[string]any{"url": "https://api.example/items", "method": "post", "opts": map[string]any{"body": "nested"}, "body": "outer", "timeout_ms": 20}
	messages := []any{map[string]any{"role": "user", "content": "Summarize"}}
	opts := map[string]any{"limit": 2}
	complete := map[string]any{"messages": messages, "opts": opts}
	spawn := map[string]any{"role": "reviewer", "prompt": "Review notes", "opts": opts}
	emit := map[string]any{"event": "theme_changed", "payload": "light"}
	for _, tc := range []bridgeCase{
		{method: "net.request", params: map[string]any{"url": ""}, fail: "net.request: invalid http/https URL"},
		{method: "net.request", params: request, fail: "permission denied: net.request(api.example)"},
		{method: "model.complete", params: complete, fail: "permission denied: model.complete"},
		{method: "agent.spawn", params: spawn, fail: "permission denied: agent.spawn(reviewer)"},
		{method: "permission", params: map[string]any{"name": "model"}, want: bridgeValue(false)},
		{method: "session.messages", want: bridgeValue([]any{})},
		{method: "storage.get", params: key, want: bridgeValue(nil)},
		{method: "storage.set", params: set, want: bridgeOK(true)},
		{method: "storage.get", params: key, want: bridgeValue("light")},
		{method: "storage.get", fail: "storage.get: key is required"},
		{method: "storage.set", fail: "storage.set: key is required"},
		{method: "events.emit", fail: "events.emit: event name is required"},
		{method: "events.emit", params: emit, want: bridgeOK(true)},
		{method: "sound.play", fail: "unknown host method: sound.play"},
	} {
		checkBridge(t, ctx, c, tc)
	}
	c.man.Permissions = map[string]any{"net": []string{"api.example"}, "model": true, "agent": true}
	checkBridge(t, ctx, c, bridgeCase{method: "permission", params: map[string]any{"name": "model"}, want: bridgeValue(true)})
	for _, tc := range []bridgeCase{
		{method: "config.get", params: key}, {method: "config.set", params: set}, {method: "config.schema"},
		{method: "net.request", params: request}, {method: "model.complete", params: complete}, {method: "agent.spawn", params: spawn},
	} {
		tc.fail = tc.method + ": unavailable"
		checkBridge(t, ctx, c, tc)
	}

	var calls []any
	var callbackErr error
	record := func(args ...any) error { calls = append(calls, args...); return callbackErr }
	schema := map[string]any{"theme": "string"}
	c.SetCapabilities(LuaCapabilities{
		ConfigGet:       func(key string) (any, error) { return "dark", record("get", key) },
		ConfigSet:       func(key string, value any) error { return record("set", key, value) },
		ConfigSchema:    func() (any, error) { return schema, record("schema") },
		SessionMessages: func() (any, error) { return messages, record("session") },
		NetRequest: func(callCtx context.Context, method, url string, opts map[string]any) (any, error) {
			return "response", record("net", callCtx == ctx, method, url, opts)
		},
		ModelComplete: func(callCtx context.Context, msgs []any, opts map[string]any) (any, error) {
			return "summary", record("model", callCtx == ctx, msgs, opts)
		},
		AgentSpawn: func(callCtx context.Context, role, prompt string, opts map[string]any) (any, error) {
			return "review", record("agent", callCtx == ctx, role, prompt, opts)
		},
		StorageGet: func(key string) (any, bool, error) {
			return "stored", key == "theme", record("store-get", key)
		},
		StorageSet: func(key string, value any) error { return record("store-set", key, value) },
		EmitEvent:  func(name string, payload any) error { return record("emit", name, payload) },
	})
	for _, tc := range []bridgeCase{
		{method: "config.get", params: key, want: bridgeValue("dark"), calls: []any{"get", "theme"}},
		{method: "config.set", params: set, want: bridgeOK(true), calls: []any{"set", "theme", "light"}},
		{method: "config.schema", want: map[string]any{"schema": schema}, calls: []any{"schema"}},
		{method: "session.messages", want: bridgeValue(messages), calls: []any{"session"}},
		{method: "net.request", params: request, want: bridgeValue("response"), calls: []any{"net", true, "POST", "https://api.example/items", map[string]any{"body": "nested", "timeout_ms": 20}}},
		{method: "net.request", params: map[string]any{"url": "https://api.example/items"}, want: bridgeValue("response"), calls: []any{"net", true, "GET", "https://api.example/items", map[string]any{}}},
		{method: "model.complete", params: complete, want: bridgeValue("summary"), calls: []any{"model", true, messages, opts}},
		{method: "agent.spawn", params: spawn, want: bridgeValue("review"), calls: []any{"agent", true, "reviewer", "Review notes", opts}},
		{method: "storage.get", params: key, want: bridgeValue("stored"), calls: []any{"store-get", "theme"}},
		{method: "storage.get", params: map[string]any{"key": "missing"}, want: bridgeValue(nil), calls: []any{"store-get", "missing"}},
		{method: "storage.set", params: map[string]any{"key": "theme", "value": "host-only"}, want: bridgeOK(true), calls: []any{"store-set", "theme", "host-only"}},
		{method: "events.emit", params: emit, want: bridgeOK(true), calls: []any{"emit", "theme_changed", "light"}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			calls, callbackErr = nil, nil
			checkBridge(t, ctx, c, tc)
			if !reflect.DeepEqual(calls, tc.calls) {
				t.Fatalf("calls = %#v, want %#v", calls, tc.calls)
			}
			calls, callbackErr = nil, errors.New("host unavailable")
			tc.fail = "host unavailable"
			switch tc.method {
			case "config.set", "storage.get", "storage.set", "events.emit":
				tc.want = nil
			}
			checkBridge(t, ctx, c, tc)
			if !reflect.DeepEqual(calls, tc.calls) {
				t.Fatalf("error path calls = %#v, want %#v", calls, tc.calls)
			}
		})
	}
	if want := (map[string]any{"theme": "light"}); !reflect.DeepEqual(c.storage, want) {
		t.Fatalf("local storage = %#v, want %#v", c.storage, want)
	}
}

type bridgeBuffer struct{ bytes.Buffer }

func (*bridgeBuffer) Close() error { return nil }

func TestProcessRuntimeBridgeWire(t *testing.T) {
	// Script both directions in memory; no interpreter or subprocess is needed.
	stdout := strings.NewReader(`
{"jsonrpc":"2.0","method":"ui.notify","params":{"text":"ready"}}
{"jsonrpc":"2.0","id":"read","method":"config.get","params":{"key":"theme"}}
{"jsonrpc":"2.0","id":"write","method":"config.set","params":{"key":"theme","value":"light"}}
{"jsonrpc":"2.0","id":1,"result":{"protocol":"we-ext/1"}}
{"jsonrpc":"2.0","id":2,"error":{"code":-32001,"message":"busy"}}
`)
	wire := &bridgeBuffer{}
	ui := &fakeUI{}
	c := &RuntimeClient{stdout: bufio.NewReader(stdout), stdin: wire, timeout: time.Second, dir: t.TempDir()}
	c.SetUI(ui)
	var keys []string
	c.SetCapabilities(LuaCapabilities{ConfigGet: func(key string) (any, error) {
		keys = append(keys, key)
		return "dark", nil
	}})
	info, err := c.Initialize(t.Context())
	if want := (map[string]any{"protocol": "we-ext/1"}); err != nil || !reflect.DeepEqual(info, want) {
		t.Fatalf("Initialize = %#v, %v; want %#v, nil", info, err, want)
	}
	got, err := c.Invoke(t.Context(), "render", nil)
	if got != nil || err == nil || err.Error() != "ext: runtime error -32001: busy" {
		t.Fatalf("Invoke = %s, %v; want nil, runtime error -32001: busy", got, err)
	}
	if !reflect.DeepEqual(keys, []string{"theme"}) || !reflect.DeepEqual(ui, &fakeUI{notify: "ready"}) {
		t.Fatalf("bridge effects = %#v, %+v; want one theme read and ready notification", keys, ui)
	}
	want := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"manifest":null,"permissions":null}}`,
		`{"jsonrpc":"2.0","id":"read","result":{"value":"dark"}}`,
		`{"jsonrpc":"2.0","id":"write","error":{"code":-32000,"message":"config.set: unavailable"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"invoke","params":{"arguments":{},"name":"render"}}`,
	}
	lines := strings.Split(wire.String(), "\n")
	if len(lines) != len(want)+1 || lines[len(lines)-1] != "" {
		t.Fatalf("wire lines = %#v; want %d newline-terminated messages", lines, len(want))
	}
	for i, exp := range want {
		var gotObj, wantObj map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &gotObj); err != nil {
			t.Fatalf("wire line %d: %v", i, err)
		}
		if err := json.Unmarshal([]byte(exp), &wantObj); err != nil {
			t.Fatalf("wire expectation %d: %v", i, err)
		}
		if !reflect.DeepEqual(gotObj, wantObj) {
			t.Errorf("wire line %d = %s, want %s", i, lines[i], exp)
		}
	}
}

func TestProcessRuntimeBridgeWireFailures(t *testing.T) {
	for _, tc := range []struct {
		name, stdout, fail string
		closed             bool
	}{
		{name: "closed transport", closed: true, fail: "ext: write initialize: ext: runtime client closed"},
		{name: "peer ended", fail: "ext: read initialize: EOF"},
		{name: "invalid json", stdout: "not-json\n", fail: "ext: decode response:"},
		{name: "wrong result type", stdout: `{"jsonrpc":"2.0","id":1,"result":false}` + "\n", fail: "ext: decode result:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire := &bridgeBuffer{}
			c := &RuntimeClient{stdin: wire, stdout: bufio.NewReader(strings.NewReader(tc.stdout)), dir: t.TempDir(), closed: tc.closed}
			got, err := c.Initialize(t.Context())
			if got != nil || err == nil || !strings.HasPrefix(err.Error(), tc.fail) {
				t.Fatalf("Initialize = %#v, %v; want nil, %q", got, err, tc.fail)
			}
			want := ""
			if !tc.closed {
				want = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"manifest":null,"permissions":null}}` + "\n"
			}
			if got := wire.String(); got != want {
				t.Fatalf("wire = %q, want %q", got, want)
			}
		})
	}

	wire := &bridgeBuffer{}
	c := &RuntimeClient{stdin: wire}
	if got, err := c.Invoke(t.Context(), " ", nil); got != nil || err == nil || err.Error() != "ext: invoke name is required" {
		t.Fatalf("blank Invoke = %s, %v; want nil and name error", got, err)
	}
	if err := c.Event(t.Context(), " ", nil); err == nil || err.Error() != "ext: event name is required" {
		t.Fatalf("blank Event = %v, want event name error", err)
	}
	if err := c.Event(t.Context(), "session_start", make(chan int)); err == nil || err.Error() != "json: unsupported type: chan int" {
		t.Fatalf("Event with non-JSON payload = %v, want unsupported type", err)
	}
	c.closed = true
	if err := c.Event(t.Context(), "session_start", nil); err == nil || err.Error() != "ext: runtime client closed" {
		t.Fatalf("Event after close = %v, want closed error", err)
	}
	if wire.Len() != 0 || c.nextID != 0 {
		t.Fatalf("rejected calls wrote %q or allocated request ID %d", wire.String(), c.nextID)
	}
}

// EOF: "runtime_bridge_test.go"
