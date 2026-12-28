// File: "xlog_test.go"

package cmd

import (
	"bytes"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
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

// EOF: "xlog_test.go"
