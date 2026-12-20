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
	// DefaultLevel is the fallback logger level.
	DefaultLevel = "info"
)

// EOF: "defaults.go"
