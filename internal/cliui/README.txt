package cliui // import "github.com/azorg/we/internal/cliui"

Package cliui provides the shared terminal/line UI primitives used by the
CLI and the TUI: terminal detection, raw mode, terminal size, timed input,
resize notifications, line input (including interactive TAB completion, history
and Ctrl+C cancellation), hidden secret input and history.

The design adapts ideas from cnet/pkg/xterm (see SPEC-D REQ-TERM-001 and D-13)
without importing cnet or any external terminal library; only the Go standard
library is used so the static binary stays self-contained.

CONSTANTS

const (
	// DefaultHistoryLimit is the default bounded history size.
	DefaultHistoryLimit = 100

	// DefaultTermCols is the fallback terminal width.
	DefaultTermCols = 80

	// DefaultTermRows is the fallback terminal height.
	DefaultTermRows = 24
)
    Default line UI fallback values.


VARIABLES

var ErrInterrupted = errors.New("cliui: input interrupted")
    ErrInterrupted is returned when line input is cancelled with Ctrl+C.


FUNCTIONS

func CommonCandidates(prefix string, matches []string) string
    CommonCandidates keeps every prefiltered alternative, including fuzzy hits.

func CommonCompletion(prefix string, values []string) string
    CommonCompletion completes a case-insensitive prefix without choosing a
    branch.

func IsCommandLine(line string) bool
    IsCommandLine reports whether line is a slash-command input: its first
    non-space rune is "/".

func IsTerminal(f *os.File) bool
    IsTerminal reports whether f is connected to a terminal.

func MakeCbreak(f *os.File) (func(), error)
    MakeCbreak disables canonical input and echo while keeping ISIG and output
    processing, so Ctrl+C still raises SIGINT and Escape is delivered at once.
    The returned function restores the previous terminal state.

func MakeRaw(f *os.File) (func(), error)
    MakeRaw switches f into raw mode and returns a restore function.

func NotifyResize() (<-chan os.Signal, func())
    NotifyResize delivers SIGWINCH notifications for terminal redraws.

func ReadByteTimeout(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error)
    ReadByteTimeout waits up to timeout for one input byte; ok=false means
    timeout.

func ReadInteractiveLine(f *os.File, r *bufio.Reader, out io.Writer, prompt string, history LineHistory, complete LineCompleter) (string, error)
    ReadInteractiveLine reads one line using a raw terminal line editor
    with cursor movement, history, TAB completion and Ctrl+C cancellation.
    On non-terminal or unsupported input it falls back to ReadLine.

func ReadInteractiveLineWithChoices(f *os.File, r *bufio.Reader, out io.Writer, prompt string, history LineHistory, complete LineCompleter, choices func(string, int) []string) (string, error)
    ReadInteractiveLineWithChoices adds an optional menu after ordinary Tab
    completion. Choices are full lines preserving the suffix at the rune cursor.
    Up/Down select, Tab accepts, Escape dismisses and Enter submits the buffer.

func ReadLine(r *bufio.Reader, prompt string, out io.Writer) (string, error)
    ReadLine prints prompt (when non-empty) to out and reads one line from r.
    The trailing CR/LF is stripped. At EOF without data it returns io.EOF.

func ReadSecret(f *os.File, out io.Writer, prompt string) (string, error)
    ReadSecret reads a secret line from f without echoing it when f is a
    terminal. On non-terminal input it falls back to reading f as a stream.

func TermSize(f *os.File) (int, int)
    TermSize returns terminal width/height with safe defaults.


TYPES

type CompletionCycle struct {
	// Has unexported fields.
}
    CompletionCycle tracks one TAB/Shift+TAB cycle over candidate strings for a
    stable prefix. Candidate order is preserved; repeated TAB wraps around and
    never appends a space or closes the menu.

func (c *CompletionCycle) Next(prefix string, items []string, delta int) (string, int, int, bool)
    Next advances the cycle by delta (+1 for TAB, -1 for Shift+TAB) over
    candidates matching prefix. When prefix differs from the previous cycle
    the match list is rebuilt from items (case-insensitive prefix match,
    original order). It returns the accepted candidate, its 1-based position,
    total count and whether a candidate exists.

func (c *CompletionCycle) Position() (int, int)
    Position returns the current 1-based candidate index and total count.

func (c *CompletionCycle) Reset()
    Reset clears the current cycle state.

type History struct {
	// Has unexported fields.
}
    History is a bounded line-input history with draft preservation.

func NewHistory(limit int) *History
    NewHistory returns a history bounded to limit entries (default 100).

func (h *History) Add(line string)
    Add appends line to the history, skipping empty/duplicate consecutive lines.

func (h *History) Entries() []string
    Entries returns a copy of stored history entries (oldest first).

func (h *History) Next() (string, bool)
    Next moves forward in history; past the newest entry it restores the draft.

func (h *History) Prev(current string) (string, bool)
    Prev moves to the previous history entry, preserving current as the draft
    when starting navigation.

func (h *History) Reset()
    Reset leaves history browsing and clears the draft.

type LineCompleter func(line string, cursor int) (string, int, bool)
    LineCompleter completes the current input line at the rune cursor position.
    It returns the updated line, cursor and whether a completion was applied.

type LineHistory interface {
	// Add records a submitted line.
	Add(line string)

	// Prev returns the previous entry for the current line, preserving it as
	// the draft when navigation starts.
	Prev(current string) (string, bool)

	// Next returns the next entry or restores the draft past the newest entry.
	Next() (string, bool)

	// Reset leaves history browsing and clears the draft.
	Reset()
}
    LineHistory is the input history contract used by the interactive line
    editor.

type SplitHistory struct {
	// Has unexported fields.
}
    SplitHistory routes input between two independent histories: slash commands
    (first non-space rune "/") and all other lines (LLM/agent prompts).
    Navigation follows the stream selected by the current line so the two
    histories never mix; each stream keeps its own cursor and draft.

func NewSplitHistory(limit int) *SplitHistory
    NewSplitHistory returns a split history bounded to limit entries per stream
    (default 100).

func (h *SplitHistory) Add(line string)
    Add records line in the stream selected by its kind and ends browsing in the
    other stream.

func (h *SplitHistory) Command() *History
    Command returns the history stream for slash commands.

func (h *SplitHistory) Next() (string, bool)
    Next returns the next entry of the stream being browsed, if any.

func (h *SplitHistory) NextFor(current string) (string, bool)
    NextFor returns the next entry of the stream selected by current, resetting
    browsing in the other stream so a slash line never advances prompt history
    and a prompt line never advances command history.

func (h *SplitHistory) Prev(current string) (string, bool)
    Prev returns the previous entry of the stream selected by current.

func (h *SplitHistory) Prompt() *History
    Prompt returns the history stream for non-command prompts.

func (h *SplitHistory) Reset()
    Reset leaves history browsing in both streams.

