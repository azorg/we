// File: "const.go"

package audit

// Immutable audit journal limits and permissions.
const (
	// auditDirPerm is the mode for the audit directory.
	auditDirPerm = 0o700

	// auditFilePerm is the mode for the audit journal file.
	auditFilePerm = 0o600

	// scanInitialBuffer and scanMaxBuffer bound journal line scanning.
	scanInitialBuffer = 64 * 1024
	scanMaxBuffer     = 4 * 1024 * 1024

	// digestPreviewLen is the displayed digest prefix length.
	digestPreviewLen = 12
)

// EOF: "const.go"
