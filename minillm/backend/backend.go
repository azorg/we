// File: "backend.go"

// Package backend defines the generation contract of the local mini LLM and
// its CPU implementation on top of a GGUF engine.
package backend

import (
	"context"
	"errors"
)

// ErrContextOverflow reports that a prompt does not fit the context window.
var ErrContextOverflow = errors.New("backend: context length exceeded")

// Message is one conversation turn passed to the model.
type Message struct {
	// Role is system, user or assistant.
	Role string

	// Content is the plain text of the turn.
	Content string
}

// Request is one chat completion request.
type Request struct {
	// Model is the requested model identifier (informational).
	Model string

	// Messages is the conversation in display order.
	Messages []Message

	// MaxTokens limits generated tokens (0 uses the backend default).
	MaxTokens int

	// Temperature overrides the model sampling temperature when non-nil.
	Temperature *float64

	// TopP overrides top-p sampling when non-nil.
	TopP *float64

	// TopK overrides top-k sampling when non-nil.
	TopK *int

	// Stop holds stop strings; generation ends before the first one.
	Stop []string
}

// Result is the outcome of one generation.
type Result struct {
	// Text is the generated text without stop strings.
	Text string

	// PromptTokens is the number of prompt tokens fed.
	PromptTokens int

	// CompletionTokens is the number of generated tokens (including EOG).
	CompletionTokens int

	// FinishReason is "stop" or "length".
	FinishReason string
}

// Backend generates text for chat requests. Implementations must be safe for
// concurrent calls.
type Backend interface {
	// ModelID returns the default model identifier.
	ModelID() string

	// ContextWindow returns the usable context length in tokens.
	ContextWindow() int

	// Generate draws one answer for req and calls emit for every produced
	// text piece when emit is not nil. A stop string or EOG ends the answer.
	Generate(ctx context.Context, req Request, emit func(piece string) error) (Result, error)

	// Close releases model resources.
	Close() error
}

// EOF: "backend.go"
