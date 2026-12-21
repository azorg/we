// File: "defaults.go"

package redact

// Default inline masking marker values.
const (
	// DefaultMarkerPrefix opens an inline masking marker.
	DefaultMarkerPrefix = "#hide["
	// DefaultMarkerClose closes an inline masking marker.
	DefaultMarkerClose = "]"
	// DefaultMarkerEscape escapes a literal marker sequence.
	DefaultMarkerEscape = `\`
	// DefaultEnabled keeps masking enabled when Options is zero.
	DefaultEnabled = true
)

// EOF: "defaults.go"
