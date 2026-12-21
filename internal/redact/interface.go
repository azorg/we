// File: "interface.go"

package redact

import "strings"

// Policy selects how automatic redaction candidates are handled before an
// outbound LLM request: ask the user, mask silently, or send without masking.
type Policy string

// Supported redaction policies.
const (
	// PolicyAsk requires an explicit user decision when candidates are found.
	PolicyAsk Policy = "ask"
	// PolicyMask masks all detected candidates without prompting.
	PolicyMask Policy = "mask"
	// PolicySend sends detected candidates without masking or prompting.
	PolicySend Policy = "send"
)

// NormalizePolicy maps configuration values to a supported redaction policy.
// Empty or unknown values fall back to PolicyAsk (the safe default).
func NormalizePolicy(value string) Policy {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case string(PolicyMask):
		return PolicyMask
	case string(PolicySend):
		return PolicySend
	default:
		return PolicyAsk
	}
}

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

	// Policy selects the automatic redaction policy: ask (default), mask or send.
	Policy Policy

	// Workspace is the canonical session workspace; absolute paths inside it
	// are operational context and are not redaction candidates.
	Workspace string
}

// Entity describes one masked occurrence.
type Entity struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

// Candidate describes one unmasked automatic redaction candidate span.
type Candidate struct {
	// Kind is the entity kind (EMAIL, SECRET, PATH, ...).
	Kind string `json:"kind"`

	// Value is the raw candidate value (never logged or sent to the provider
	// without an explicit user decision).
	Value string `json:"-"`

	// Start and End are byte offsets of the candidate in the scanned text.
	Start int `json:"-"`

	// End is the exclusive byte offset of the candidate in the scanned text.
	End int `json:"-"`
}

// EOF: "interface.go"
