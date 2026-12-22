package redact // import "github.com/azorg/we/internal/redact"


CONSTANTS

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
    Default inline masking marker values.


FUNCTIONS

func PreviewValue(value string) string
    PreviewValue returns a masked hint for value: the first and last rune
    with the middle replaced by "***"; short values keep only the first rune.
    The result never contains the full raw value and is meant for interactive
    redaction prompts (BUG 0063).


TYPES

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
    Candidate describes one unmasked automatic redaction candidate span.

type Engine struct {
	// Has unexported fields.
}
    Engine performs reversible masking of sensitive data at the model boundary.
    The vault mapping never leaves the process unless explicitly exported by the
    caller; masked text contains only format-safe reversible substitutions.

func New(opts Options) *Engine
    New creates an Engine with options.

func NewDefault() *Engine
    NewDefault returns a default enabled redaction engine.

func (e *Engine) Decision(value string) string
    Decision returns the remembered session decision for value or "".

func (e *Engine) EffectivePolicy() Policy
    EffectivePolicy returns the active session override or the base policy.

func (e *Engine) Enabled() bool
    Enabled reports whether masking is active.

func (e *Engine) Entities() []Entity
    Entities returns the masked values seen so far (type + token, no raw
    values).

func (e *Engine) Mask(text string) string
    Mask replaces explicit marked/tagged values and safe automatic candidates
    with stable reversible substitutions. It preserves escape syntax so repeated
    masking is idempotent. Workspace-relative context, public URLs and domains
    remain untouched per the safe candidate policy.

func (e *Engine) MaskCandidates(text string) string
    MaskCandidates masks all automatic candidates in text, leaving explicit
    markers untouched (they are handled by MaskExplicitForProvider).

func (e *Engine) MaskCandidatesWhere(text string, include func(Candidate) bool) string
    MaskCandidatesWhere masks automatic candidates for which include returns
    true (nil include masks all candidates). Explicit markers are untouched.

func (e *Engine) MaskExplicitForProvider(text string) string
    MaskExplicitForProvider masks only explicit inline markers and configured
    tags, decodes escaped markers, and leaves automatic candidates untouched.

func (e *Engine) MaskForProvider(text string) string
    MaskForProvider returns the masked representation sent to the LLM, decoding
    escaped markers to their literal form without interpreting them as markers.

func (e *Engine) Policy() Policy
    Policy returns the configured base redaction policy.

func (e *Engine) RememberDecision(value, decision string)
    RememberDecision records a per-value mask/send decision for the session so
    the same value is not asked about repeatedly. Only a digest is stored.

func (e *Engine) ScanCandidates(text string) []Candidate
    ScanCandidates returns automatic redaction candidates found in text using
    the safe candidate policy (workspace paths, public URLs/domains and code
    identifiers are not candidates). Explicit markers/tags are expected to have
    been processed separately.

func (e *Engine) SessionPolicy() Policy
    SessionPolicy returns the active session override policy or "".

func (e *Engine) SetEnabled(enabled bool)
    SetEnabled toggles masking for subsequent calls.

func (e *Engine) SetOptions(opts Options)
    SetOptions replaces masking options for subsequent calls while preserving
    the in-memory token vault.

func (e *Engine) SetPolicy(p Policy)
    SetPolicy updates the configured base redaction policy.

func (e *Engine) SetSessionPolicy(p Policy)
    SetSessionPolicy overrides the effective policy for the current session.
    An empty value clears the override and restores the base policy.

func (e *Engine) SetWorkspace(workspace string)
    SetWorkspace updates the canonical session workspace used to exempt
    operational paths from redaction candidates.

func (e *Engine) StreamDecoder() *StreamDecoder
    StreamDecoder returns a decoder bound to this engine's placeholder vault.

func (e *Engine) Unmask(text string) string
    Unmask restores placeholders back to their original values.

func (e *Engine) Unresolved(text string) []string
    Unresolved returns placeholder-shaped tokens in text that are not present
    in the vault, in order of first appearance. Known tokens are ignored,
    so callers can check for leftovers after Unmask (for example placeholders
    from a resumed session whose in-memory vault was not persisted, or invented
    by the model).

type Entity struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}
    Entity describes one masked occurrence.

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
    Markers configures explicit inline sensitive-data markers.

func DefaultMarkers() Markers
    DefaultMarkers returns the default marker settings.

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
    Options configures the sensitive-data masking engine.

type Policy string
    Policy selects how automatic redaction candidates are handled before an
    outbound LLM request: ask the user, mask silently, or send without masking.

const (
	// PolicyAsk requires an explicit user decision when candidates are found.
	PolicyAsk Policy = "ask"
	// PolicyMask masks all detected candidates without prompting.
	PolicyMask Policy = "mask"
	// PolicySend sends detected candidates without masking or prompting.
	PolicySend Policy = "send"
)
    Supported redaction policies.

func NormalizePolicy(value string) Policy
    NormalizePolicy maps configuration values to a supported redaction policy.
    Empty or unknown values fall back to PolicyAsk (the safe default).

type StreamDecoder struct {
	// Has unexported fields.
}
    StreamDecoder restores placeholders incrementally across split chunks
    while never emitting partial substitutions. One decoder should be used per
    streamed text or thinking channel.

func (d *StreamDecoder) Flush() string
    Flush returns any buffered remainder and resets the decoder.

func (d *StreamDecoder) Write(chunk string) string
    Write consumes an incremental chunk and returns safe restored text.
    A trailing prefix of any known substitution is buffered until the next Write
    or Flush.

