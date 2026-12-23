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
	// DefaultAsIsPrefix opens an inline exemption marker that disables
	// redaction for the enclosed literal text.
	DefaultAsIsPrefix = "#" + "as-is["
	// DefaultEnabled keeps masking enabled when Options is zero.
	DefaultEnabled = true
	// DefaultStyle is the default substitution style (format-preserving).
	DefaultStyle = "surrogate"
	// PlaceholderStyle is the opaque-token fallback style.
	PlaceholderStyle = "placeholder"
	// SurrogateStyle is the format-preserving style.
	SurrogateStyle = "surrogate"
	// SurrogateGuardOff disables the surrogate-shaped value guard.
	SurrogateGuardOff = "off"
	// SurrogateGuardWarn warns on surrogate-shaped values missing from the
	// vault and still executes the tool.
	SurrogateGuardWarn = "warn"
	// SurrogateGuardReject rejects tool calls with surrogate-shaped values
	// missing from the vault.
	SurrogateGuardReject = "reject"
	// DefaultSurrogateGuard is the default guard mode.
	DefaultSurrogateGuard = SurrogateGuardWarn
)

// EOF: "defaults.go"
