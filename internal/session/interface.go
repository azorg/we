// File: "interface.go"

package session

import (
	"context"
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

// Session is one stored conversation.
type Session struct {
	// Header is the session metadata.
	Header Header

	// Messages is the conversation transcript.
	Messages []llm.Message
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

	// Updated is the last update timestamp.
	Updated time.Time `json:"updated"`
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
