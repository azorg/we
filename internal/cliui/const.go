// File: "const.go"

package cliui

import "time"

// Immutable line-UI input parser constants.
const (
	// escapeSequenceTimeout bounds reading the remaining bytes of an escape or
	// function-key sequence.
	escapeSequenceTimeout = 50 * time.Millisecond
)

// EOF: "const.go"
