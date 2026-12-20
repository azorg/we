// File: "interface.go"

package redact

// Markers configures explicit inline sensitive-data markers.
type Markers struct {
	// Enabled toggles inline markers (default true when Markers is nil).
	Enabled bool

	// Prefix is the opening marker sequence including any opening bracket
	// (default "#hide[").
	Prefix string

	// Close is the closing bracket sequence (default "]").
	Close string

	// Escape is the escape sequence for a literal prefix/close/escape
	// (default "\\").
	Escape string
}

// Options configures the sensitive-data masking engine.
type Options struct {
	// Enabled toggles masking; default configuration enables it.
	Enabled bool

	// Entities limits auto-detected entity types (empty means all defaults).
	Entities []string

	// Allowlist lists literal values that must never be masked.
	Allowlist []string

	// Tags maps literal values to a custom entity tag (masked with that tag).
	Tags map[string]string

	// Markers configures explicit inline markers; nil enables defaults.
	Markers *Markers

	// Style selects the replacement style: "placeholder" (default opaque
	// reversible tokens) or "surrogate" (format-preserving reversible values).
	Style string
}

// Entity describes one masked occurrence.
type Entity struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

// EOF: "interface.go"
