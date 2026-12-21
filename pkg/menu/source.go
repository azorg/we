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

// ArgActioner is an optional extension of Actioner for operations that accept
// structured arguments. Session calls RunActionArgs with nil arguments when
// no interactive form was used.
type ArgActioner interface {
	RunActionArgs(path string, args []string) (string, error)
}

// ChildrenProvider is an optional interface for sources that expose dynamic
// child nodes under a node without static children. Returned nodes may omit
// Parent/Path; the session fills them in.
type ChildrenProvider interface {
	Children(path string) ([]Node, error)
}

// Step is one prompt step of a generic operation form.
type Step struct {
	ID          string
	Title       string
	Description string
	Prompt      string
	Placeholder string
	ValueKind   ValueKind
	Sensitive   bool
	Choices     []Choice
}

// Form describes an optional multi-step operation form for a node.
type Form struct {
	Path        string
	Title       string
	Description string
	Steps       []Step
}

// FormProvider is an optional interface for sources that expose forms.
type FormProvider interface {
	Form(path string) (*Form, error)
}

// EOF: "source.go"
