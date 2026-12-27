// File: "interface.go"

package session

import (
	"context"
	"encoding/json"
	"time"

	"github.com/azorg/we/internal/llm"
)

// Header is stored as the first JSONL line of a session file.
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

// CustomEntry is an opaque session-scoped state record (for example the
// built-in web-tools-state toggle, REQ-TOOL-004).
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

// UnmarshalJSON decodes a custom entry with both the canonical custom-type
// key and the legacy customType alias.
func (e *CustomEntry) UnmarshalJSON(data []byte) error {
	return e.LegacyUnmarshalJSON(data)
}

// LegacyUnmarshalJSON decodes a custom entry accepting legacy key names.
func (e *CustomEntry) LegacyUnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if v, ok := raw["customType"]; ok {
		if _, exists := raw["custom-type"]; !exists {
			raw["custom-type"] = v
		}
		delete(raw, "customType")
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	type alias CustomEntry
	var out alias
	if err := json.Unmarshal(normalized, &out); err != nil {
		return err
	}
	*e = CustomEntry(out)
	return nil
}

// Session is one stored conversation.
type Session struct {
	// Header is the session metadata.
	Header Header

	// Messages is the conversation transcript.
	Messages []llm.Message

	// Custom holds optional session-scoped custom state entries.
	Custom []CustomEntry
}

// WebToolsState is the payload of the web-tools-state custom entry.
type WebToolsState struct {
	// Enabled reports whether built-in web tools are active in the session.
	Enabled bool `json:"enabled"`
}

// CustomWebToolsState is the session custom entry type for web tool state.
const CustomWebToolsState = "web-tools-state"

// CustomLabel is the session custom entry type for tree message labels.
const CustomLabel = "label"

// Label marks one message index in the session tree.
type Label struct {
	// Index is the 1-based message index.
	Index int `json:"index"`

	// Label is the display marker; empty removes the label.
	Label string `json:"label"`

	// Time is the label timestamp (RFC3339).
	Time string `json:"time,omitempty"`
}

// Info is lightweight session metadata for lists.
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

// SearchOptions filters and sorts stored sessions for session pickers.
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

// Store is the session persistence component contract.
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

// Compile-time check for the filesystem store implementation.
var _ Store = (*FileStore)(nil)

// EOF: "interface.go"
