// File: "interface.go"

package version

// Interface describes the version component contract implemented by this
// package: it exposes formatted linker-injected build metadata.
//
// The contract is intentionally small; the package-level BuildInfo function
// and the package variables Version, GitHash, BuildTime are the public API.
type Interface interface {
	// BuildInfo returns version, optional git hash, and optional build time
	// formatted as one human-readable string.
	BuildInfo() string
}

// component is the package's implementation of Interface.
type component struct{}

// BuildInfo implements Interface by delegating to the package function.
func (component) BuildInfo() string { return BuildInfo() }

// Compile-time check that component satisfies Interface.
var _ Interface = component{}

// EOF: "interface.go"
