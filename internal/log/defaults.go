// File: "defaults.go"

package log

// Default file-logger rotation values.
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

	// maxConfigBytes bounds logger.yaml/json size.
	maxConfigBytes = 64 << 10
)

// EOF: "defaults.go"
