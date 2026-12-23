// File: "ext_lua_conformance_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
)

func TestLuaAPIConformance(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("CONFORMANCE_SECRET", "conf-value")
	if err := os.WriteFile(filepath.Join(ws, "input.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	models := `default-model: mock/m1
providers:
  mock:
    api: openai-completions
    base-url: http://127.0.0.1:1/v1
    models:
      m1: {}
      m2: {name: "M2", context-window: 64000}
`
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	probeDir := t.TempDir()
	probe := filepath.Join(probeDir, "conformance-probe")
	if err := os.WriteFile(probe, []byte("#!/bin/sh\nprintf ok\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", probeDir+":"+os.Getenv("PATH"))

	manifest, err := os.ReadFile(filepath.Join("..", "..", "extensions", "conformance", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "extensions", "conformance", "main.lua"))
	if err != nil {
		t.Fatal(err)
	}
	extDir := writeExtFiles(t, filepath.Join(agentDir, "ext"), "conformance", string(manifest), string(script))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("pong"))
	}))
	defer srv.Close()

	ui := &recordingExtUI{}
	host := newExtHost(ws, false, 3*time.Second, ui)
	sess := &session.Session{Header: session.Header{ID: "sess-conf", Cwd: ws}}
	host.session = func() *session.Session { return sess }
	host.modelRef = "mock/m1"
	modelState := &fakeModelState{current: "mock/m1"}
	host.modelState = func() extensionModelState { return modelState }
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{extDir}, true, 3*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	res.dispatch(context.Background(), "session_start", map[string]any{"session_id": "sess-conf"})
	res.dispatch(context.Background(), "usage", map[string]any{
		"session_id": "sess-conf", "model": "mock/m1", "usage": map[string]any{"total_tokens": 15},
	})
	tool, ok := reg.Get("conformance_probe")
	if !ok {
		t.Fatalf("conformance_probe missing: %v", reg.SortedNames())
	}
	input, _ := json.Marshal(map[string]any{"url": srv.URL, "model_ref": "mock/m2", "run_exec": true})
	callRes, err := tool.Handler(context.Background(), ws, input, tools.StrictPolicy())
	if err != nil || callRes.IsError {
		t.Fatalf("probe = %+v err=%v", callRes, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(callRes.Output), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"session_id":       "sess-conf",
		"workdir":          ws,
		"storage_list":     "b,c,k",
		"storage_prefixed": "a:b,a:c,a:k",
		"storage_deleted":  true,
		"session_step":     float64(1),
		"session_deleted":  true,
		"fs_initial":       "hello",
		"fs_list":          "input.txt,output.txt",
		"setting_before":   "standard",
		"setting_written":  true,
		"setting_after":    "strict",
		"db_value":         float64(42),
		"db_list":          "conformance",
		"secret":           "conf-value",
		"net_status":       float64(200),
		"net_body":         "pong",
		"exec_code":        float64(0),
		"exec_stdout":      "ok",
		"model_count":      float64(2),
		"model_before":     "mock/m1",
		"model_selected":   true,
		"model_after":      "mock/m2",
		"event_count":      float64(2),
		"event_names":      "session_start,usage",
		"usage_total":      float64(15),
	}
	for key, expected := range want {
		if out[key] != expected {
			t.Errorf("%s = %#v, want %#v", key, out[key], expected)
		}
	}
	if theme, _ := out["theme"].(string); strings.TrimSpace(theme) == "" {
		t.Errorf("theme = %#v", out["theme"])
	}
	if data, _ := os.ReadFile(filepath.Join(ws, "output.txt")); string(data) != "hello!" {
		t.Errorf("output.txt = %q", data)
	}
	if ui.notify != "conformance" || ui.header != "conformance" {
		t.Errorf("ui notify=%q header=%q", ui.notify, ui.header)
	}
	logData, err := os.ReadFile(filepath.Join(agentDir, "logs", "ext", "conformance.log"))
	if err != nil {
		t.Fatalf("log file: %v", err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "conformance-log") || !strings.Contains(logText, "extension=conformance") {
		t.Fatalf("log = %q", logText)
	}
	if strings.Contains(logText, "sk-ant-abcdefghijklmnop1234567890") {
		t.Fatalf("synthetic token leaked into log: %q", logText)
	}
}

// EOF: "ext_lua_conformance_test.go"
