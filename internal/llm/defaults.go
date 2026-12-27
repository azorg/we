// File: "defaults.go"

package llm

import "time"

// Default provider and retry values used when callers leave fields zero.
const (
	// DefaultMaxTokens is used when a request does not set MaxTokens.
	DefaultMaxTokens = 512

	// DefaultMaxRetries is the number of retries (total attempts = 1+this).
	DefaultMaxRetries = 2

	// DefaultRetryBaseDelay is the first retry delay (exponential backoff).
	DefaultRetryBaseDelay = 500 * time.Millisecond

	// DefaultUsageLimitWait is the fallback wait when a usage-limit error has
	// no provider reset hint.
	DefaultUsageLimitWait = 60 * time.Second

	// DefaultHTTPTimeout bounds provider HTTP calls when no client is supplied.
	DefaultHTTPTimeout = 90 * time.Second

	// DefaultHeaderMaxTimeout caps escalated streaming response-header timeouts.
	DefaultHeaderMaxTimeout = 5 * time.Minute

	// DefaultThinkingBudgetMinimal is the minimal thinking budget in tokens.
	DefaultThinkingBudgetMinimal = 1024

	// DefaultThinkingBudgetLow is the low thinking budget in tokens.
	DefaultThinkingBudgetLow = 2048

	// DefaultThinkingBudgetMedium is the medium thinking budget in tokens.
	DefaultThinkingBudgetMedium = 4096

	// DefaultThinkingBudgetHigh is the high thinking budget in tokens.
	DefaultThinkingBudgetHigh = 8192

	// DefaultThinkingBudgetXHigh is the xhigh thinking budget in tokens.
	DefaultThinkingBudgetXHigh = 16384

	// DefaultThinkingBudgetMax is the max thinking budget in tokens.
	DefaultThinkingBudgetMax = 32768
)

// EOF: "defaults.go"
