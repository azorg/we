// File: "log.go"

package redactcli

import (
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/azorg/xlog"
	"github.com/azorg/xlog/logx"
)

// extractLogArgs removes -log-* / --log-* logger options before CLI parsing.
func extractLogArgs(args []string) ([]string, []string) {
	var rest []string
	var logArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		trimmed := ""
		if strings.HasPrefix(arg, "--") {
			trimmed = strings.TrimPrefix(arg, "--")
		} else if strings.HasPrefix(arg, "-") {
			trimmed = strings.TrimPrefix(arg, "-")
		}
		if !strings.HasPrefix(trimmed, "log-") {
			rest = append(rest, arg)
			continue
		}
		name := strings.TrimPrefix(trimmed, "log-")
		logArgs = append(logArgs, arg)
		if strings.Contains(arg, "=") || name == "source" {
			continue
		}
		if i+1 >= len(args) {
			continue
		}
		i++
		logArgs = append(logArgs, args[i])
	}
	return rest, logArgs
}

// newLogger builds the xlog logger. LOG_* environment variables and -log-*
// flags control it; the default is INFO level on stderr. Normal successful runs
// emit no records, so only errors are expected by default.
func newLogger(logArgs []string, streams IO) (*logx.Logger, error) {
	cfg := xlog.DefaultConfig()
	cfg.Format = "tint"
	cfg.ColorOff = true
	xlog.Env(&cfg)
	fs := flag.NewFlagSet("redact-log", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	flags := xlog.FlagSet(fs, "log")
	if err := fs.Parse(logArgs); err != nil {
		return nil, errors.New("invalid log options")
	}
	flags.UpdateConfig(&cfg)
	if f, ok := streams.Stderr.(*os.File); ok && f == os.Stderr {
		return logx.New(xlog.New(cfg).Slog()), nil
	}
	cfg.Pipe = "null"
	cfg.File = ""
	cfg.Rotate.Enable = false
	return logx.New(xlog.NewWithWriter(cfg, streams.Stderr).Slog()), nil
}

// logError writes one error record to the configured logger.
func logError(logger *logx.Logger, msg string, args ...any) {
	if logger == nil {
		return
	}
	logger.Error(msg, args...)
}

// EOF: "log.go"
