// File: "ext_logger_test.go"

package cmd

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/we/pkg/ext"
)

func waitFileContains(t *testing.T, path, want string) []byte {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), want) {
			return data
		}
		if time.Now().After(deadline) {
			t.Fatalf("log file %s missing %q: %v (%q)", path, want, err, data)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestExtensionLogSinkMasksAndSanitizes(t *testing.T) {
	agentDir := t.TempDir()
	m := ext.Manifest{Name: "demo", Runtime: "lua", Permissions: map[string]any{"log": true}}
	sink, err := newExtensionLogSink(agentDir, m, welog.Config{}, func() string { return "sess-1" })
	if err != nil {
		t.Fatal(err)
	}
	secret := "sk-ant-abcdefghijklmnop1234567890"
	err = sink.Log("info", "line1\nline2 "+secret, map[string]any{
		"route":   "/status",
		"status":  float64(200),
		"ok":      true,
		"api_key": "must-not-appear",
	})
	if err != nil {
		t.Fatal(err)
	}
	sink.Close(extLogDrainTimeout)
	path := filepath.Join(agentDir, "logs", "ext", "demo.log")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("log mode = %o", fi.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, secret) || strings.Contains(text, "must-not-appear") {
		t.Fatalf("secret leaked: %q", text)
	}
	if strings.Contains(text, "line1\nline2") {
		t.Fatalf("control characters not sanitized: %q", text)
	}
	for _, want := range []string{"line1 line2", "route=/status", "ext.status=200", "ext.ok=true", "extension=demo", "session_id=sess-1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
}

func TestExtensionLogSinkRateLimitAndDisabled(t *testing.T) {
	agentDir := t.TempDir()
	m := ext.Manifest{Name: "demo", Runtime: "lua", Permissions: map[string]any{"log": true}}
	sink, err := newExtensionLogSink(agentDir, m, welog.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sink.tokens = 0
	sink.last = time.Now()
	if err := sink.Log("info", "dropped", nil); err != nil {
		t.Fatal(err)
	}
	sink.Close(extLogDrainTimeout)
	if sink.Dropped() != 1 {
		t.Fatalf("dropped = %d, want 1", sink.Dropped())
	}
	if _, err := os.Stat(filepath.Join(agentDir, "logs", "ext", "demo.log")); !os.IsNotExist(err) {
		t.Fatalf("dropped record created log file: %v", err)
	}

	disabled := false
	cfg := welog.Config{Extensions: welog.ExtensionsConfig{Defaults: welog.ExtensionConfig{Enabled: &disabled}}}
	off, err := newExtensionLogSink(agentDir, m, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := off.Log("error", "ignored", nil); err != nil {
		t.Fatal(err)
	}
	off.Close(extLogDrainTimeout)
	if _, err := os.Stat(filepath.Join(agentDir, "logs", "ext", "demo.log")); !os.IsNotExist(err) {
		t.Fatalf("disabled sink created log file: %v", err)
	}
}

func TestExtensionLogSinkRespectsHintsAndOverrides(t *testing.T) {
	agentDir := t.TempDir()
	m := ext.Manifest{Name: "demo", Runtime: "lua", Logger: map[string]any{"level": "warn", "format": "json"}, Permissions: map[string]any{"log": true}}
	cfg := welog.Config{Extensions: welog.ExtensionsConfig{Overrides: map[string]welog.ExtensionConfig{
		"demo": {Level: "debug", Format: "json"},
	}}}
	sink, err := newExtensionLogSink(agentDir, m, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Log("debug", "debug-marker", map[string]any{"k": "v"}); err != nil {
		t.Fatal(err)
	}
	sink.Close(extLogDrainTimeout)
	data, err := os.ReadFile(filepath.Join(agentDir, "logs", "ext", "demo.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"msg":"debug-marker"`) || !strings.Contains(string(data), `"ext.k":"v"`) {
		t.Fatalf("json log = %q", data)
	}
}

func TestConfiguredLoggerFromFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	yamlCfg := `core:
  stderr: "off"
  file:
    enabled: true
    level: debug
    format: json
`
	if err := os.WriteFile(filepath.Join(dir, "logger.yaml"), []byte(yamlCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	logger := newStderrLogger(config.Default(), &stderr)
	logger.Info("file-marker", "k", "v")
	if stderr.Len() != 0 {
		t.Fatalf("stderr not disabled: %q", stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, "logs", "we.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"msg":"file-marker"`) {
		t.Fatalf("file log = %q", data)
	}
}

func TestConfiguredLoggerInvalidFallsBack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "logger.yaml"), []byte("core:\n  stderr: loud\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	logger := newStderrLogger(config.Default(), &stderr)
	logger.Info("fallback-marker")
	if !strings.Contains(stderr.String(), "logger config ignored") {
		t.Fatalf("missing warning: %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "fallback-marker") {
		t.Fatalf("fallback logger did not write stderr: %q", stderr.String())
	}
}

func TestInstalledExtensionLoggerInRun(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_OFFLINE", "")
	extDir := filepath.Join(agentDir, "ext")
	manifest := "name: logdemo\nversion: 0.1.0\napi_version: \"1\"\nruntime: lua\ndescription: Logger demo\nentry: main.lua\npermissions:\n  log: true\n"
	script := `
function register() return {tools={}, commands={}, hooks={"session_start"}} end
function event(name, payload)
  if name == "session_start" then
    we.logger.info("session-start-marker", {workdir = payload.workdir})
  end
end
`
	writeExtFiles(t, extDir, "logdemo", manifest, script)
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"m1","type":"message","role":"assistant","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`)
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	args := []string{"we", "run", "--auto", "--no-session", "--no-mcp", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", srv.URL, "hi"}
	code := Main(args, IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut})
	if code != 0 || calls == 0 {
		t.Fatalf("run code=%d calls=%d out=%q err=%q", code, calls, out.String(), errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(agentDir, "logs", "ext", "logdemo.log"))
	if err != nil {
		t.Fatalf("log file: %v (stderr=%q)", err, errOut.String())
	}
	if !strings.Contains(string(data), "session-start-marker") || !strings.Contains(string(data), "extension=logdemo") {
		t.Fatalf("log = %q", data)
	}
}

func TestExtensionLogSinkQueueDeliversRequestFields(t *testing.T) {
	agentDir := t.TempDir()
	m := ext.Manifest{Name: "queuedemo", Runtime: "lua", Permissions: map[string]any{"log": true}}
	sink, err := newExtensionLogSink(agentDir, m, welog.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if err := sink.Log("info", "queued-record", map[string]any{
			"_we_request_id": "req-123",
			"_we_route":      "/hook",
			"stage":          "test",
		}); err != nil {
			t.Fatal(err)
		}
	}
	sink.Close(extLogDrainTimeout)
	path := filepath.Join(agentDir, "logs", "ext", "queuedemo.log")
	data := waitFileContains(t, path, "queued-record")
	text := string(data)
	for _, want := range []string{"request_id=req-123", "route=/hook", "ext.stage=test"} {
		if !strings.Contains(text, want) {
			t.Fatalf("log missing %q: %q", want, text)
		}
	}
	if strings.Contains(text, "_we_") {
		t.Fatalf("internal field leaked: %q", text)
	}
	count := strings.Count(text, "queued-record")
	if count != 20 {
		t.Fatalf("records = %d, want 20", count)
	}
}

// EOF: "ext_logger_test.go"
