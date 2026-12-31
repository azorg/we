// File: "limits.go"

package tools

import (
	"context"
	"time"
)

// Limits configures runtime limits for built-in tools. Zero values use the
// package defaults.
type Limits struct {
	// BashTimeout is the default shell command timeout.
	BashTimeout time.Duration

	// MaxOutputBytes caps captured shell output.
	MaxOutputBytes int

	// MaxReadBytes caps read tool output.
	MaxReadBytes int

	// MaxSearchLines caps grep matches.
	MaxSearchLines int

	// SnapshotDir stores pre-change file snapshots (empty disables snapshots).
	SnapshotDir string

	// MemoryMB caps shell virtual memory (0: unlimited).
	MemoryMB int

	// ProcessMax caps shell process count (0: unlimited).
	ProcessMax int

	// FileSizeMB caps shell file writes in MB (0: unlimited).
	FileSizeMB int
}

type limitsKey struct{}

// WithLimits attaches tool limits to ctx.
func WithLimits(ctx context.Context, l Limits) context.Context {
	return context.WithValue(ctx, limitsKey{}, l)
}

func limitsFrom(ctx context.Context) Limits {
	if ctx == nil {
		return Limits{}
	}
	if l, ok := ctx.Value(limitsKey{}).(Limits); ok {
		return l
	}
	return Limits{}
}

func (l Limits) bashTimeout() time.Duration {
	if l.BashTimeout > 0 {
		return l.BashTimeout
	}
	return DefaultBashTimeout
}

func (l Limits) maxOutputBytes() int {
	if l.MaxOutputBytes > 0 {
		return l.MaxOutputBytes
	}
	return DefaultMaxOutputBytes
}

func (l Limits) maxReadBytes() int {
	if l.MaxReadBytes > 0 {
		return l.MaxReadBytes
	}
	return DefaultMaxReadBytes
}

func (l Limits) maxSearchLines() int {
	if l.MaxSearchLines > 0 {
		return l.MaxSearchLines
	}
	return DefaultMaxSearchLines
}

// SearchLines returns the effective default search line limit for ctx.
func SearchLines(ctx context.Context) int {
	return limitsFrom(ctx).maxSearchLines()
}

// OutputBytes returns the effective maximum tool output size for ctx.
func OutputBytes(ctx context.Context) int {
	return limitsFrom(ctx).maxOutputBytes()
}

// TruncateOutput caps text at max bytes with an explicit marker.
func TruncateOutput(text string, max int) string {
	if max <= 0 || len(text) <= max {
		return text
	}
	return text[:max] + "\n...[truncated]"
}

// EOF: "limits.go"
