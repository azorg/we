// File: "source.go"

package menu

import "errors"

// ErrNotFound reports an unknown node path.
var ErrNotFound = errors.New("menu: not found")

// ErrCancelled reports a cancelled interaction without applying changes.
var ErrCancelled = errors.New("menu: cancelled")

// Source is the host port supplying values and candidates for menu nodes.
// Implementations own validation, persistence and fail-closed behavior.
type Source interface {
	// Get returns the effective display value for an option path. Sensitive
	// leaves must return an empty value or a masked marker, never the secret.
	Get(path string) (string, error)

	// Set validates and applies value to an option path atomically.
	Set(path, value string) error

	// Unset resets/removes an optional value for path.
	Unset(path string) error

	// Choices returns candidates for a leaf or selection node.
	Choices(path string) ([]Choice, error)
}

// Choice describes one candidate value or item.
type Choice struct {
	Value       string
	Label       string
	Description string
	Current     bool
}

// Selector is implemented by sources that support selecting a non-configuration
// item (for example the active /model action); Session uses it for
// KindSelection nodes when available.
type Selector interface {
	Select(path, value string) (string, error)
}

// Actioner is implemented by sources that execute branch operations.
type Actioner interface {
	RunAction(path string) (string, error)
}

// EOF: "source.go"
