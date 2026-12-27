// File: "defaults.go"

package calibrate

import (
	"time"

	"github.com/azorg/we/internal/config"
)

// Default calibration benchmark parameters.
const (
	// DefaultContextTokens is the default approximate prompt token budget.
	DefaultContextTokens = 4096

	// DefaultRuns is the default number of benchmark runs.
	DefaultRuns = 3

	// DefaultMaxTokens leaves room for reasoning models to emit the answer.
	DefaultMaxTokens = 512

	// DefaultTimeout bounds each provider request during calibration.
	DefaultTimeout = time.Duration(config.DefaultLLMTimeoutSeconds) * time.Second
)

// EOF: "defaults.go"
