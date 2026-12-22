// File: "const.go"

package redact

// Limits and invariants of the masking engine.
const (
	// nonceBytes is the random nonce size for placeholder tokens.
	nonceBytes = 4
	// nonceFallback is used when random nonce generation fails.
	nonceFallback = "00000000"
	// maxDecimalDigits fits a uint64 decimal representation.
	maxDecimalDigits = 20
	// maxStreamTokenLen caps the trailing token prefix buffered by StreamDecoder.
	maxStreamTokenLen = 65536
	// defaultNonceLen is the hex length of a generated nonce.
	defaultNonceLen = nonceBytes * 2
	// maxTokenAttempts bounds surrogate generation retries before the opaque
	// placeholder fallback is used.
	maxTokenAttempts = 64
)

// EOF: "const.go"
