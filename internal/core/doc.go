// File: "doc.go"

// Package core implements the We Extend agent loop.
//
// The loop sends messages to an LLM provider, executes tool calls through
// internal/tools under a permission mode, feeds tool results back to the
// model, and repeats until the model returns a final text answer or the
// step limit is reached. Session persistence and TUI integration are added
// on top of this core in later slices.
package core

// EOF: "doc.go"
