package audit // import "github.com/azorg/we/internal/audit"


CONSTANTS

const (
	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"

	// DefaultSubdirName is the audit subdirectory inside the agent directory.
	DefaultSubdirName = "audit"

	// DefaultJournalFileName is the audit journal filename.
	DefaultJournalFileName = "audit.jsonl"
)
    Default audit journal locations.

const O_NOFOLLOW = syscall.O_NOFOLLOW
    O_NOFOLLOW is the open(2) flag that rejects a final symlink component when
    the audit journal is created or opened for writing (SPEC-F C-01, D-001).


FUNCTIONS

func DefaultDir() string
    DefaultDir returns the audit directory. WE_AUDIT_DIR overrides the default
    ~/.we/audit location (tests and isolated deployments).

func Digest(s string) string
    Digest returns the SHA-256 hex digest of s.

func FilePath(dir string) string
    FilePath returns the journal path for dir (DefaultDir when empty).

func FormatEntry(e Entry) string
    FormatEntry renders one entry as a compact single-line human record.

func NormalizeArgs(raw []byte) string
    NormalizeArgs canonicalizes JSON tool arguments (sorted object keys, compact
    form) and returns a digest; invalid/non-JSON input is digested verbatim.

func RecordFile(dir string, e Entry) error
    RecordFile appends a single entry without keeping the journal open.

func SortedKeys(m map[string]any) []string
    SortedKeys returns map keys in deterministic order (helper for tests/tools).


TYPES

type Entry struct {
	Time           string `json:"time"`
	Kind           string `json:"kind"`
	Session        string `json:"session,omitempty"`
	Actor          string `json:"actor,omitempty"`
	Tool           string `json:"tool,omitempty"`
	CallIDDigest   string `json:"call-id-digest,omitempty"`
	ResourceDigest string `json:"resource-digest,omitempty"`
	ArgsDigest     string `json:"args-digest,omitempty"`
	Workspace      string `json:"workspace-digest,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Rule           string `json:"rule,omitempty"`
	Decision       string `json:"decision"`
	Approver       string `json:"approver,omitempty"`
	Code           string `json:"code,omitempty"`
}
    Entry is one normalized audit-journal record. It intentionally stores
    digests instead of raw tool arguments/resources so secrets never reach the
    journal.

func Filter(entries []Entry, kind, tool, decision string, limit int) []Entry
    Filter selects entries by kind/tool/decision (empty means any) and limits
    the result to the most recent limit entries (0 means all).

func Read(dir string) ([]Entry, error)
    Read returns all valid journal entries in append order.

type Recorder struct {
	// Has unexported fields.
}
    Recorder appends entries to the audit journal. It is safe for concurrent
    use.

func Open(dir string) (*Recorder, error)
    Open opens (creating if needed) the audit journal in dir.

func (r *Recorder) Close() error
    Close closes the journal file.

func (r *Recorder) Path() string
    Path returns the journal file path.

func (r *Recorder) Record(e Entry) error
    Record appends one entry, filling time when empty.

