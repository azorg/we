// File: "logging.go"

package cmd

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/we/internal/tui"
	"github.com/azorg/xlog"
)

type logFlagsKey struct{}

func validLogLevel(level string) bool {
	_, err := xlog.ParseLevel(level)
	return err == nil || strings.EqualFold(level, "warning")
}

// commandLogConfig applies only explicit overrides, without changing the process environment.
func commandLogConfig(cfg config.Config, settings welog.Config, global, local *xlog.Flags, file bool) xlog.Config {
	c := xlog.DefaultConfig()
	// The empty pipe means automatic routing, not xlog's stdout fallback.
	c.Pipe = ""
	c.FileMode = "0600"
	c.Level = cfg.LogLevel
	if c.Level == "" {
		c.Level = welog.DefaultLevel
	}
	core := settings.ResolveCore()
	c.Rotate.MaxSize = core.Rotation.MaxSizeMB
	c.Rotate.MaxAge = core.Rotation.MaxAgeDays
	c.Rotate.MaxBackups = core.Rotation.MaxBackups
	if file {
		if settings.Core.File.Level != "" {
			c.Level = core.FileLevel
		}
		if settings.Core.File.Format != "" {
			c.Format = core.FileFormat
		}
	} else if core.StderrLevel != "" {
		c.Level = core.StderrLevel
	}
	xlog.Env(&c, "WE_LOG")
	if verboseMode() {
		c.Level = "debug"
	}
	for _, flags := range []*xlog.Flags{global, local} {
		if flags != nil {
			flags.UpdateConfig(&c)
		}
	}
	if strings.EqualFold(c.Level, "warning") {
		c.Level = "warn"
	}
	return c
}

func validateLogConfig(c xlog.Config, interactive bool) error {
	if c.Level != "off" && !validLogLevel(c.Level) {
		return fmt.Errorf("invalid --log-level %q", c.Level)
	}
	switch strings.ToLower(c.Format) {
	case "json", "prod", "text", "logfmt", "tint", "tinted", "human":
	default:
		return fmt.Errorf("unsupported or stdout-only --log-format %q", c.Format)
	}
	switch c.Pipe {
	case "", "null", "nil":
	case "stderr":
		if interactive {
			return fmt.Errorf("--log-pipe=stderr conflicts with interactive TUI")
		}
	default:
		return fmt.Errorf("unsupported --log-pipe %q: stdout is reserved", c.Pipe)
	}
	if c.FileMode != "0600" && c.FileMode != "600" {
		return fmt.Errorf("log files require mode 0600")
	}
	if c.File != "" {
		info, err := os.Lstat(c.File)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0) {
			return fmt.Errorf("log path must be a private regular file")
		}
	}
	return nil
}

// buildCommandLog keeps the existing aggregate budget for managed log files.
func buildCommandLog(cfg config.Config, stderr io.Writer, transcript *TranscriptWriter, global, local *xlog.Flags) (*slog.Logger, func(), error) {
	dir := cfg.EffectiveAgentDir()
	settings, _, err := welog.LoadConfig(dir)
	if err != nil {
		outWritef(stderr, "we: logger config ignored: %v\n", err)
		settings = welog.Config{}
	}
	core := settings.ResolveCore()
	c := commandLogConfig(cfg, settings, global, local, false)
	if err := validateLogConfig(c, transcript != nil); err != nil {
		return nil, nil, err
	}
	var handlers []slog.Handler
	closeLog := func() {}
	managed := core.FileEnabled && c.File == ""
	if managed {
		logsDir := filepath.Join(dir, "logs")
		rot := core.Rotation
		if !c.Rotate.Enable || c.Rotate.MaxSize <= 0 || c.Rotate.MaxAge <= 0 || c.Rotate.MaxBackups <= 0 || c.Rotate.MaxSize > rot.MaxSizeMB || c.Rotate.MaxAge > rot.MaxAgeDays || c.Rotate.MaxBackups > rot.MaxBackups {
			return nil, nil, fmt.Errorf("rotation conflicts with managed log limits")
		}
		rot.MaxSizeMB, rot.MaxAgeDays, rot.MaxBackups = c.Rotate.MaxSize, c.Rotate.MaxAge, c.Rotate.MaxBackups
		writer, err := welog.NewRotatingWriterBudget(logsDir, "we.log", rot, logsDir)
		if err != nil {
			return nil, nil, err
		}
		file := commandLogConfig(cfg, settings, global, local, true)
		file.Pipe = "null"
		handlers = append(handlers, xlog.NewWithWriter(file, writer).Handler())
	}
	if c.Level != "off" {
		pipe := c.Pipe
		c.Pipe = "null"
		if c.File != "" {
			file := xlog.New(c)
			closeLog = func() { _ = file.Close() }
			handlers = append(handlers, file.Handler())
		}
		if pipe == "stderr" || (pipe == "" && c.File == "" && (!managed || (transcript == nil && core.StderrLevel != ""))) {
			if transcript != nil {
				handlers = append(handlers, xlog.NewEx(c, *transcript).Handler())
			} else {
				c.File = ""
				handlers = append(handlers, xlog.NewWithWriter(c, stderr).Handler())
			}
		}
	}
	return slog.New(slog.NewMultiHandler(handlers...)), closeLog, nil
}

func startCommandLog(ctx context.Context, cfg config.Config, streams IO, local *xlog.Flags, ui *tui.UIHost) (*slog.Logger, func(), error) {
	global, _ := ctx.Value(logFlagsKey{}).(*xlog.Flags)
	var transcript *TranscriptWriter
	if f, ok := streams.Stdout.(*os.File); ui != nil && ok && cliui.IsTerminal(f) {
		transcript = &TranscriptWriter{notify: ui.Notify}
	}
	logger, closeLog, err := buildCommandLog(cfg, streams.Stderr, transcript, global, local)
	if err != nil {
		return nil, nil, err
	}
	prev, prevX := slog.Default(), xlog.Current()
	writer, flags := log.Writer(), log.Flags()
	xlog.SetDefault(xlog.FromSlog(logger))
	slog.SetDefault(logger)
	return logger, func() {
		slog.SetDefault(prev)
		xlog.SetDefault(prevX)
		log.SetOutput(writer)
		log.SetFlags(flags)
		closeLog()
	}, nil
}

func newStderrLogger(cfg config.Config, stderr io.Writer) welog.Logger {
	logger, _, err := buildCommandLog(cfg, stderr, nil, nil, nil)
	if err != nil {
		return welog.Nop()
	}
	return logger
}

// EOF: "logging.go"
