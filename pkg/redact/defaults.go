// File: "defaults.go"

package redact

// Default values used when Options omits a field.
const (
	// DefaultMarkerPrefix opens an inline masking marker.
	DefaultMarkerPrefix = "#" + "hide["
	// DefaultMarkerClose closes an inline masking marker.
	DefaultMarkerClose = "]"
	// DefaultMarkerEscape escapes a literal marker sequence.
	DefaultMarkerEscape = `\`
	// DefaultEnabled keeps masking enabled when Options is zero.
	DefaultEnabled = true
	// DefaultStyle is the default substitution style (format-preserving).
	DefaultStyle = "surrogate"
	// PlaceholderStyle is the opaque-token fallback style.
	PlaceholderStyle = "placeholder"
	// SurrogateStyle is the format-preserving style.
	SurrogateStyle = "surrogate"
)

// EOF: "defaults.go"
