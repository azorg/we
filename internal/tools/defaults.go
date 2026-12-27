// File: "defaults.go"

package tools

import "time"

// Default runtime limits used when Limits leaves a field zero.
const (
	// DefaultBashTimeout is the default shell command timeout.
	DefaultBashTimeout = 30 * time.Second

	// DefaultMaxReadBytes caps read tool output by default.
	DefaultMaxReadBytes = 256 * 1024

	// DefaultMaxOutputBytes caps captured shell output by default.
	DefaultMaxOutputBytes = 64 * 1024

	// DefaultMaxSearchLines caps grep matches by default.
	DefaultMaxSearchLines = 200
)

// EOF: "defaults.go"
