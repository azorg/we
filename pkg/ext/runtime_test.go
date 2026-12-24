// File: "runtime_test.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRuntimePython(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "pyruntime", "python")
	if err != nil {
		t.Fatal(err)
	}
	py := `import sys, json
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    req = json.loads(line)
    if "id" not in req:
        if req.get("method") == "event":
            sys.stderr.write("event " + str(req.get("params", {}).get("event", "")) + "\n")
        continue
    m = req.get("method", "")
    if m == "initialize":
        res = {"name": "pyruntime", "protocol": "we-ext/1"}
    elif m == "register":
        res = {"tools": [{"name": "echo"}], "commands": [{"name": "hi"}], "hooks": ["session_start"]}
    elif m == "invoke":
        res = {"ok": True, "name": req.get("params", {}).get("name"), "arguments": req.get("params", {}).get("arguments")}
    elif m == "shutdown":
        res = {"bye": True}
    else:
        res = {}
    sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": req["id"], "result": res}) + "\n")
    sys.stdout.flush()
`
	if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte(py), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	c, err := StartRuntime(dir, m)
	if err != nil {
		t.Skipf("python runtime unavailable: %v", err)
	}
	defer func() { _ = c.Close() }()
	ctx := context.Background()
	info, err := c.Initialize(ctx)
	if err != nil || info["protocol"] != "we-ext/1" {
		t.Fatalf("Initialize = %v err=%v", info, err)
	}
	reg, err := c.Register(ctx)
	if err != nil || len(reg.Tools) != 1 || len(reg.Hooks) != 1 {
		t.Fatalf("Register = %+v err=%v", reg, err)
	}
	res, err := c.Invoke(ctx, "echo", map[string]any{"text": "hi"})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(res, &out); err != nil || out["name"] != "echo" {
		t.Fatalf("Invoke result = %s err=%v", string(res), err)
	}
	if err := c.Event(ctx, "session_start", map[string]any{"id": "s1"}); err != nil {
		t.Fatalf("Event: %v", err)
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestRuntimePythonUnavailable(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "pyunavail", "python")
	if err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	_, err = StartRuntime(dir, m)
	var unavailable *RuntimeUnavailableError
	if err == nil || !errors.As(err, &unavailable) || !strings.Contains(err.Error(), "runtime unavailable") {
		t.Fatalf("StartRuntime without python3 = %v", err)
	}
}

func TestRuntimeGoRequiresExecutable(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "goruntime", "go")
	if err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if _, err := StartRuntime(dir, m); err == nil || !strings.Contains(err.Error(), "not executable") {
			t.Fatalf("non-executable go entry = %v", err)
		}
	}
}

func TestRuntimeGoUsesBuiltSiblingBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell wrapper test is POSIX-only")
	}
	base := t.TempDir()
	dir, err := New(base, "gobuilt", "go")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate `go build -o main main.go` with a tiny executable wrapper.
	script := `import sys, json
for line in sys.stdin:
    req = json.loads(line) if line.strip() else {}
    if "id" not in req: continue
    res = {"name":"gobuilt","protocol":"we-ext/1"} if req.get("method")=="initialize" else {}
    sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":req["id"],"result":res})+"\n"); sys.stdout.flush()
`
	py := filepath.Join(dir, "server.py")
	if err := os.WriteFile(py, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "main")
	if err := os.WriteFile(main, []byte("#!/bin/sh\nexec python3 "+py+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	c, err := StartRuntime(dir, m)
	if err != nil {
		t.Skipf("python3 unavailable: %v", err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.Initialize(context.Background()); err != nil {
		t.Fatalf("Initialize via built main: %v", err)
	}
}

func TestRuntimeGoExecutableWrapper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell wrapper test is POSIX-only")
	}
	base := t.TempDir()
	dir, err := New(base, "gowrap", "go")
	if err != nil {
		t.Fatal(err)
	}
	py := filepath.Join(dir, "server.py")
	script := `import sys, json
for line in sys.stdin:
    req = json.loads(line) if line.strip() else {}
    if "id" not in req: continue
    res = {"ok": True} if req.get("method") == "initialize" else {}
    sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":req["id"],"result":res})+"\n"); sys.stdout.flush()
`
	if err := os.WriteFile(py, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dir, "main.go")
	wrapper := "#!/bin/sh\nexec python3 " + py + " \"$@\"\n"
	if err := os.WriteFile(entry, []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	c, err := StartRuntime(dir, m)
	if err != nil {
		t.Skipf("python3 unavailable: %v", err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.Initialize(context.Background()); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := c.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestRuntimeLuaUnavailable(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "luaruntime", "lua")
	if err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	_, err = StartRuntime(dir, m)
	var unavailable *RuntimeUnavailableError
	if err == nil || !errors.As(err, &unavailable) {
		t.Fatalf("lua runtime = %v, want RuntimeUnavailableError", err)
	}
}

func TestRuntimeProcessUIApiAndCapabilities(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "pyruntimeui", "python")
	if err != nil {
		t.Fatal(err)
	}
	py := `import sys, json
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    req = json.loads(line)
    if "id" not in req:
        if req.get("method") == "event":
            sys.stdout.write(json.dumps({"jsonrpc":"2.0","method":"ui.notify","params":{"text":"from-event"}})+"\n")
            sys.stdout.flush()
        continue
    m = req.get("method", "")
    if m == "initialize":
        res = {"protocol":"we-ext/1"}
    elif m == "register":
        res = {"tools":[{"name":"probe"}],"commands":[],"hooks":["ping"]}
    elif m == "invoke":
        res = {}
        if req.get("params", {}).get("name") == "probe":
            sys.stdout.write(json.dumps({"jsonrpc":"2.0","method":"ui.status","params":{"text":"busy"}})+"\n")
            sys.stdout.flush()
            sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":900,"method":"config.get","params":{"key":"theme"}})+"\n")
            sys.stdout.flush()
            line2 = sys.stdin.readline()
            resp = json.loads(line2) if line2.strip() else {}
            res = {"value": resp.get("result", {}).get("value")}
    elif m == "shutdown":
        res = {"bye": True}
    else:
        res = {}
    sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":req["id"],"result":res})+"\n")
    sys.stdout.flush()
`
	if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte(py), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	m.Permissions = map[string]any{"model": true}
	c, err := StartRuntime(dir, m)
	if err != nil {
		t.Skipf("python runtime unavailable: %v", err)
	}
	defer func() { _ = c.Close() }()
	ui := &fakeUI{}
	c.SetUI(ui)
	c.SetCapabilities(LuaCapabilities{
		ConfigGet: func(key string) (any, error) {
			if key == "theme" {
				return "dark", nil
			}
			return nil, nil
		},
	})
	ctx := context.Background()
	if _, err := c.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if _, err := c.Register(ctx); err != nil {
		t.Fatalf("Register: %v", err)
	}
	raw, err := c.Invoke(ctx, "probe", nil)
	if err != nil {
		t.Fatalf("Invoke probe: %v", err)
	}
	var probe map[string]any
	if err := json.Unmarshal(raw, &probe); err != nil || probe["value"] != "dark" {
		t.Fatalf("Invoke probe = %s err=%v", raw, err)
	}
	if ui.status != "busy" {
		t.Errorf("ui status = %q", ui.status)
	}
	if err := c.Event(ctx, "ping", map[string]any{}); err != nil {
		t.Fatalf("Event: %v", err)
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if ui.notify != "from-event" {
		t.Errorf("ui notify = %q", ui.notify)
	}
}

// EOF: "runtime_test.go"

func TestRuntimeBridgeEditorAndOverlay(t *testing.T) {
	ui := &fakeUI{editor: "a\nb"}
	c := &RuntimeClient{ui: ui}
	res, err := c.handleServerMethod(context.Background(), "ui.editor", map[string]any{"title": "t", "default": "x"})
	if err != nil {
		t.Fatalf("ui.editor: %v", err)
	}
	if m, ok := res.(map[string]any); !ok || m["value"] != "a\nb" {
		t.Errorf("ui.editor result = %+v", res)
	}
	_, err = c.handleServerMethod(context.Background(), "ui.custom", map[string]any{
		"id": "p1", "anchor": "center", "text": "hello", "visible": true, "blocked": true,
	})
	if err != nil {
		t.Fatalf("ui.custom: %v", err)
	}
	if len(ui.overlays) != 1 || ui.overlays["p1"] == nil {
		t.Fatalf("overlays = %+v", ui.overlays)
	}
	if _, err := c.handleServerMethod(context.Background(), "ui.removeCustom", map[string]any{"id": "p1"}); err != nil {
		t.Fatalf("ui.removeCustom: %v", err)
	}
	if len(ui.overlays) != 0 {
		t.Fatalf("overlay not removed")
	}
}
