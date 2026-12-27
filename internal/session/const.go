// File: "const.go"

package session

// Immutable session format and storage constants.
const (
	// sessionVersion is the current JSONL session format version.
	sessionVersion = 1

	// sessionDirPerm is the mode for the sessions directory.
	sessionDirPerm = 0o700

	// sessionFilePerm is the mode for session files (may contain user data).
	sessionFilePerm = 0o600

	// sessionIDBytes is the random session id size.
	sessionIDBytes = 6

	// scannerInitialBuffer and scannerMaxBuffer bound JSONL line scanning.
	scannerInitialBuffer = 64 * 1024
	scannerMaxBuffer     = 16 * 1024 * 1024

	// fallbackIDLayout is the timestamp layout for fallback session ids.
	fallbackIDLayout = "session-%d"
)

// EOF: "const.go"
