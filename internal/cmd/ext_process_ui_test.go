// File: "ext_process_ui_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

type recordingExtUI struct {
	notify, status, header, footer string
}

func (u *recordingExtUI) Notify(text string)                                       { u.notify = text }
func (u *recordingExtUI) SetStatus(text string)                                    { u.status = text }
func (u *recordingExtUI) SetWidget(_, _ string)                                    {}
func (u *recordingExtUI) SetHeader(text string)                                    { u.header = text }
func (u *recordingExtUI) SetFooter(text string)                                    { u.footer = text }
func (u *recordingExtUI) SetWorkingMessage(_ string)                               {}
func (u *recordingExtUI) SetWorkingIndicator(_ string)                             {}
func (u *recordingExtUI) SetHiddenThinkingLabel(_ string)                          {}
func (u *recordingExtUI) Select(context.Context, string, []string) (string, error) { return "opt", nil }
func (u *recordingExtUI) Confirm(context.Context, string) (bool, error)            { return true, nil }
func (u *recordingExtUI) Input(context.Context, string, string) (string, error)    { return "in", nil }

func TestPythonExtensionUIBridgeAndCapabilities(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable: process runtime not exercised")
	}
	if _, err := findBwrapForTest(); err != nil {
		t.Skipf("bubblewrap unavailable: process runtime not exercised (%v)", err)
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := os.WriteFile(filepath.Join(agentDir, "config.yaml"), []byte("theme: light\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(agentDir, "ext")
	dir := filepath.Join(root, "pyui")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `name: pyui
version: 0.1.0
api_version: "1"
runtime: python
description: python UI bridge test
entry: main.py
permissions: {}
provides: {}
`
	py := `import sys, json
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    req = json.loads(line)
    if "id" not in req:
        continue
    method = req.get("method", "")
    params = req.get("params") or {}
    if method == "initialize":
        result = {"name": "pyui", "protocol": "we-ext/1"}
    elif method == "register":
        result = {"tools": [{"name": "ui_probe", "description": "ui probe"}], "commands": [], "hooks": []}
    elif method == "invoke":
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "method": "ui.notify", "params": {"text": "py-notify"}}) + "\n")
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "method": "ui.status", "params": {"text": "py-status"}}) + "\n")
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "method": "ui.setHeader", "params": {"text": "py-header"}}) + "\n")
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "method": "ui.setFooter", "params": {"text": "py-footer"}}) + "\n")
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": 900, "method": "config.get", "params": {"key": "theme"}}) + "\n")
        sys.stdout.flush()
        resp = {}
        for _ in range(4):
            nxt = sys.stdin.readline()
            if not nxt:
                break
            try:
                parsed = json.loads(nxt)
            except Exception:
                continue
            if parsed.get("id") == 900:
                resp = parsed
                break
        theme = ((resp.get("result") or {}).get("value"))
        result = {"ok": True, "theme": theme}
    elif method == "shutdown":
        result = {"bye": True}
    else:
        result = {}
    sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": req["id"], "result": result}) + "\n")
    sys.stdout.flush()
    if method == "shutdown":
        break
`
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte(py), 0o644); err != nil {
		t.Fatal(err)
	}
	ui := &recordingExtUI{}
	host := newExtHost(ws, false, 3*time.Second, ui)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{dir}, true, 3*time.Second, host)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	defer res.cleanup()
	tool, ok := reg.Get("ui_probe")
	if !ok {
		t.Fatalf("ui_probe tool missing: %v warnings=%v", reg.SortedNames(), res.warnings)
	}
	callRes, err := tool.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("ui_probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatalf("python invocation result = %s: %v", callRes.Output, err)
	}
	if out["theme"] != "light" || out["ok"] != true {
		t.Fatalf("python invocation result = %s", callRes.Output)
	}
	if ui.notify != "py-notify" || ui.status != "py-status" || ui.header != "py-header" || ui.footer != "py-footer" {
		t.Errorf("process UI bridge calls = %+v", ui)
	}
}

func findBwrapForTest() (string, error) {
	if p := os.Getenv("WE_BWRAP"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	for _, p := range []string{"/usr/bin/bwrap", "/bin/bwrap"} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return exec.LookPath("bwrap")
}

// EOF: "ext_process_ui_test.go"
