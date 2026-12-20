// File: "interface.go"

package log

import "github.com/azorg/xlog"

// Logger is the minimal logging contract used by command/frontends.
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Compile-time check that xlog.Logger satisfies Logger.
var _ Logger = (*xlog.Logger)(nil)

// EOF: "interface.go"
