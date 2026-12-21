// File: "doc.go"

// Package menu provides a UI-independent model for tree menus and selection
// flows shared by CLI and TUI adapters.
//
// The package contains only generic navigation and interaction state: a tree
// of nodes with canonical paths, optional explicit aliases, a value Source
// port, a deterministic Session state machine, a TAB/Shift+TAB candidate
// cycle, and a structured View. It does not know about configuration files,
// terminal rendering, ANSI, YAML, networking, or secrets storage.
package menu

// EOF: "doc.go"
