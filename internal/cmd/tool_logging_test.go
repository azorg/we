// File: "tool_logging_test.go"

package cmd

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/xlog/logx"
)

func TestToolStartLogsDeclaredArgNamesOnly(t *testing.T) {
	registry := tools.NewRegistry()
	registry.Register(tools.Tool{Name: "example", Schema: map[string]any{
		"properties": map[string]any{"path": map[string]any{}, "limit": map[string]any{}},
	}})
	event := core.Event{Tool: "example", Input: `{"path":"private-value","unknown-value":"ignored","limit":5}`}
	for _, level := range []slog.Level{slog.LevelInfo, slog.LevelDebug, logx.LevelTrace} {
		var out bytes.Buffer
		logger := logx.New(slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: level})))
		logToolStart(logger, "tool start", registry, event)
		if level == slog.LevelInfo {
			if out.Len() != 0 {
				t.Fatalf("duplicate tool output at INFO: %s", out.String())
			}
			continue
		}
		if got := out.String(); !strings.Contains(got, `"arg_names":["limit","path"]`) || strings.Contains(got, "private-value") || strings.Contains(got, "unknown-value") {
			t.Fatalf("unexpected tool diagnostics: %s", got)
		}
	}
}

func TestToolEndLogsOnlyAtDebugOrTrace(t *testing.T) {
	for _, level := range []slog.Level{slog.LevelInfo, slog.LevelDebug, logx.LevelTrace} {
		var out bytes.Buffer
		logger := logx.New(slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: level})))
		logToolEnd(logger, "finished", core.Event{Tool: "example"})
		logToolEnd(logger, "failed", core.Event{Tool: "example", IsError: true})
		if got := out.String(); strings.Contains(got, `"msg":"finished"`) != (level == logx.LevelTrace) ||
			strings.Contains(got, `"msg":"failed"`) != (level <= slog.LevelDebug) {
			t.Fatalf("unexpected tool diagnostics at %v: %s", level, got)
		}
	}
}

// EOF: "tool_logging_test.go"
