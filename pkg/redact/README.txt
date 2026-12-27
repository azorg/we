package redact // import "github.com/azorg/we/pkg/redact"

Package redact performs reversible format-preserving masking of sensitive data
at a trust boundary (for example before sending text to an LLM).

The package is a public, standard-library-only library with no imports from the
we internal tree. It combines:

  - pkg/redact/detect: a zero-config embedded template library plus loaders for
    external YAML, JSON and TXT template libraries. Templates match a complex
    expression and mark the sensitive span inside it (for example a Russian
    passport keeps the word "паспорт" and masks only the series and number);
  - pkg/redact/transform: declarative replacement rules. A rule maps character
    classes to allowed replacement classes (digits to digits, letters to the
    same script and case, separators preserved), repairs checksums (INN,
    SNILS, OGRN, OGRNIP, Luhn, IBAN, Russian bank account) or runs a structured
    generator (path, URL, email, domain, UUID, IP, MAC, access token, password,
    PEM key, coordinates, address, phone);
  - pkg/redact/dict: optional user-supplied dictionaries. No name, surname,
    city or brand lists are built in; dictionaries are loaded from external
    libraries and can be attached through options.

By default the engine uses the format-preserving "surrogate" style:
substitutions keep the shape and category of the original value and remain
reversible through an in-memory vault. The "placeholder" style (opaque
__WE_<nonce>_<KIND>_<seq>__ tokens) and Enabled=false are emergency fallbacks.
Unmask, StreamDecoder and Unresolved support both styles.

The package preserves the existing redaction contract: explicit inline markers,
tags, allowlists, entity filters, per-value decisions, policy (ask/mask/send),
workspace path exemptions and unique stable substitutions for the same
source value within one engine. The inline masking marker masks a value
unconditionally, while the inverse #as-is[...] marker passes its enclosed
literal text to the provider without redaction.

CONSTANTS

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

	// SurrogateGuardAuto rejects surrogate-shaped values whose estimated
	// invention probability reaches SurrogateInventionThreshold and warns on
	// the remaining unresolved surrogate-shaped values.
	SurrogateGuardAuto = "auto"

	// SurrogateInventionThreshold is the estimated invention probability in
	// percent at or above which the auto guard rejects the tool call.
	SurrogateInventionThreshold = 80

	// DefaultSurrogateGuard is the default guard mode.
	DefaultSurrogateGuard = SurrogateGuardAuto
)
    Default values used when Options omits a field.


FUNCTIONS

func FormatSurrogateFindings(findings []string) string
    FormatSurrogateFindings renders surrogate findings for a tool result warning
    or error: bounded count and per-value length, so a long invented path cannot
    bloat the transcript.

func NormalizeSurrogateGuard(guard string) string
func PreviewValue(value string) string
    PreviewValue returns a masked hint for value: the first and last rune
    with the middle replaced by "***"; short values keep only the first rune.
    The result never contains the full raw value and is meant for interactive
    redaction prompts.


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
    caller; masked text contains only reversible substitutions.

func New(opts Options) *Engine
    New creates an Engine with options. External library load errors do not
    disable the embedded zero-config library; use NewChecked to fail closed on
    them and Err to inspect a stored error.

func NewChecked(opts Options) (*Engine, error)
    NewChecked creates an Engine and returns any external library, dictionary or
    template compilation error.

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

func (e *Engine) Err() error
    Err returns the external library load/compile error stored by New, if any.

func (e *Engine) FinalizeAsIs(text string) string
    FinalizeAsIs restores the literal contents of #as-is[...] exemptions that
    were kept as internal placeholders by MaskExplicitForScan. The marker
    delimiters themselves are not restored.

func (e *Engine) ImportVault(entries []VaultEntry) error
    ImportVault merges saved substitutions into the engine vault. It is atomic:
    a conflict or invalid entry leaves the vault unchanged. Existing mappings
    win when they are identical; conflicting source or token mappings return an
    error.

func (e *Engine) InventedSurrogates(text string) []string
    InventedSurrogates returns unresolved surrogate-shaped values in text whose
    estimated invention probability reaches SurrogateInventionThreshold percent.

func (e *Engine) LoadLibrary(extra detect.Library) error
    LoadLibrary merges an extra template library and recompiles the matcher.

func (e *Engine) LoadLibraryFile(path string) error
    LoadLibraryFile loads and merges an external YAML, JSON or TXT template
    library file.

func (e *Engine) MarkIssuedSubstitutions(text string)
    MarkIssuedSubstitutions records only known substitution tokens present
    in text. It is used for replayed assistant messages, whose own invented
    surrogate-shaped literals must not be mistaken for values issued to the
    model by the runtime.

func (e *Engine) MarkIssuedSurrogates(text string)
    MarkIssuedSurrogates records surrogate-shaped values and known substitutions
    in text as presented to the model (system prompt, user input, tool results,
    tool definitions). Later unresolved surrogate-shaped values are correlated
    with this set to estimate whether the model invented them.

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

func (e *Engine) MaskExplicitForScan(text string) string
    MaskExplicitForScan masks explicit inline markers and configured tags
    like MaskExplicitForProvider, but keeps #as-is[...] exemptions as internal
    placeholders so a following ScanCandidates/MaskCandidates pass does not
    select values inside them. Call FinalizeAsIs on the final request text.

func (e *Engine) MaskForProvider(text string) string
    MaskForProvider returns the masked representation sent to the LLM, decoding
    escaped markers to their literal form without interpreting them as markers.

func (e *Engine) MaskFragments(text string, fragments map[string]string) string
    MaskFragments masks occurrences of literal user-supplied fragments in text.
    The fragments map contains value to kind; empty kind defaults to CUSTOM.

func (e *Engine) MaskValue(value, kind string) string
    MaskValue substitutes an arbitrary user-supplied value and stores it in the
    vault. An empty kind defaults to CUSTOM. It returns the value unchanged when
    masking is disabled.

func (e *Engine) Policy() Policy
    Policy returns the configured base redaction policy.

func (e *Engine) RememberDecision(value, decision string)
    RememberDecision records a per-value mask/send decision for the session so
    the same value is not asked about repeatedly. Only a digest is stored.

func (e *Engine) Replacement(value string) (string, bool)
    Replacement returns the known substitution for value from the vault.
    It is used by local approval dialogs to show what masking would replace a
    value with without generating a second, different substitution.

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
    the in-memory token vault. External libraries are not reloaded; use
    LoadLibrary or LoadLibraryFile for that.

func (e *Engine) SetPolicy(p Policy)
    SetPolicy updates the configured base redaction policy.

func (e *Engine) SetSessionPolicy(p Policy)
    SetSessionPolicy overrides the effective policy for the current session.
    An empty value clears the override and restores the base policy.

func (e *Engine) SetWorkspace(workspace string)
    SetWorkspace updates the canonical session workspace used to exempt
    operational paths from redaction candidates.

func (e *Engine) StreamDecoder() *StreamDecoder
    StreamDecoder returns a decoder bound to this engine's substitution vault.

func (e *Engine) Style() string
    Style returns the configured substitution style.

func (e *Engine) SurrogateGuard() string
    SurrogateGuard returns the configured surrogate guard mode.

func (e *Engine) SurrogateInventionProbability(value string) int
    SurrogateInventionProbability returns an estimated probability in
    percent (0..100) that value was invented by the model rather than being
    a known substitution or a literal value previously presented to it. Known
    substitutions, allowlisted values and exact issued literals score 0.

func (e *Engine) SurrogateSimilarity(value string) int
    SurrogateSimilarity returns the best similarity in percent (0..100) between
    value and surrogate-shaped values previously issued to the model. It is the
    correlation step used by SurrogateInventionProbability.

func (e *Engine) Unmask(text string) string
    Unmask restores substitutions back to their original values.

func (e *Engine) UnmaskValue(token string) (string, bool)
    UnmaskValue restores one known substitution to its original value.

func (e *Engine) Unresolved(text string) []string
    Unresolved returns placeholder-shaped tokens in text that are not present
    in the vault, in order of first appearance. Known tokens are ignored,
    so callers can check for leftovers after Unmask (for example placeholders
    from a resumed session whose in-memory vault was not persisted, or invented
    by the model).

func (e *Engine) UnresolvedSurrogateFindings(text string) []SurrogateFinding
    UnresolvedSurrogateFindings returns high-confidence surrogate-shaped values
    in text that are not present in the vault, together with their estimated
    invention probability in percent. Values already issued to the model as
    literal text, known substitutions, allowlisted values and placeholder tokens
    are not reported. The result preserves document order and contains unique
    values.

func (e *Engine) UnresolvedSurrogates(text string) []string
    UnresolvedSurrogates returns the values of UnresolvedSurrogateFindings in
    document order.

func (e *Engine) Vault() []VaultEntry
    Vault returns a deterministic snapshot of the engine vault. It contains
    original sensitive values and must be handled as a secret by the caller.

type Entity struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}
    Entity describes one masked occurrence.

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
    Markers configures explicit inline masking markers.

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
    StreamDecoder restores substitutions incrementally across split chunks
    while never emitting partial substitutions. One decoder should be used per
    streamed text or thinking channel.

func (d *StreamDecoder) Flush() string
    Flush returns any buffered remainder and resets the decoder.

func (d *StreamDecoder) Write(chunk string) string
    Write consumes an incremental chunk and returns safe restored text.
    A trailing prefix of any known substitution is buffered until the next Write
    or Flush.

type SurrogateFinding struct {
	// Value is the surrogate-shaped token found in tool arguments.
	Value string

	// Probability is the estimated probability in percent that the model
	// invented the value instead of using what was issued to it.
	Probability int
}
    SurrogateFinding is one unresolved surrogate-shaped value with its estimated
    invention probability in percent (0..100).

type VaultEntry struct {
	// Source is the original sensitive value.
	Source string

	// Token is the substitution that represents Source.
	Token string

	// Kind is the entity kind associated with the substitution.
	Kind string
}
    VaultEntry is one reversible substitution held in an Engine vault.

