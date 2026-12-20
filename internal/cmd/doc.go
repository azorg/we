// File: "doc.go"

// Package cmd implements the command dispatcher for the we binary.
//
// The dispatcher follows the lightweight applet model from cnet/internal/cmd
// (D-14): one binary, a shared global flag/help/version path, and small
// applets implementing App. It intentionally avoids symlink aliases and
// keeps parsing explicit and testable. The initial slice provides only the
// global help/version plus the version and help applets; further applets
// (run, config, ext, mcp, auth, session, models, doctor) are added on top
// of the same contract.
package cmd

// EOF: "doc.go"
