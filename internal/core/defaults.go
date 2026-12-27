// File: "defaults.go"

package core

// Default agent-loop limits used when Options fields are zero.
const (
	// DefaultMaxTokens limits one model response; aligned with the
	// new-model wizard default so long answers fit without truncation.
	DefaultMaxTokens = 32768

	// DefaultMaxSteps limits model/tool iterations.
	DefaultMaxSteps = 100
)

// EOF: "defaults.go"
