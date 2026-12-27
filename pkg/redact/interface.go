// File: "interface.go"

package redact

import (
	"strings"

	"github.com/azorg/we/pkg/redact/detect"
)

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

// Markers configures explicit inline masking markers.
type Markers struct {
	// Enabled toggles inline markers (default true when Markers is nil). It
	// covers both the masking marker and the inverse #as-is[...] exemption
	// marker.
	Enabled bool

	// Prefix is the opening marker sequence including any opening bracket
	// (default "#hide[").
	Prefix string

	// AsIsPrefix is the opening exemption marker sequence including any
	// opening bracket (default "#as-is[").
	AsIsPrefix string

	// Close is the closing marker sequence (default "]").
	Close string

	// Escape is the escape sequence for a literal prefix/close/escape
	// (default "\").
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

	// Style selects the replacement style: "surrogate" (default,
	// format-preserving reversible values) or "placeholder" (opaque reversible
	// tokens, emergency fallback for old sessions).
	Style string

	// Policy selects the automatic redaction policy: ask (default), mask or send.
	Policy Policy

	// Workspace is the canonical session workspace; absolute paths inside it
	// are operational context and are not redaction candidates.
	Workspace string

	// Library is an optional extra template library merged over the embedded
	// library (later templates override earlier ones by ID).
	Library *detect.Library

	// Libraries lists paths to external YAML, JSON or TXT template libraries
	// loaded in order and merged over the embedded library.
	Libraries []string

	// Dictionaries adds or replaces user-supplied word dictionaries; no word
	// lists are built into the package.
	Dictionaries map[string][]string

	// DisableEmbedded disables the built-in zero-config template library
	// (useful for tests and fully external configurations).
	DisableEmbedded bool

	// SurrogateGuard selects handling of surrogate-shaped values in tool
	// arguments that are not present in the vault: "off", "warn" (default) or
	// "reject". The engine reports them through UnresolvedSurrogates.
	SurrogateGuard string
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
