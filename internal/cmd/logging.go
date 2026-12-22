// File: "logging.go"

package cmd

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/xlog"
)

// validLogLevel reports whether level is a supported logger level.
func validLogLevel(level string) bool {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug", "info", "warn", "warning", "error":
		return true
	}
	return false
}

// normalizeLogLevel maps aliases and defaults to a canonical level.
func normalizeLogLevel(level string) string {
	switch v := strings.ToLower(strings.TrimSpace(level)); v {
	case "":
		return welog.DefaultLevel
	case "warning":
		return "warn"
	default:
		return v
	}
}

// effectiveLogLevel resolves WE_LOG_LEVEL over config log-level.
func effectiveLogLevel(cfg config.Config) string {
	level := strings.TrimSpace(os.Getenv("WE_LOG_LEVEL"))
	if level == "" {
		level = strings.TrimSpace(cfg.LogLevel)
	}
	return normalizeLogLevel(level)
}

// newStderrLogger builds the structured xlog logger for CLI diagnostics.
// Logs go to stderr so JSON/RPC stdout stays protocol-clean. An optional
// logger.yaml/json switches to configured stderr/file sinks; without it the
// legacy WE_LOG_LEVEL/WE_LOG_FILE behavior is preserved.
func newStderrLogger(cfg config.Config, stderr io.Writer) welog.Logger {
	agentDir := cfg.EffectiveAgentDir()
	logCfg, found, err := welog.LoadConfig(agentDir)
	if err != nil {
		if stderr != nil {
			fmt.Fprintf(stderr, "we: logger config ignored: %v\n", err)
		}
	} else if found {
		return configuredLogger(agentDir, cfg, stderr, logCfg)
	}
	level := effectiveLogLevel(cfg)
	if path := strings.TrimSpace(os.Getenv("WE_LOG_FILE")); path != "" {
		return welog.NewFile(level, path, welog.DefaultRotateMaxSize, welog.DefaultRotateMaxAge, welog.DefaultRotateMaxBackups)
	}
	return welog.New(level, stderr)
}

func configuredLogger(agentDir string, cfg config.Config, stderr io.Writer, logCfg welog.Config) welog.Logger {
	core := logCfg.ResolveCore()
	stderrLevel := core.StderrLevel
	if env := strings.TrimSpace(os.Getenv("WE_LOG_LEVEL")); env != "" {
		stderrLevel = normalizeLogLevel(env)
	}
	if stderrLevel == "" {
		stderrLevel = effectiveLogLevel(cfg)
	}
	var sinks []*xlog.Logger
	if stderrLevel != "off" {
		sinks = append(sinks, welog.New(stderrLevel, stderr))
	}
	if core.FileEnabled {
		logsDir := filepath.Join(agentDir, "logs")
		writer, err := welog.NewRotatingWriterBudget(logsDir, "we.log", core.Rotation, logsDir)
		if err != nil {
			if stderr != nil {
				fmt.Fprintf(stderr, "we: logger file disabled: %v\n", err)
			}
		} else {
			sinks = append(sinks, welog.NewWriterLogger(core.FileLevel, core.FileFormat, writer))
		}
	}
	if len(sinks) == 0 {
		return welog.Nop()
	}
	return welog.Multi(sinks...)
}

// tuiLogWriter avoids writing logs to the terminal while a raw/fullscreen TUI
// owns stdout; line mode and non-TTY runs keep stderr logs.
func tuiLogWriter(stdout, stderr io.Writer) io.Writer {
	if f, ok := stdout.(*os.File); ok && cliui.IsTerminal(f) {
		return io.Discard
	}
	return stderr
}

// configureSlogSink prevents third-party library diagnostics using the global
// log/slog logger (for example yconf "config file updated") from writing over
// an interactive TUI terminal. When the TUI owns the terminal (quiet=true),
// the default logger is replaced with a discard handler for the TUI run and
// restored afterwards; line-mode/non-TTY runs keep their stderr logs.
func configureSlogSink(quiet bool) (restore func()) {
	if !quiet {
		return func() {}
	}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	return func() { slog.SetDefault(prev) }
}

// EOF: "logging.go"
