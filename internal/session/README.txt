package session // import "github.com/azorg/we/internal/session"

Package session stores agent conversations as local JSONL sessions.

Each session file contains one header line followed by one JSON message per
line. Files are written atomically with 0600 permissions under the sessions
directory (WE_SESSION_DIR or ~/.we/sessions). The package is UI-agnostic and
keeps no global state, so CLI, TUI, web and GUI frontends can share it.

CONSTANTS

const (
	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"

	// DefaultSessionsDirName is the session subdirectory name.
	DefaultSessionsDirName = "sessions"
)
    Default session storage locations.

const (
	// ImportFormatAuto selects the format by extension and content sniffing.
	ImportFormatAuto = "auto"

	// ImportFormatJSONL selects the JSONL session file format.
	ImportFormatJSONL = "jsonl"

	// ImportFormatHTML selects the self-contained HTML session format.
	ImportFormatHTML = "html"
)
    Session interchange format names accepted by FileStore.ImportFormat.

const CustomExtensionStatePrefix = "ext-state:"
    CustomExtensionStatePrefix is the custom entry type prefix for branch-aware
    extension state.

const CustomLabel = "label"
    CustomLabel is the session custom entry type for tree message labels.

const CustomRunOutcome = "run-outcome"
    CustomRunOutcome is the session custom entry type for the last typed agent
    run outcome (ADR-0033; payload: core.Outcome without secrets).

const CustomWebToolsState = "web-tools-state"
    CustomWebToolsState is the session custom entry type for web tool state.


FUNCTIONS

func DefaultDir() string
    DefaultDir returns the session directory (WE_SESSION_DIR or ~/.we/sessions).

func ExportHTML(sess *Session, w io.Writer) error
    ExportHTML writes a self-contained HTML transcript of sess. All visible
    content is HTML-escaped (no scripts or remote assets) so it can be opened
    offline; a hidden canonical JSON payload enables stable HTML import back
    into a session while image base64 data stays omitted (REQ-LLM-013).

func ExtensionStateExtPrefix(extName string) string
    ExtensionStateExtPrefix returns the custom entry type prefix of one
    extension.

func ExtensionStateType(extName, key string) string
    ExtensionStateType builds the custom entry type for one extension key.

func NewID() string
    NewID returns a unique session identifier.


TYPES

type CustomEntry struct {
	// Type is always "custom".
	Type string `json:"type"`

	// CustomType identifies the record kind.
	CustomType string `json:"custom-type"`

	// Data is the JSON-encoded state payload.
	Data json.RawMessage `json:"data,omitempty"`

	// Index is the message count when the entry was appended (0 = legacy global).
	Index int `json:"index,omitempty"`

	// Deleted marks a tombstone for branch-aware custom state.
	Deleted bool `json:"deleted,omitempty"`
}
    CustomEntry is an opaque session-scoped state record (for example the
    built-in web-tools-state toggle, REQ-TOOL-004).

func CopyCustom(entries []CustomEntry) []CustomEntry
    CopyCustom returns a deep copy of custom entries.

func CopyCustomBranch(entries []CustomEntry, keep int) []CustomEntry
    CopyCustomBranch returns custom entries that belong to the branch ending at
    message index keep. Legacy entries (Index 0) and full copies (keep <= 0) are
    preserved.

func (e *CustomEntry) LegacyUnmarshalJSON(data []byte) error
    LegacyUnmarshalJSON decodes a custom entry accepting legacy key names.

func (e *CustomEntry) UnmarshalJSON(data []byte) error
    UnmarshalJSON decodes a custom entry with both the canonical custom-type key
    and the legacy customType alias.

type FileStore struct {
	// Dir is the sessions directory.
	Dir string
}
    FileStore stores one JSONL file per session.

func NewFileStore(dir string) *FileStore
    NewFileStore returns a store in dir (or DefaultDir when dir is empty).

func (s *FileStore) Delete(_ context.Context, id string) error
    Delete removes a session by ID.

func (s *FileStore) Export(ctx context.Context, id string, w io.Writer) error
    Export writes a session as JSONL to w (payload is exactly the session file
    format).

func (s *FileStore) Fork(ctx context.Context, id, name string) (*Session, error)
    Fork creates a copy of a session with a new ID and the given optional name.
    Fork copies a session into a new ID with all messages.

func (s *FileStore) ForkPrefix(ctx context.Context, id, name string, keep int) (*Session, error)
    ForkPrefix copies a session into a new ID keeping only the first keep
    messages (keep <= 0 keeps the full history).

func (s *FileStore) Import(ctx context.Context, path string, overwrite bool) (*Session, error)
    Import reads a JSONL or HTML session from path and stores it, preserving
    its ID/cwd. The format is detected automatically from extension/content.
    When the ID already exists, a new ID is assigned unless overwrite is true.

func (s *FileStore) ImportFormat(ctx context.Context, path, format string, overwrite bool) (*Session, error)
    ImportFormat reads a JSONL or HTML session from path and stores it,
    preserving its ID/cwd. When the ID already exists, a new ID is assigned
    unless overwrite is true. format is "auto" (default), "jsonl" or "html".

func (s *FileStore) Latest(ctx context.Context, cwd string) (*Session, error)
    Latest returns the most recently updated session for cwd.

func (s *FileStore) List(ctx context.Context) ([]Info, error)
    List returns sessions sorted by Updated descending.

func (s *FileStore) Load(_ context.Context, id string) (*Session, error)
    Load reads a session by ID or path.

func (s *FileStore) LoadFile(ctx context.Context, path string) (*Session, error)
    LoadFile loads a session from a JSONL or HTML session file path. Stored
    session IDs are loaded through Load instead.

func (s *FileStore) Rename(ctx context.Context, id, name string) (*Session, error)
    Rename sets the human-readable name of a session.

func (s *FileStore) Save(_ context.Context, sess *Session) error
    Save writes the session atomically.

func (s *FileStore) Search(ctx context.Context, opts SearchOptions) ([]Info, error)
    Search filters and sorts sessions according to opts.

type Header struct {
	// Type is always "header".
	Type string `json:"type"`

	// Version is the session format version.
	Version int `json:"version"`

	// ID is the session identifier.
	ID string `json:"id"`

	// Cwd is the working directory that owns the session.
	Cwd string `json:"cwd"`

	// Model is the last model used in the session.
	Model string `json:"model,omitempty"`

	// Name is an optional human-readable session name.
	Name string `json:"name,omitempty"`

	// Created is the creation timestamp (RFC3339Nano).
	Created string `json:"created"`

	// Updated is the last update timestamp (RFC3339Nano).
	Updated string `json:"updated"`
}
    Header is stored as the first JSONL line of a session file.

type Info struct {
	// ID is the session identifier.
	ID string `json:"id"`

	// Cwd is the session working directory.
	Cwd string `json:"cwd"`

	// Model is the last model used.
	Model string `json:"model,omitempty"`

	// Name is an optional human-readable session name.
	Name string `json:"name,omitempty"`

	// Messages is the number of stored messages.
	Messages int `json:"messages"`

	// Created is the creation timestamp.
	Created time.Time `json:"created,omitempty"`

	// Updated is the last update timestamp.
	Updated time.Time `json:"updated"`

	// Path is the session file path.
	Path string `json:"path,omitempty"`
}
    Info is lightweight session metadata for lists.

type Label struct {
	// Index is the 1-based message index.
	Index int `json:"index"`

	// Label is the display marker; empty removes the label.
	Label string `json:"label"`

	// Time is the label timestamp (RFC3339).
	Time string `json:"time,omitempty"`
}
    Label marks one message index in the session tree.

type SearchOptions struct {
	// Query filters by ID/name/cwd/model. Prefix "re:" selects a Go regexp;
	// a quoted "phrase" matches a case-insensitive substring.
	Query string

	// CurrentOnly limits results to sessions whose Cwd matches CurrentCwd.
	CurrentOnly bool

	// CurrentCwd is the workspace path for CurrentOnly.
	CurrentCwd string

	// NamedOnly keeps only sessions with a non-empty human-readable name.
	NamedOnly bool

	// Sort is updated (default, newest first), created, name, or messages;
	// a "-" prefix reverses the order.
	Sort string
}
    SearchOptions filters and sorts stored sessions for session pickers.

type Session struct {
	// Header is the session metadata.
	Header Header

	// Messages is the conversation transcript.
	Messages []llm.Message

	// Custom holds optional session-scoped custom state entries.
	Custom []CustomEntry
}
    Session is one stored conversation.

func ParseHTML(data []byte) (*Session, error)
    ParseHTML extracts and strictly validates the embedded session payload from
    a self-contained HTML session export. It never interprets or executes the
    visible HTML markup.

func (s *Session) CustomData(customType string) (json.RawMessage, bool)
    CustomData returns the latest payload for customType.

func (s *Session) CustomState(customType string) (json.RawMessage, bool)
    CustomState returns the latest branch-aware custom state payload for
    customType. A tombstone or missing entry reports false.

func (s *Session) CustomStateKeys(prefix string) []string
    CustomStateKeys returns sorted effective custom state keys under prefix with
    the prefix removed.

func (s *Session) DeleteCustomState(customType string) (bool, error)
    DeleteCustomState appends a tombstone when customType currently exists.

func (s *Session) Labels() map[int]Label
    Labels returns the effective tree labels by 1-based message index.

func (s *Session) RunOutcome() (json.RawMessage, bool)
    RunOutcome returns the raw JSON payload of the latest run outcome.

func (s *Session) SetCustom(customType string, data any) error
    SetCustom appends a custom session state record with the given type and
    JSON-marshaled payload.

func (s *Session) SetCustomState(customType string, value any) error
    SetCustomState appends a branch-aware custom state entry stamped with the
    current message count.

func (s *Session) SetLabel(index int, label string) error
    SetLabel sets or clears a tree label for a 1-based message index.

func (s *Session) SetRunOutcome(outcome any) error
    SetRunOutcome records the latest typed run outcome in the session.

func (s *Session) SetWebToolsEnabled(enabled bool) error
    SetWebToolsEnabled records the session-scoped web tools state.

func (s *Session) WebToolsEnabled() bool
    WebToolsEnabled reports whether the session has web tools enabled.

type Store interface {
	// Save writes a session atomically.
	Save(ctx context.Context, s *Session) error

	// Load reads a session by ID.
	Load(ctx context.Context, id string) (*Session, error)

	// Latest returns the most recently updated session for cwd.
	Latest(ctx context.Context, cwd string) (*Session, error)

	// List returns known sessions.
	List(ctx context.Context) ([]Info, error)
}
    Store is the session persistence component contract.

type WebToolsState struct {
	// Enabled reports whether built-in web tools are active in the session.
	Enabled bool `json:"enabled"`
}
    WebToolsState is the payload of the web-tools-state custom entry.

