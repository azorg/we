// File: "version.go"

package version

// DEFAULT_VERSION is used when no version is injected at build time.
const DEFAULT_VERSION = "0.0.0"

// Build metadata injected via -ldflags -X.
var (
	// Version is the build version (for example "0.0.1").
	Version = DEFAULT_VERSION

	// GitHash is the short git commit hash of the build, if available.
	GitHash string

	// BuildTime is the build timestamp, if available.
	BuildTime string
)

// BuildInfo returns build metadata as a single string:
//
//	0.0.1+abc1234 (build 2026-12-19T00:00:00Z)
//
// GitHash and BuildTime are appended only when non-empty. The string is
// composed on every call, so help/version output never serves stale data.
func BuildInfo() string {
	info := Version
	if GitHash != "" {
		info += "+" + GitHash
	}
	if BuildTime != "" {
		info += " (build " + BuildTime + ")"
	}
	return info
}

// EOF: "version.go"
