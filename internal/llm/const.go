// File: "const.go"

package llm

import "time"

// Immutable provider protocol constants, limits and thresholds.
const (
	// AnthropicVersion is sent in the anthropic-version header.
	AnthropicVersion = "2023-06-01"
	// MaxImageBytes is the maximum raw image size accepted for image attachments.
	MaxImageBytes = 5 << 20
	// maxErrorBody bounds a truncated provider error excerpt.
	maxErrorBody = 512
	// maxErrorResponseBody bounds reading a non-2xx response body.
	maxErrorResponseBody = 64 << 10
	// maxResponseBody bounds reading a successful provider response.
	maxResponseBody = 4 << 20
	// maxRedirects bounds HTTP redirects in the safe redirect policy.
	maxRedirects = 10
	// sseInitialBuffer and sseMaxBuffer bound SSE line scanning.
	sseInitialBuffer = 64 * 1024
	sseMaxBuffer     = 2 * 1024 * 1024
	// maxRetryDelay caps exponential retry backoff.
	maxRetryDelay = 30 * time.Second
	// httpStatusMin and httpStatusMax delimit successful HTTP responses.
	httpStatusMin = 200
	httpStatusMax = 300
	// sessionIDBytes is the random session id size (128 bits).
	sessionIDBytes = 16
	// thinkingBudgetReserve is kept outside the Anthropic thinking budget.
	thinkingBudgetReserve = 1024
	// googleThinkingMinMaxTokens is the minimum max-tokens for Google budgets.
	googleThinkingMinMaxTokens = 512
	// googleThinkingBudgetDivisor halves max-tokens for Google thinking.
	googleThinkingBudgetDivisor = 2
	// retryStatusTooManyRequests, retryStatusBadGateway, retryStatusUnavailable
	// and retryStatusGatewayTimeout are transient HTTP statuses.
	retryStatusTooManyRequests = 429
	retryStatusBadGateway      = 502
	retryStatusUnavailable     = 503
	retryStatusGatewayTimeout  = 504
	// httpStatusPaymentRequired marks quota/billing failures.
	httpStatusPaymentRequired = 402
	// httpStatusBadRequest, httpStatusPayloadTooLarge and
	// httpStatusUnprocessableEntity may carry context-overflow errors.
	httpStatusBadRequest          = 400
	httpStatusPayloadTooLarge     = 413
	httpStatusUnprocessableEntity = 422
	// usageLimitResetSkew is added after a provider reset timestamp so the
	// retry happens after the limit window actually rolls over.
	usageLimitResetSkew = time.Second
	// unixMilliThreshold separates unix seconds from unix milliseconds.
	unixMilliThreshold = int64(1_000_000_000_000)
	// maxUsageLimitBodyHint bounds body parsing for reset hints.
	maxUsageLimitBodyHint = 4096
)

// EOF: "const.go"
