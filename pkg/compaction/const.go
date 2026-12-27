// File: "const.go"

package compaction

// Immutable token estimator constants.
const (
	// charsPerToken approximates token usage from rune count.
	charsPerToken = 4

	// tokenRoundAdd rounds a rune count up to the next token.
	tokenRoundAdd = 3
)

// EOF: "const.go"
