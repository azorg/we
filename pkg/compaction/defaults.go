// File: "defaults.go"

package compaction

// Default compaction parameters.
const (
	// DefaultKeepRecent is the minimum number of recent messages retained.
	DefaultKeepRecent = 6

	// DefaultMaxSnippetChars bounds per-message previews in the summary.
	DefaultMaxSnippetChars = 160

	// DefaultSummarySnippetRunes bounds each message in the LLM summary prompt.
	DefaultSummarySnippetRunes = 2000
)

// EOF: "defaults.go"
