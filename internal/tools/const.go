// File: "const.go"

package tools

import "time"

// Immutable tool limits, thresholds, permissions and protocol constants.
const (
	// maxWalkFiles bounds filesystem walk results.
	maxWalkFiles = 5000

	// maxBashTimeout caps an explicit bash timeout parameter.
	maxBashTimeout = 10 * time.Minute

	// bashWaitDelay bounds waiting for shell stdout/stderr after exit.
	bashWaitDelay = 500 * time.Millisecond

	// filePerm is the mode for files created by write/edit/restore.
	filePerm = 0o644

	// dirPerm is the mode for directories created for tool writes.
	dirPerm = 0o755

	// snapshotDirPerm is the mode for snapshot directories.
	snapshotDirPerm = 0o700

	// snapshotFilePerm is the mode for snapshot files (may contain secrets).
	snapshotFilePerm = 0o600

	// ulimitKBPerMB converts MB to ulimit -v KiB.
	ulimitKBPerMB = 1024

	// ulimitBlocksPerMB converts MB to ulimit -f 512-byte blocks.
	ulimitBlocksPerMB = 2048

	// shellUlimitFailExit is the shell exit code when ulimit fails.
	shellUlimitFailExit = 125
)

// EOF: "const.go"
