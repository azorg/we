// File: "interface.go"

package config

// Loader is the configuration component contract implemented by this package.
type Loader interface {
	// Load reads and validates effective configuration.
	Load(path string) (Config, error)

	// Save writes configuration atomically, preserving YAML comments when
	// requested.
	Save(path string, noComments bool) error
}

// Compile-time check for the package helper implementation.
var _ Loader = (*Store)(nil)

// EOF: "interface.go"
