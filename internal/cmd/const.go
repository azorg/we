// File: "const.go"

package cmd

// Immutable CLI file permissions and shared defaults.
const (
	// DefaultDirPerm is the mode for CLI-created directories.
	DefaultDirPerm = 0o700
	// DefaultConfigDirPerm is the mode for config parent directories.
	DefaultConfigDirPerm = 0o750
	// DefaultConfigFilePerm is the mode for config files.
	DefaultConfigFilePerm = 0o640
	// DefaultFilePerm is the mode for generated diagnostic/export files.
	DefaultFilePerm = 0o600
	// DefaultPublicFilePerm is the mode for public key files.
	DefaultPublicFilePerm = 0o644
	// defaultDefaultExtensionTimeoutSeconds is the fallback extension timeout.
	defaultDefaultExtensionTimeoutSeconds = 5
)

// EOF: "const.go"
