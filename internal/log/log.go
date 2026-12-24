// File: "log.go"

package log

import (
	"io"
	"strings"

	"github.com/azorg/xlog"
)

// New returns an xlog logger writing logfmt records to w at level.
// Empty level defaults to "info". Passing io.Discard gives a quiet logger.
func New(level string, w io.Writer) *xlog.Logger {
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
	return xlog.NewWithWriter(cfg, w)
}

// NewFile returns an xlog logger writing logfmt records to a 0600 file with
// rotation enabled (maxSizeMB per file, maxAgeDays/maxBackups retention).
// The file is created on demand; errors are handled by xlog.
func NewFile(level, path string, maxSizeMB, maxAgeDays, maxBackups int) *xlog.Logger {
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
	return xlog.New(cfg)
}

// NewWriterLogger writes records in logfmt or json format to w at level.
func NewWriterLogger(level, format string, w io.Writer) *xlog.Logger {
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
	return xlog.NewWithWriter(cfg, w)
}

// MultiLogger forwards records to several xlog loggers with their own levels.
type MultiLogger struct {
	loggers []*xlog.Logger
}

// Multi builds a logger forwarding to every non-nil logger.
func Multi(loggers ...*xlog.Logger) *MultiLogger {
	var out []*xlog.Logger
	for _, l := range loggers {
		if l != nil {
			out = append(out, l)
		}
	}
	return &MultiLogger{loggers: out}
}

// Debug logs at debug level on every sink.
func (m *MultiLogger) Debug(msg string, args ...any) {
	for _, l := range m.loggers {
		l.Debug(msg, args...)
	}
}

// Info logs at info level on every sink.
func (m *MultiLogger) Info(msg string, args ...any) {
	for _, l := range m.loggers {
		l.Info(msg, args...)
	}
}

// Warn logs at warn level on every sink.
func (m *MultiLogger) Warn(msg string, args ...any) {
	for _, l := range m.loggers {
		l.Warn(msg, args...)
	}
}

// Error logs at error level on every sink.
func (m *MultiLogger) Error(msg string, args ...any) {
	for _, l := range m.loggers {
		l.Error(msg, args...)
	}
}

// Flood logs at flood level on every sink.
func (m *MultiLogger) Flood(msg string, args ...any) {
	for _, l := range m.loggers {
		l.Flood(msg, args...)
	}
}

// Trace logs at trace level on every sink.
func (m *MultiLogger) Trace(msg string, args ...any) {
	for _, l := range m.loggers {
		l.Trace(msg, args...)
	}
}

// Nop returns a logger that discards all records.
func Nop() *xlog.Logger {
	return xlog.NewNop()
}

// EOF: "log.go"
