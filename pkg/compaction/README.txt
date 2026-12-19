package compaction // import "github.com/azorg/we/pkg/compaction"


TYPES

type Options struct {
	// KeepRecent is the minimum number of recent messages to retain (default 6).
	KeepRecent int
	// Instructions are optional user notes stored in the summary.
	Instructions string
	// MaxSnippetChars bounds per-message previews in the summary.
	MaxSnippetChars int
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
}
    Result is the outcome of compaction.

func Compact(messages []llm.Message, opts Options) Result
    Compact folds older messages into a concise local summary and keeps a recent
    tail. It never mutates its input; callers should archive the full history
    before replacing it.

