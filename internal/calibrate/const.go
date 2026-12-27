// File: "const.go"

package calibrate

// Immutable calibration limits and benchmark constants.
const (
	// NeedleCode is the deterministic hidden code used by the benchmark.
	NeedleCode = "NEEDLE-WE-7F3A9C"

	// MaxRuns caps repeated benchmark calls.
	MaxRuns = 100

	// MaxContextTokens caps the approximate prompt token budget.
	MaxContextTokens = 1_000_000

	// MinContextTokens is the minimum accepted context token budget.
	MinContextTokens = 64

	// MinMaxTokens is the minimum model max-tokens for the benchmark.
	MinMaxTokens = 32

	// MinRuns is the minimum accepted number of calibration runs.
	MinRuns = 1

	// needleMinLines and needleDefaultLines bound prompt construction lines.
	needleMinLines = 2

	// needleWordsPerLine is the number of words per generated prompt line.
	needleWordsPerLine = 12
)

// EOF: "const.go"
