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

	// DefaultRotateMaxTotalMB is the default total disk budget for logs/.
	DefaultRotateMaxTotalMB = 100

	// DefaultLevel is the fallback logger level.
	DefaultLevel = "info"
)
    Default file-logger rotation values.

const O_NOFOLLOW = syscall.O_NOFOLLOW
    O_NOFOLLOW is the open(2) flag that rejects a final symlink component when a
    file is created or opened for writing (SPEC-F C-01, D-001).


FUNCTIONS

func New(level string, w io.Writer) *xlog.Logger
    New returns an xlog logger writing logfmt records to w at level. Empty level
    defaults to "info". Passing io.Discard gives a quiet logger.

func NewFile(level, path string, maxSizeMB, maxAgeDays, maxBackups int) *xlog.Logger
    NewFile returns an xlog logger writing logfmt records to a 0600 file with
    rotation enabled (maxSizeMB per file, maxAgeDays/maxBackups retention).
    The file is created on demand; errors are handled by xlog.

func NewWriterLogger(level, format string, w io.Writer) *xlog.Logger
    NewWriterLogger writes records in logfmt or json format to w at level.

func Nop() *xlog.Logger
    Nop returns a logger that discards all records.


TYPES

type Config struct {
	Core       CoreConfig       `yaml:"core" json:"core"`
	Rotation   *RotationConfig  `yaml:"rotation" json:"rotation"`
	Extensions ExtensionsConfig `yaml:"extensions" json:"extensions"`
}
    Config is the optional ~/.we/logger.yaml|json configuration.

func LoadConfig(dir string) (Config, bool, error)
    LoadConfig reads logger.yaml or logger.json from dir. It returns found=false
    when neither exists; invalid files are rejected as a whole.

func (c Config) ResolveCore() CoreSettings
    ResolveCore resolves the core logger settings.

func (c Config) ResolveExtension(name, hintLevel, hintFormat string) ExtensionSettings
    ResolveExtension applies built-in defaults, manifest hints, user defaults
    and overrides.

type CoreConfig struct {
	Stderr string     `yaml:"stderr" json:"stderr"`
	File   FileConfig `yaml:"file" json:"file"`
}
    CoreConfig configures application diagnostics.

type CoreSettings struct {
	StderrLevel string
	FileEnabled bool
	FileLevel   string
	FileFormat  string
	Rotation    RotationConfig
}
    CoreSettings is the resolved core logging configuration.

type ExtensionConfig struct {
	Enabled  *bool           `yaml:"enabled" json:"enabled"`
	Level    string          `yaml:"level" json:"level"`
	Format   string          `yaml:"format" json:"format"`
	Rotation *RotationConfig `yaml:"rotation" json:"rotation"`
}
    ExtensionConfig configures one extension logger (or defaults).

type ExtensionSettings struct {
	Enabled  bool
	Level    string
	Format   string
	Rotation RotationConfig
}
    ExtensionSettings is the resolved logger configuration of one extension.

type ExtensionsConfig struct {
	Defaults  ExtensionConfig            `yaml:"defaults" json:"defaults"`
	Overrides map[string]ExtensionConfig `yaml:"overrides" json:"overrides"`
}
    ExtensionsConfig configures extension log files.

type FileConfig struct {
	Enabled *bool  `yaml:"enabled" json:"enabled"`
	Level   string `yaml:"level" json:"level"`
	Format  string `yaml:"format" json:"format"`
}
    FileConfig configures the core log file.

type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}
    Logger is the minimal logging contract used by command/frontends.

type MultiLogger struct {
	// Has unexported fields.
}
    MultiLogger forwards records to several xlog loggers with their own levels.

func Multi(loggers ...*xlog.Logger) *MultiLogger
    Multi builds a logger forwarding to every non-nil logger.

func (m *MultiLogger) Debug(msg string, args ...any)
    Debug logs at debug level on every sink.

func (m *MultiLogger) Error(msg string, args ...any)
    Error logs at error level on every sink.

func (m *MultiLogger) Flood(msg string, args ...any)
    Flood logs at flood level on every sink.

func (m *MultiLogger) Info(msg string, args ...any)
    Info logs at info level on every sink.

func (m *MultiLogger) Trace(msg string, args ...any)
    Trace logs at trace level on every sink.

func (m *MultiLogger) Warn(msg string, args ...any)
    Warn logs at warn level on every sink.

type RotatingWriter struct {
	// Has unexported fields.
}
    RotatingWriter appends bytes to dir/base with size/age/count rotation.
    Every write reopens the file under an inter-process lock, so concurrent `we`
    processes do not write to a renamed file after rotation.

func NewRotatingWriter(dir, base string, rot RotationConfig) (*RotatingWriter, error)
    NewRotatingWriter creates a lazy rotating writer (no file before first
    write).

func NewRotatingWriterBudget(dir, base string, rot RotationConfig, budgetRoot string) (*RotatingWriter, error)
    NewRotatingWriterBudget creates a writer whose files share a total disk
    budget rooted at budgetRoot (for example ~/.we/logs for all log files).

func (w *RotatingWriter) Write(p []byte) (int, error)
    Write appends p as one record under the writer and inter-process locks.

type RotationConfig struct {
	MaxSizeMB  int `yaml:"max-size-mb" json:"max-size-mb"`
	MaxAgeDays int `yaml:"max-age-days" json:"max-age-days"`
	MaxBackups int `yaml:"max-backups" json:"max-backups"`
	MaxTotalMB int `yaml:"max-total-mb" json:"max-total-mb"`
}
    RotationConfig configures size/age/count based file rotation.

