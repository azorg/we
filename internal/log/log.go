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

// Nop returns a logger that discards all records.
func Nop() *xlog.Logger {
	return xlog.NewNop()
}

// EOF: "log.go"
