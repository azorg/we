package log // import "github.com/azorg/we/internal/log"

Package log configures the project's structured logger on top of xlog.

The wrapper keeps logging configuration in one place: callers pass a level and
an output writer; JSON/text formatting, levels and rotation are provided by
github.com/azorg/xlog. The package does not log secrets.

CONSTANTS

const (
	// DefaultRotateMaxSize is the default max file size in MB.
	DefaultRotateMaxSize = 10
	// DefaultRotateMaxAge is the default retention in days.
	DefaultRotateMaxAge = 10
	// DefaultRotateMaxBackups is the default number of retained backups.
	DefaultRotateMaxBackups = 5
	// DefaultLevel is the fallback logger level.
	DefaultLevel = "info"
)
    Default file-logger rotation values.


FUNCTIONS

func New(level string, w io.Writer) *xlog.Logger
    New returns an xlog logger writing logfmt records to w at level. Empty level
    defaults to "info". Passing io.Discard gives a quiet logger.

func NewFile(level, path string, maxSizeMB, maxAgeDays, maxBackups int) *xlog.Logger
    NewFile returns an xlog logger writing logfmt records to a 0600 file with
    rotation enabled (maxSizeMB per file, maxAgeDays/maxBackups retention).
    The file is created on demand; errors are handled by xlog.

func Nop() *xlog.Logger
    Nop returns a logger that discards all records.


TYPES

type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}
    Logger is the minimal logging contract used by command/frontends.

