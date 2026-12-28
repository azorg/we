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
	"github.com/azorg/xlog/logx"
)

type logFlagsKey struct{}

func validLogLevel(level string) bool {
	_, err := xlog.ParseLevel(level)
	return err == nil || strings.EqualFold(level, "warning")
}

func baseCommandLogConfig(cfg config.Config, settings welog.Config, file bool) xlog.Config {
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
	return c
}

// applyCommandLogOverrides applies environment and flags without modifying the environment.
func applyCommandLogOverrides(c xlog.Config, global, local *xlog.Flags) xlog.Config {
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
	case "json", "prod", "text", "logfmt", "slog", "tint", "tinted", "human":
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

func sameLogPath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && absA == absB
}

// buildCommandLog keeps the existing aggregate budget for managed log files.
func buildCommandLog(cfg config.Config, stderr io.Writer, transcript *TranscriptWriter, global, local *xlog.Flags) (*logx.Logger, func(), error) {
	if stderr == nil {
		stderr = io.Discard
	}
	dir := cfg.EffectiveAgentDir()
	base := baseCommandLogConfig(cfg, welog.Config{}, false)
	loaded, fileColorSet, old, err := welog.LoadCoreConfig(dir, base)
	if err != nil {
		outWritef(stderr, "we: logger config ignored: %v\n", err)
	}
	var legacy welog.Config
	if old != nil {
		legacy = *old
		loaded = baseCommandLogConfig(cfg, legacy, false)
	}
	core := legacy.ResolveCore()
	c := applyCommandLogOverrides(loaded, global, local)
	if err := validateLogConfig(c, transcript != nil); err != nil {
		return nil, nil, err
	}
	var handlers []slog.Handler
	closeLog := func() {}
	defaultFileColor := !fileColorSet && strings.TrimSpace(os.Getenv("WE_LOG_COLOR")) == "" &&
		(global == nil || global.Color == "") && (local == nil || local.Color == "")
	logsDir := filepath.Join(dir, "logs")
	managedPath := filepath.Join(logsDir, "we.log")
	legacyManaged := core.FileEnabled && c.File == ""
	managed := legacyManaged || (c.File != "" && sameLogPath(c.File, managedPath))
	if managed && (legacyManaged || c.Level != "off") {
		rot := core.Rotation
		rot.MaxTotalMB, err = welog.DiskBudget(dir, old)
		if err != nil {
			return nil, nil, err
		}
		if !c.Rotate.Enable || c.Rotate.MaxSize <= 0 || c.Rotate.MaxAge <= 0 || c.Rotate.MaxBackups <= 0 || (legacyManaged && (c.Rotate.MaxSize > rot.MaxSizeMB || c.Rotate.MaxAge > rot.MaxAgeDays || c.Rotate.MaxBackups > rot.MaxBackups)) {
			return nil, nil, fmt.Errorf("rotation conflicts with managed log limits")
		}
		rot.MaxSizeMB, rot.MaxAgeDays, rot.MaxBackups = c.Rotate.MaxSize, c.Rotate.MaxAge, c.Rotate.MaxBackups
		writer, err := welog.NewRotatingWriterBudget(logsDir, "we.log", rot, logsDir)
		if err != nil {
			return nil, nil, err
		}
		file := c
		if legacyManaged {
			file = applyCommandLogOverrides(baseCommandLogConfig(cfg, legacy, true), global, local)
		}
		file.Pipe = "null"
		file.ColorOff = file.ColorOff || defaultFileColor
		handler, _ := xlog.NewHandler(file, writer)
		handlers = append(handlers, handler)
	}
	if c.Level != "off" {
		pipe := c.Pipe
		c.Pipe = "null"
		if c.File != "" && !managed {
			fileCfg := c
			fileCfg.ColorOff = fileCfg.ColorOff || defaultFileColor
			writer := xlog.NewWriter("null", fileCfg.File, fileCfg.FileMode, &fileCfg.Rotate, nil)
			closeLog = func() { _ = writer.Close() }
			handler, _ := xlog.NewHandler(fileCfg, writer)
			handlers = append(handlers, handler)
		}
		if pipe == "stderr" || (pipe == "" && c.File == "" && (!managed || (transcript == nil && core.StderrLevel != ""))) {
			w := stderr
			if transcript != nil {
				w = *transcript
			}
			handler, _ := xlog.NewHandler(c, w)
			handlers = append(handlers, handler)
		}
	}
	return logx.New(slog.New(slog.NewMultiHandler(handlers...))), closeLog, nil
}

func startCommandLog(ctx context.Context, cfg config.Config, streams IO, local *xlog.Flags, ui *tui.UIHost) (*logx.Logger, func(), error) {
	global, _ := ctx.Value(logFlagsKey{}).(*xlog.Flags)
	var transcript *TranscriptWriter
	if f, ok := streams.Stdout.(*os.File); ui != nil && ok && cliui.IsTerminal(f) {
		transcript = &TranscriptWriter{notify: ui.NotifyLog}
	}
	logger, closeLog, err := buildCommandLog(cfg, streams.Stderr, transcript, global, local)
	if err != nil {
		return nil, nil, err
	}
	prev, prevX := slog.Default(), xlog.Current()
	writer, flags := log.Writer(), log.Flags()
	xlog.SetDefault(xlog.FromSlog(logger.Logger))
	logx.SetDefault(logger)
	return logger, func() {
		slog.SetDefault(prev)
		xlog.SetDefault(prevX)
		log.SetOutput(writer)
		log.SetFlags(flags)
		closeLog()
	}, nil
}

// EOF: "logging.go"
