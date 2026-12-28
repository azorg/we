// File: "logging_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/xlog"
	"github.com/azorg/xlog/logx"
)

func TestPromptLogLevelFiltersSlog(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_LOG_LEVEL", "")
	t.Chdir(t.TempDir())
	var diagnostics bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&diagnostics, nil)))
	defer slog.SetDefault(previous)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		slog.Warn("probe warning")
		slog.Error("probe error")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	t.Setenv("WE_LOG_FORMAT", "json")
	t.Setenv("WE_LOG_LEVEL", "debug")
	for _, flags := range [][]string{{"-log-level=error"}, {"--log-level", "warn", "run", "-log-level=error"}, {"-log-format=json", "run", "-log-level=warn"}} {
		args := append(flags, "--no-mcp", "--no-session", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "Привет!")
		code, out, stderr := runMainWithIO(t, "", args...)
		if code != 0 || !slog.Default().Enabled(t.Context(), slog.LevelWarn) || diagnostics.Len() != 0 || strings.TrimSpace(out) != "ok" {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", flags, code, out, stderr)
		}
		wantWarn := flags[len(flags)-1] == "-log-level=warn"
		if strings.Contains(stderr, "probe warning") != wantWarn || strings.Count(stderr, "probe error") != 1 || strings.Contains(stderr, "run start") {
			t.Fatalf("%v: unexpected diagnostics: %q", flags, stderr)
		}
		for line := range strings.Lines(stderr) {
			if !json.Valid([]byte(line)) {
				t.Fatalf("expected JSON log: %q", line)
			}
		}
	}
}

func TestLogLevelFlagAndStructuredLogs(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_VERBOSE", "")
	t.Setenv("WE_LOG_FORMAT", "logfmt")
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
	code, _, errOut = runMainWithIO(t, "", "config", "log-level", "bogus")
	if code != 1 || !strings.Contains(errOut, "log-level must be") {
		t.Errorf("config invalid log-level: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "log-level", "debug")
	if code != 0 || !strings.Contains(out, "config:log-level: debug") {
		t.Fatalf("config set log-level: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "log-level")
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
	t.Setenv("WE_LOG_FORMAT", "logfmt")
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

func TestTranscriptLogRouting(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_LOG_FILE", "")
	t.Setenv("WE_LOG_FORMAT", "")
	t.Setenv("WE_LOG_LEVEL", "info")
	var stderr bytes.Buffer
	var records []string
	w := TranscriptWriter{notify: func(s string) { records = append(records, s) }}
	logger, closeLog, err := buildCommandLog(config.Default(), &stderr, &w, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("config file updated")
	closeLog()
	if stderr.Len() != 0 || len(records) != 1 || !strings.Contains(records[0], "config file updated") || strings.Contains(records[0], "level=INFO") {
		t.Fatalf("unexpected transcript %q stderr=%q", records, stderr.String())
	}
	path := filepath.Join(t.TempDir(), "we.log")
	t.Setenv("WE_LOG_FILE", path)
	logger, closeLog, err = buildCommandLog(config.Default(), &stderr, &w, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("file only")
	closeLog()
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("file only")) || stderr.Len() != 0 || len(records) != 1 {
		t.Fatalf("file route: %v %q %q", err, data, records)
	}
}

func TestNativeLoggerFileOverridesConfigAndPreservesFlagPriority(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_LOG_LEVEL", "info")
	t.Setenv("WE_LOG_PIPE", "")
	t.Setenv("WE_LOG_FILE", "")
	t.Setenv("WE_LOG_FORMAT", "")
	t.Setenv("WE_VERBOSE", "")
	if err := os.WriteFile(filepath.Join(dir, "logger.yaml"), []byte("level: error\nformat: json\ntime-off: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.LogLevel = "warn"
	var stderr bytes.Buffer
	logger, closeLog, err := buildCommandLog(cfg, &stderr, nil, &xlog.Flags{Level: "warn"}, &xlog.Flags{Level: "debug"})
	if err != nil {
		t.Fatal(err)
	}
	defer closeLog()
	logger.Debug("probe")
	if !strings.Contains(stderr.String(), `"level":"DEBUG"`) || strings.Contains(stderr.String(), `"time":`) {
		t.Fatalf("unexpected output: %q", stderr.String())
	}
}

func TestCommandLogTintByDestination(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_LOG_FILE", "")
	t.Setenv("WE_LOG_PIPE", "")
	t.Setenv("WE_LOG_COLOR", "")
	t.Setenv("WE_LOG_FORMAT", "tint")
	for _, tc := range []struct {
		name, env, global, local         string
		file, managed, transcript, color bool
	}{
		{name: "stderr", color: true},
		{name: "transcript", transcript: true, color: true},
		{name: "file", file: true},
		{name: "managed file", file: true, managed: true},
		{name: "managed file with color flag", file: true, managed: true, global: "true", color: true},
		{name: "file with color flag", file: true, local: "true", color: true},
		{name: "file with color env", file: true, env: "true", color: true},
		{name: "stderr without color", env: "false"},
		{name: "transcript without color env", transcript: true, env: "false"},
		{name: "transcript without color flag", transcript: true, global: "true", local: "false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WE_LOG_COLOR", tc.env)
			var stderr, ui strings.Builder
			var transcript *TranscriptWriter
			if tc.transcript {
				transcript = &TranscriptWriter{notify: func(line string) { ui.WriteString(line) }}
			}
			local := xlog.Flags{Level: "info", Color: tc.local}
			path := ""
			if tc.managed {
				dir := t.TempDir()
				t.Setenv("WE_AGENT_DIR", dir)
				if err := os.WriteFile(filepath.Join(dir, "logger.yaml"), []byte("core:\n  file:\n    enabled: true\n"), 0600); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(dir, "logs", "we.log")
			} else if tc.file {
				path = filepath.Join(t.TempDir(), "core.log")
				local.File = path
			}
			logger, closeLog, err := buildCommandLog(config.Default(), &stderr, transcript, &xlog.Flags{Color: tc.global}, &local)
			if err != nil {
				t.Fatal(err)
			}
			logger.Info("tint probe")
			closeLog()
			out := stderr.String() + ui.String()
			if tc.file {
				if out != "" {
					t.Fatalf("file diagnostics leaked to terminal: %q", out)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				out = string(data)
			}
			if !strings.Contains(out, "tint probe") || strings.Contains(out, "\x1b[") != tc.color {
				t.Fatalf("unexpected tint output: %q", out)
			}
		})
	}
}

func TestCommandLogTrace(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_LOG_FILE", "")
	t.Setenv("WE_LOG_PIPE", "")
	t.Setenv("WE_LOG_FORMAT", "logfmt")
	for _, level := range []string{"debug", "trace"} {
		t.Run(level, func(t *testing.T) {
			var stderr bytes.Buffer
			logger, restore, err := startCommandLog(t.Context(), config.Default(), IO{Stderr: &stderr}, &xlog.Flags{Level: level}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer restore()
			if xlog.Current().Slog() != logger.Logger || slog.Default() != logger.Logger {
				t.Fatal("command, xlog and slog do not share the configured logger")
			}
			logger.Trace("successful tool", "error", false)
			slog.Debug("debug probe")
			out := stderr.String()
			if strings.Contains(out, "successful tool") != (level == "trace") ||
				strings.Contains(out, "level=TRACE") != (level == "trace") || !strings.Contains(out, "debug probe") {
				t.Fatalf("unexpected diagnostics at %s: %q", level, out)
			}
		})
	}
}

// newStderrLogger builds an isolated logger for configuration tests.
func newStderrLogger(cfg config.Config, stderr io.Writer) *logx.Logger {
	logger, _, err := buildCommandLog(cfg, stderr, nil, nil, nil)
	if err != nil {
		return logx.NewNop()
	}
	return logger
}

// EOF: "logging_test.go"
