// File: "doc.go"

// Package session stores agent conversations as local JSONL sessions.
//
// Each session file contains one header line followed by one JSON message
// per line. Files are written atomically with 0600 permissions under the
// sessions directory (WE_SESSION_DIR or ~/.we/sessions). The package is
// UI-agnostic and keeps no global state, so CLI, TUI, web and GUI frontends
// can share it.
package session

// EOF: "doc.go"
