// File: "interface.go"

package redact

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
}

// Entity describes one masked occurrence.
type Entity struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

// EOF: "interface.go"
