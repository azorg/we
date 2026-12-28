// File: "xlog_test.go"

package cmd

import (
	"bytes"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/xlog"
)

func TestCommandLogTLSWarning(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_LOG_FILE", "")
	t.Setenv("WE_LOG_FORMAT", "logfmt")
	prev := slog.Default()
	for _, level := range []string{"error", "warn"} {
		srv := httptest.NewTLSServer(http.NotFoundHandler())
		defer srv.Close()
		var logs bytes.Buffer
		logger, restore, err := startCommandLog(t.Context(), config.Default(), IO{Stderr: &logs}, &xlog.Flags{Level: level}, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = llm.NewClient(llm.ProviderSpec{API: llm.APIOpenAICompletions, BaseURL: srv.URL, TLSInsecure: true}, "m1")
		logger.Warn("core warning")
		slog.Error("visible error")
		restore()
		if err != nil || slog.Default() != prev || strings.Contains(logs.String(), "tls-insecure") != (level == "warn") || strings.Contains(logs.String(), "core warning") != (level == "warn") || !strings.Contains(logs.String(), "visible error") {
			t.Fatalf("level=%s err=%v logs=%q", level, err, logs.String())
		}
	}
}

func TestLogFlagParity(t *testing.T) {
	reference := flag.NewFlagSet("xlog", flag.ContinueOnError)
	xlog.FlagSet(reference)
	actual := flag.NewFlagSet("run", flag.ContinueOnError)
	var r resourceFlags
	r.bind(actual)
	reference.VisitAll(func(f *flag.Flag) {
		if actual.Lookup(f.Name) == nil {
			t.Errorf("missing flag %s", f.Name)
		}
	})
}

func TestLogRejectUnsafeOutput(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	for _, arg := range []string{"--log-pipe=stdout", "-log-format=default", "-log-file-mode=0644"} {
		code, stdout, stderr := runMainWithIO(t, "", arg, "run", "--mode=json", "--no-session", "--no-mcp", "--offline", "hi")
		if code != 2 || stdout != "" || !strings.Contains(stderr, "logging:") {
			t.Errorf("%s: %d %q %q", arg, code, stdout, stderr)
		}
	}
	w := TranscriptWriter{notify: func(string) {}}
	if w.IsRotatable() || w.Rotate() != nil || w.Close() != nil {
		t.Fatal("unexpected transcript lifecycle")
	}
	if _, _, err := buildCommandLog(config.Default(), io.Discard, &w, nil, &xlog.Flags{Pipe: "stderr"}); err == nil {
		t.Fatal("raw TUI stderr was accepted")
	}
}

// Exercise both boolean states, including the legacy SOURCE alias. The four
// rate-limit options are flags only in xlog v1.5.0.
func TestXlogSettingsMatrix(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_VERBOSE", "")
	cfg := config.Default()
	settings := welog.Config{}
	ref := flag.NewFlagSet("reference", flag.ContinueOnError)
	xlog.FlagSet(ref)
	envKey := func(name string) string { return "WE_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_")) }
	ref.VisitAll(func(f *flag.Flag) { t.Setenv(envKey(f.Name), "") })
	base := applyCommandLogOverrides(baseCommandLogConfig(cfg, settings, false), nil, nil)
	if base.Format != "tint" {
		t.Fatalf("default format: %s", base.Format)
	}
	ref.VisitAll(func(f *flag.Flag) {
		t.Run(f.Name, func(t *testing.T) {
			values := []string{"true", "false"}
			switch f.Name {
			case "log-level":
				values = []string{"error"}
			case "log-format":
				values = []string{"json"}
			case "log-file":
				values = []string{"test.log"}
			case "log-file-mode":
				values = []string{"600"}
			case "log-pipe":
				values = []string{"null"}
			case "log-time-format":
				values = []string{"15:04"}
			case "log-rotate-max-size", "log-rotate-max-age", "log-rotate-max-backups", "log-rate-limit-max-num", "log-rate-limit-interval-ms", "log-rate-limit-flush-period-ms":
				values = []string{"7"}
			}
			for _, value := range values {
				key := envKey(f.Name)
				if !strings.HasPrefix(f.Name, "log-rate-limit") {
					t.Setenv(key, value)
					want := base
					xlog.Env(&want, "WE_LOG")
					if got := applyCommandLogOverrides(baseCommandLogConfig(cfg, settings, false), nil, nil); !reflect.DeepEqual(got, want) {
						t.Errorf("%s=%s: got %+v, want %+v", key, value, got, want)
					}
					t.Setenv(key, "")
				}
				fs := flag.NewFlagSet("command", flag.ContinueOnError)
				var r resourceFlags
				r.bind(fs)
				if err := fs.Parse([]string{"--" + f.Name + "=" + value}); err != nil {
					t.Fatal(err)
				}
				want := base
				r.logFlags.UpdateConfig(&want)
				for _, got := range []xlog.Config{applyCommandLogOverrides(baseCommandLogConfig(cfg, settings, false), r.logFlags, nil), applyCommandLogOverrides(baseCommandLogConfig(cfg, settings, false), nil, r.logFlags)} {
					if !reflect.DeepEqual(got, want) {
						t.Errorf("%s=%s: got %+v, want %+v", f.Name, value, got, want)
					}
				}
			}
		})
	})
}

func TestXlogPriority(t *testing.T) {
	t.Setenv("WE_VERBOSE", "")
	t.Setenv("WE_LOG_LEVEL", "")
	cfg := config.Default()
	cfg.LogLevel = "error"
	var settings welog.Config
	var global, local *xlog.Flags
	check := func(want string) {
		t.Helper()
		if got := applyCommandLogOverrides(baseCommandLogConfig(cfg, settings, false), global, local).Level; got != want {
			t.Fatalf("level = %s, want %s", got, want)
		}
	}
	check("error")
	settings.Core.Stderr = "warn"
	check("warn")
	t.Setenv("WE_LOG_LEVEL", "info")
	check("info")
	t.Setenv("WE_VERBOSE", "1")
	check("debug")
	global = &xlog.Flags{Level: "error"}
	check("error")
	local = &xlog.Flags{Level: "trace"}
	check("trace")
}

func TestXlogDisabledAndRestore(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_LOG_FILE", "")
	t.Setenv("WE_LOG_PIPE", "null")
	t.Setenv("WE_LOG_LEVEL", "debug")
	var stderr bytes.Buffer
	prev, prevX := slog.Default(), xlog.Current()
	logger, restore, err := startCommandLog(t.Context(), config.Default(), IO{Stderr: &stderr}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	logger.Error("core")
	slog.Error("slog")
	xlog.Current().Error("xlog")
	restore()
	if stderr.Len() != 0 || slog.Default() != prev || xlog.Current() != prevX {
		t.Fatalf("disabled output or logger restoration failed: %q", stderr.String())
	}
}

// EOF: "xlog_test.go"
