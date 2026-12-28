// File: "log.go"

package log

import (
	"io"
	"log/slog"
	"strings"

	"github.com/azorg/xlog"
	"github.com/azorg/xlog/logx"
)

// New returns an xlog logger writing logfmt records to w at level.
// Empty level defaults to "info". Passing io.Discard gives a quiet logger.
func New(level string, w io.Writer) *logx.Logger {
	if w == nil {
		w = io.Discard
	}
	cfg := xlog.DefaultConfig()
	if strings.TrimSpace(level) != "" {
		cfg.Level = strings.TrimSpace(level)
	}
	cfg.Format = "logfmt"
	// "null" prevents xlog from falling back to the default stdout pipe; the
	// logger writes only to the caller-provided writer (stderr/JSON isolation).
	cfg.Pipe = "null"
	cfg.File = ""
	cfg.Src = false
	cfg.SrcPkg = false
	cfg.ColorOff = true
	cfg.Rotate.Enable = false
	return logx.New(xlog.NewWithWriter(cfg, w).Slog())
}

// NewFile returns an xlog logger writing logfmt records to a 0600 file with
// rotation enabled (maxSizeMB per file, maxAgeDays/maxBackups retention).
// The file is created on demand; errors are handled by xlog.
func NewFile(level, path string, maxSizeMB, maxAgeDays, maxBackups int) *logx.Logger {
	cfg := xlog.DefaultConfig()
	if strings.TrimSpace(level) != "" {
		cfg.Level = strings.TrimSpace(level)
	}
	cfg.Format = "logfmt"
	cfg.Pipe = ""
	cfg.File = path
	cfg.FileMode = fileMode
	cfg.Src = false
	cfg.SrcPkg = false
	cfg.ColorOff = true
	if maxSizeMB <= 0 {
		maxSizeMB = DefaultRotateMaxSize
	}
	if maxAgeDays <= 0 {
		maxAgeDays = DefaultRotateMaxAge
	}
	if maxBackups <= 0 {
		maxBackups = DefaultRotateMaxBackups
	}
	cfg.Rotate.Enable = true
	cfg.Rotate.MaxSize = maxSizeMB
	cfg.Rotate.MaxAge = maxAgeDays
	cfg.Rotate.MaxBackups = maxBackups
	return logx.New(xlog.New(cfg).Slog())
}

// NewWriterLogger writes records in logfmt or json format to w at level.
func NewWriterLogger(level, format string, w io.Writer) *logx.Logger {
	if w == nil {
		w = io.Discard
	}
	cfg := xlog.DefaultConfig()
	if strings.TrimSpace(level) != "" {
		cfg.Level = strings.TrimSpace(level)
	}
	if strings.TrimSpace(format) == "json" {
		cfg.Format = "json"
	} else {
		cfg.Format = "logfmt"
	}
	cfg.Pipe = "null"
	cfg.File = ""
	cfg.Src = false
	cfg.SrcPkg = false
	cfg.ColorOff = true
	cfg.Rotate.Enable = false
	return logx.New(xlog.NewWithWriter(cfg, w).Slog())
}

// Multi builds a logger forwarding to every non-nil logger's handler.
func Multi(loggers ...*logx.Logger) *logx.Logger {
	var handlers []slog.Handler
	for _, logger := range loggers {
		if logger != nil {
			handlers = append(handlers, logger.Handler())
		}
	}
	return logx.New(slog.New(slog.NewMultiHandler(handlers...)))
}

// EOF: "log.go"
