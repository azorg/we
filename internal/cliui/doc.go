// File: "doc.go"

// Package cliui provides the shared terminal/line UI primitives used by the
// CLI and the TUI: terminal detection, raw mode, terminal size, timed input,
// resize notifications, line input (including interactive TAB completion,
// history and Ctrl+C cancellation), hidden secret input and history.
//
// The design adapts ideas from cnet/pkg/xterm (see SPEC-D REQ-TERM-001 and
// D-13) without importing cnet or any external terminal library; only the Go
// standard library is used so the static binary stays self-contained.
package cliui

// EOF: "doc.go"
