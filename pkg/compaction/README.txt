package compaction // import "github.com/azorg/we/pkg/compaction"


CONSTANTS

const (
	// DefaultKeepRecent is the minimum number of recent messages retained.
	DefaultKeepRecent = 6

	// DefaultMaxSnippetChars bounds per-message previews in the summary.
	DefaultMaxSnippetChars = 160

	// DefaultSummarySnippetRunes bounds each message in the LLM summary prompt.
	DefaultSummarySnippetRunes = 2000
)
    Default compaction parameters.


FUNCTIONS

func SummaryPrompt(removed []llm.Message, instructions string) string
    SummaryPrompt builds a bounded prompt asking the model to summarize the
    folded messages for compaction.


TYPES

type Options struct {
	// KeepRecent is the minimum number of recent messages to retain (default 6).
	KeepRecent int

	// KeepRecentTokens is the approximate token budget of recent messages kept
	// verbatim when KeepRecent is 0.
	KeepRecentTokens int

	// Instructions are optional user notes stored in the summary.
	Instructions string

	// MaxSnippetChars bounds per-message previews in the summary.
	MaxSnippetChars int

	// Summary optionally replaces local folded snippets with a model summary.
	Summary string
}
    Options configures deterministic local compaction.

type Result struct {
	// Messages is the compacted history (summary + kept tail).
	Messages []llm.Message

	// Removed is the number of messages folded into the summary.
	Removed int

	// Kept is the number of recent messages retained verbatim.
	Kept int

	// Summary is the generated summary text.
	Summary string

	// RemovedMessages are the folded messages (for optional LLM summarization).
	RemovedMessages []llm.Message
}
    Result is the outcome of compaction.

func Compact(messages []llm.Message, opts Options) Result
    Compact folds older messages into a concise local summary (or opts.Summary)
    and keeps a recent tail. It never mutates its input; callers should archive
    the full history before replacing it.

