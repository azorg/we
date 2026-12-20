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


TYPES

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

func (e *Engine) Enabled() bool
    Enabled reports whether masking is active.

func (e *Engine) Entities() []Entity
    Entities returns the masked values seen so far (type + token, no raw
    values).

func (e *Engine) Mask(text string) string
    Mask replaces sensitive values with stable reversible substitutions.
    It preserves escape syntax so repeated masking is idempotent. Use
    MaskForProvider for the outbound representation sent to an LLM.

func (e *Engine) MaskForProvider(text string) string
    MaskForProvider returns the masked representation sent to the LLM, decoding
    escaped markers to their literal form without interpreting them as markers.

func (e *Engine) SetEnabled(enabled bool)
    SetEnabled toggles masking for subsequent calls.

func (e *Engine) SetOptions(opts Options)
    SetOptions replaces masking options for subsequent calls while preserving
    the in-memory token vault.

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
}
    Options configures the sensitive-data masking engine.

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

