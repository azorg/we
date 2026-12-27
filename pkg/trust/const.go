// File: "const.go"

package trust

// Decision is a saved project trust decision.
const (
	// Ask requires a decision (default).
	Ask Decision = "ask"

	// Trusted loads project resources.
	Trusted Decision = "trusted"

	// Denied blocks project resources.
	Denied Decision = "denied"
)

// Immutable trust store format constants.
const (
	// trustVersion is the current trust store version.
	trustVersion = 1

	// trustAltYAMLFile and trustJSONFile are alternate store filenames.
	trustAltYAMLFile = "trust.yml"
	trustJSONFile    = "trust.json"

	// trustDirPerm is the mode for the trust directory.
	trustDirPerm = 0o700

	// trustFilePerm is the mode for the trust store file.
	trustFilePerm = 0o600
)

// EOF: "const.go"
