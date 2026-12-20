// File: "defaults.go"

package core

// Default agent-loop limits used when Options fields are zero.
const (
	// DefaultMaxTokens limits one model response.
	DefaultMaxTokens = 8192
	// DefaultMaxSteps limits model/tool iterations.
	DefaultMaxSteps = 100
)

// EOF: "defaults.go"
