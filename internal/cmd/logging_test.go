// File: "logging_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

func TestLogLevelFlagAndStructuredLogs(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_VERBOSE", "")
	t.Chdir(ws)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()

	// Per-command --log-level debug emits xlog debug records to stderr only.
	code, out, errOut := runMainWithIO(t, "", "run", "--log-level", "debug", "--no-mcp",
		"--api-key", "top-secret-key", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "SECRET-PROMPT-MARKER")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("debug run: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, want := range []string{"level=DEBUG", "run start", "run finish", "anthropic-messages/m1"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("debug log missing %q: %q", want, errOut)
		}
	}
	if strings.Contains(errOut, "SECRET-PROMPT-MARKER") || strings.Contains(errOut, "top-secret-key") {
		t.Errorf("debug log leaked prompt/secret: %q", errOut)
	}
	if strings.Contains(out, "level=DEBUG") {
		t.Errorf("debug log polluted stdout: %q", out)
	}

	// Global --log-level works before the command and JSON stdout stays clean.
	code, out, errOut = runMainWithIO(t, "", "--log-level", "debug", "run", "--mode", "json", "--no-mcp",
		"--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hi")
	if code != 0 {
		t.Fatalf("json debug run: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "level=DEBUG") || !strings.Contains(errOut, "run start") {
		t.Errorf("global debug log missing: %q", errOut)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Errorf("json stdout polluted: %q (%v)", line, err)
		}
	}

	// Invalid levels are rejected with usage error 2.
	code, _, errOut = runMainWithIO(t, "", "--log-level", "bogus", "run", "hi")
	if code != 2 || !strings.Contains(errOut, "invalid --log-level") {
		t.Errorf("global invalid log-level: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "run", "--log-level", "bogus", "hi")
	if code != 2 || !strings.Contains(errOut, "invalid --log-level") {
		t.Errorf("run invalid log-level: code=%d err=%q", code, errOut)
	}

	// Config validation covers log-level too.
	code, _, errOut = runMainWithIO(t, "", "config", "set", "config:log-level", "bogus")
	if code != 1 || !strings.Contains(errOut, "log-level must be") {
		t.Errorf("config invalid log-level: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:log-level", "debug")
	if code != 0 || !strings.Contains(out, "config:log-level: debug") {
		t.Fatalf("config set log-level: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "get", "config:log-level")
	if code != 0 || strings.TrimSpace(out) != "debug" {
		t.Errorf("config get log-level: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestTUIExecutorStructuredLogs(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_VERBOSE", "")
	t.Chdir(ws)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"tui ok"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: llm.APIOpenAICompletions, BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m1": {}}},
	}
	cfg.DefaultModel = "mock/m1"
	if err := config.Save(filepath.Join(agentDir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMainWithIO(t, "hello\n/quit\n", "tui", "--log-level", "debug", "--no-session")
	if code != 0 || !strings.Contains(out, "tui ok") {
		t.Fatalf("tui debug run: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "level=DEBUG") || !strings.Contains(errOut, "tui request") || !strings.Contains(errOut, "model=mock/m1") {
		t.Errorf("tui debug log missing: %q", errOut)
	}
	if strings.Contains(errOut, "hello") {
		t.Errorf("tui debug log leaked prompt: %q", errOut)
	}
}

func TestConfigureSlogSinkSuppressesTerminalLibraryLogs(t *testing.T) {
	prev := slog.Default()
	defer slog.SetDefault(prev)
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))

	restore := configureSlogSink(true)
	slog.Info("config file updated", "fileName", "models.yaml", "changed", 6)
	restore()
	if buf.Len() != 0 {
		t.Fatalf("slog leaked during quiet TUI: %q", buf.String())
	}

	// Restoring and non-quiet mode keep stderr logging active.
	slog.Info("after restore")
	if !strings.Contains(buf.String(), "after restore") {
		t.Fatalf("slog not restored: %q", buf.String())
	}
	buf.Reset()
	restore = configureSlogSink(false)
	slog.Info("line mode log")
	restore()
	if !strings.Contains(buf.String(), "line mode log") {
		t.Fatalf("non-quiet slog suppressed: %q", buf.String())
	}
}

// EOF: "logging_test.go"
