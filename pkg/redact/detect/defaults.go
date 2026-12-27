// File: "defaults.go"

package detect

// Default values used when a template omits optional fields.
const (
	// DefaultCaptureName is the capture group name preferred when a template
	// does not set capture or captures.
	DefaultCaptureName = "secret"

	// DefaultPriority is the default template priority.
	DefaultPriority = 0

	// EmbeddedVersion is the version of the embedded library format.
	EmbeddedVersion = 1
)

// EOF: "defaults.go"
