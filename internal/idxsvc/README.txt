package idxsvc // import "github.com/azorg/we/internal/idxsvc"

Package idxsvc is the thin facade for external workspace index providers.

The facade owns the registry of index providers, provider selection by action
and filters, budgeted fan-out with cancellation, validation of untrusted
structured replies, merging/deduplication/deterministic ordering and limits,
the complete/partial/error matrix, redaction and the shared text format.
It contains no language analyzers, no SQL schema and no knowledge of concrete
index storage: all indexing is implemented by external providers (SPEC
REQ-IDX-012..REQ-IDX-020).

A provider declares its identity, contract version, languages/extension mapping,
record kinds and supported operations, and implements the three contract
operations:

    build  - build or refresh the provider index
    query  - answer a structured query (search, sym, refs, file, map, docs, export)
    status - report freshness and counters without rebuilding

Every provider reply is untrusted data. The facade validates paths, line ranges,
size, record and warning counts, rejects secret-like names and redacts
secret-like values before the reply reaches CLI, JSON, MCP or an LLM. Forbidden
names and counters are never echoed in errors.

# Wire contract

Provider replies are JSON objects. Unknown fields are ignored and missing fields
default fail-closed:

    query reply:   {"status","records","truncated","warnings","message"}
    export reply:  {"status","records","truncated","warnings","message"}
                   (records is an array of up to the requested limit record
                   entries; truncated is true when more records exist)
    build reply:   {"status","files","records","db-bytes","warnings","message"}
    status reply:  {"status","state","files","records","db-bytes","contract-version","warnings","message"}

A record has the fields: path, start, end, line, kind, name, language, provider,
status, truncated, warnings. "status" is one of complete, partial, error;
a missing status is treated as error.

The facade returns Result values whose JSON field carries the same
envelopes: a query envelope {"status","records","truncated","warnings",
"message"}, a build/check/stats summary (files, records, db-bytes,
contract-version, stale, providers, warnings) and an export document
{"schema-version":1,"root","partial","truncated","providers":[{"id","status",
"records","files","db-bytes","state","warnings","items","truncated"}]}.
Export items hold up to the requested limit records per provider and the
truncated flags report that more records exist; derived views (refs line scan,
package map) are not part of the snapshot.

CONSTANTS

const (
	// DefaultLimit is the default number of returned records.
	DefaultLimit = 200

	// MaxLimit is the maximum number of returned records.
	MaxLimit = 500
)
const AgentOutputBytes = 16 * 1024
    AgentOutputBytes is the hard limit for an idx result sent to the model.

const ContractVersion = 1
    ContractVersion is the index provider contract version supported by the
    facade.

const NoProviderDiagnostic = "no index provider available (install and enable an index provider extension, for example index-go, index-c-family, index-rust, index-docs)"
    NoProviderDiagnostic is the explicit guidance shown when no index provider
    is active. The CLI, doctor and the MCP bridge share the same wording.


VARIABLES

var (
	// ErrNoProvider means no enabled provider matches the request.
	ErrNoProvider = errors.New("no index provider available")

	// ErrInvalidAction means the requested action is not known to the facade.
	ErrInvalidAction = errors.New("invalid index action")

	// ErrInvalidArgument means a request argument is missing or malformed.
	ErrInvalidArgument = errors.New("invalid index argument")

	// ErrPartial means a structural action could not be completed because a
	// provider was partial, truncated or failed.
	ErrPartial = errors.New("index result partial")

	// ErrProviderFailed means at least one provider failed its operation.
	ErrProviderFailed = errors.New("index provider failed")

	// ErrPermissionDenied means a provider does not hold the required grant.
	ErrPermissionDenied = errors.New("index provider permission denied")
)
    Sentinel errors reported by the facade.


FUNCTIONS

func AgentErrorText(text string, budget int) string
    AgentErrorText bounds a non-provider error without cutting its message.

func FormatRecords(action string, recs []Record, limit int) string
    FormatRecords renders records as compact, redacted, deduplicated and
    deterministically ordered text lines. Empty input yields "no matches" and a
    cut result ends with the "...[truncated]" marker.

func ReboundAgentOutput(original, masked string, budget int) string
    ReboundAgentOutput enforces the model budget on the result already kept in
    the transcript. Shorter masks cannot recover rows the tool stage dropped.

func RedactText(s string) string
    RedactText hides secret-like values in untrusted provider text.

func ServeMCP(ctx context.Context, reg *Registry, serverVersion string, in io.Reader, out io.Writer) error
    ServeMCP runs a stdio JSON-RPC 2.0 MCP server backed by reg over in/out
    until EOF.

    Supported methods: initialize (echoing the client protocol version),
    notifications/initialized, ping, tools/list and tools/call. Tool errors are
    returned as tool results with isError=true; protocol errors use JSON-RPC
    error codes. A registry without an active provider is still served: every
    tool call fails with the explicit no-provider diagnostic and no provider is
    called.


TYPES

type BuildSummary struct {
	// Root is the workspace root the providers were called for.
	Root string `json:"root,omitempty"`

	// Action is build, check or stats.
	Action string `json:"action,omitempty"`

	// Files is the total number of indexed files.
	Files int `json:"files"`

	// Records is the total number of indexed records.
	Records int `json:"records"`

	// DBBytes is the total private index storage size.
	DBBytes int64 `json:"db-bytes"`

	// Contract is the reported contract version.
	Contract int `json:"contract-version,omitempty"`

	// Stale is true when any provider reports a non-fresh state.
	Stale bool `json:"stale,omitempty"`

	// Partial is true when any provider was not complete.
	Partial bool `json:"partial,omitempty"`

	// Warnings are aggregated redacted provider warnings.
	Warnings []string `json:"warnings,omitempty"`

	// Providers holds the per-provider outcome in call order.
	Providers []ProviderStatus `json:"providers"`
}
    BuildSummary aggregates build, check and stats counters across providers.

type ConflictError struct {
	// ID is the id of the rejected provider.
	ID string

	// With is the id of the provider that already owns the coverage.
	With string

	// Key is the conflicting language name or file extension.
	Key string

	// Kind is "language" or "extension".
	Kind string
}
    ConflictError reports an ambiguous coverage overlap between two providers.

func (e *ConflictError) Error() string
    Error implements the error interface.

type Decl struct {
	// ID is the provider identity matching ^[a-z][a-z0-9-]{0,63}$.
	ID string `json:"id"`

	// Contract is the declared contract version; only ContractVersion is accepted.
	Contract int `json:"contract"`

	// Languages maps a language name to the lowercase file extensions it owns.
	Languages map[string][]string `json:"languages"`

	// Kinds lists the record kinds the provider emits.
	Kinds []string `json:"kinds"`

	// Actions lists the supported contract operations: build, query, status.
	Actions []string `json:"actions"`
}
    Decl is the declaration of one index provider.

type Diagnostic struct {
	// Provider is the provider id the diagnostic relates to, if any.
	Provider string `json:"provider,omitempty"`

	// Code is a stable machine-readable diagnostic code.
	Code string `json:"code"`

	// Message is a human-readable, redacted diagnostic text.
	Message string `json:"message"`
}
    Diagnostic is one non-fatal selection or provider finding.

type Filters struct {
	// Language requires the provider to declare this language.
	Language string

	// Provider requires the provider id to match.
	Provider string

	// Path requires the provider to declare the file extension of this path.
	Path string
}
    Filters narrows provider selection.

type Options struct {
	// MaxRecordBytes is the maximum length of a record text field.
	MaxRecordBytes int

	// MaxRecordsPerProvider is the maximum number of records per provider reply.
	MaxRecordsPerProvider int

	// MaxProviders is the maximum number of registered providers.
	MaxProviders int

	// ProviderTimeout is the per-provider call budget.
	ProviderTimeout time.Duration

	// TotalTimeout is the total fan-out budget shared by all providers.
	TotalTimeout time.Duration

	// BuildTimeout is the per-provider call budget of the build action. Zero
	// or negative means no facade-imposed build budget: the build action then
	// uses an explicitly configured ProviderTimeout when present and otherwise
	// only the caller context bounds the provider call.
	BuildTimeout time.Duration
}
    Options bounds one facade call. Zero values select the defaults.

type Provider interface {
	// Decl returns the provider declaration validated at registration.
	Decl() Decl

	// Call runs one contract operation (build, query or status) with
	// operation parameters and returns a structured JSON reply.
	Call(ctx context.Context, op string, params map[string]any) (json.RawMessage, error)
}
    Provider is an external index provider implementing the contract operations
    build, query and status.

type ProviderStatus struct {
	// ID is the provider id.
	ID string `json:"id"`

	// Status is the provider reply status.
	Status Status `json:"status"`

	// Message is the redacted provider message or failure reason.
	Message string `json:"message,omitempty"`

	// Files is the number of indexed files reported by the provider.
	Files int `json:"files,omitempty"`

	// Records is the number of records reported by the provider.
	Records int `json:"records,omitempty"`

	// DBBytes is the private index storage size reported by the provider.
	DBBytes int64 `json:"db-bytes,omitempty"`

	// State is the freshness state reported by the status operation.
	State string `json:"state,omitempty"`

	// Warnings are redacted provider warnings.
	Warnings []string `json:"warnings,omitempty"`
}
    ProviderStatus is the per-provider outcome of one facade call.

type Record struct {
	// Path is a relative slash-separated workspace path.
	Path string `json:"path"`

	// Start is the first line of a range (1-based); zero when unknown.
	Start int `json:"start,omitempty"`

	// End is the last line of a range (1-based); zero when unknown.
	End int `json:"end,omitempty"`

	// Line is a single line (1-based), used by refs hits.
	Line int `json:"line,omitempty"`

	// Kind is the record kind declared by the provider.
	Kind string `json:"kind,omitempty"`

	// Name is the declared name, reference or title.
	Name string `json:"name,omitempty"`

	// Owner is the declaring scope, such as the class or receiver of a method.
	Owner string `json:"owner,omitempty"`

	// Language is the language name of the record.
	Language string `json:"language,omitempty"`

	// Provider is the id of the provider that produced the record.
	Provider string `json:"provider,omitempty"`

	// Status is the completeness of this record: complete, partial or error.
	Status Status `json:"status,omitempty"`

	// Truncated marks a record cut by the provider.
	Truncated bool `json:"truncated,omitempty"`

	// Warnings are provider warnings attached to this record.
	Warnings []string `json:"warnings,omitempty"`
}
    Record is one structured provider hit. Records are untrusted provider data
    validated and sanitized by the facade.

type Registry struct {
	// Has unexported fields.
}
    Registry holds the registered index providers and explicit selection
    configuration (priority, enable/disable, revocation, workspace root).

func NewRegistry(opts Options) *Registry
    NewRegistry creates an empty registry with defaulted options.

func (r *Registry) Add(p Provider) error
    Add validates and registers a provider. Duplicate ids, invalid declarations,
    the provider limit and ambiguous coverage conflicts with an enabled provider
    are rejected without registering anything.

func (r *Registry) AddDisabled(p Provider) error
    AddDisabled validates and registers a provider that stays disabled until
    explicitly enabled. It applies the same declaration, duplicate id and
    provider limit checks as Add, but coverage overlaps never block it:
    a provider disabled by configuration is the explicit way to resolve a
    conflict, so disabled entries never conflict with enabled or disabled ones.

func (r *Registry) Decls() []Decl
    Decls returns the registered provider declarations ordered by id.

func (r *Registry) HasActive() bool
    HasActive reports whether at least one enabled, non-revoked provider exists.

func (r *Registry) IDs() []string
    IDs returns the registered provider ids in ascending order.

func (r *Registry) Remove(id string)
    Remove unregisters a provider by id.

func (r *Registry) Run(ctx context.Context, req Request) (Result, error)
    Run executes one facade action: selection, budgeted fan-out, reply
    validation, merging/deduplication/ordering/limits, the completeness matrix,
    redaction and formatting.

func (r *Registry) RunAgentText(ctx context.Context, req Request, budget int) (string, error)
    RunAgentText bounds the actual tool result before it enters the transcript.
    The configured tool budget cannot enlarge the transcript or model limit.
    CLI, MCP and JSON callers use the unchanged facade result. Errors stay
    errors.

func (r *Registry) Select(op string, f Filters) ([]Provider, []Diagnostic)
    Select returns the providers matching a contract operation and filters in
    deterministic order (explicit priority first, then id ascending), together
    with selection diagnostics. Disabled and revoked providers are excluded;
    they are reported when explicitly requested by the Provider filter.

func (r *Registry) SetEnabled(id string, enabled bool)
    SetEnabled enables or disables a provider; unknown ids are ignored.

func (r *Registry) SetEnabledChecked(id string, enabled bool) error
    SetEnabledChecked enables or disables a provider and reports a coverage
    conflict instead of enabling a provider that overlaps an enabled sibling.
    Unknown ids are ignored. On conflict the provider stays disabled and the
    conflict error names both providers.

func (r *Registry) SetPriority(ids []string)
    SetPriority sets the explicit provider preference order. The order never
    depends on provider registration or extension load order.

func (r *Registry) SetRevoked(id string, revoked bool)
    SetRevoked revokes or restores a provider grant; unknown ids are ignored.

func (r *Registry) SetRoot(root string)
    SetRoot sets the workspace root passed to provider calls.

type Request struct {
	// Action is build, check, stats, search, sym, refs, file, map, docs or export.
	Action string `json:"action"`

	// Query is the search or symbol text.
	Query string `json:"query,omitempty"`

	// Path is the file or directory filter.
	Path string `json:"path,omitempty"`

	// Language limits the call to providers declaring this language.
	Language string `json:"language,omitempty"`

	// Provider limits the call to one provider id.
	Provider string `json:"provider,omitempty"`

	// Limit is the maximum number of records; zero means DefaultLimit.
	Limit int `json:"limit,omitempty"`
}
    Request is one facade call.

type Result struct {
	// Action is the normalized action that was executed.
	Action string `json:"action"`

	// Text is the redacted compact text output.
	Text string `json:"text,omitempty"`

	// Records are the merged, deduplicated, ordered and limited records.
	Records []Record `json:"records,omitempty"`

	// JSON is the wire envelope of the call (query, summary or export document).
	JSON json.RawMessage `json:"json,omitempty"`

	// Partial is true when any provider or record was not complete.
	Partial bool `json:"partial,omitempty"`

	// Truncated is true when the provider or the facade cut the result.
	Truncated bool `json:"truncated,omitempty"`

	// Providers holds the per-provider outcome in call order.
	Providers []ProviderStatus `json:"providers,omitempty"`

	// Diagnostics holds selection and provider diagnostics in call order.
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}
    Result is the aggregated outcome of one facade call.

type Status string
    Status is the completeness of one provider reply or record.

const (
	// StatusComplete means the provider finished its work without gaps.
	StatusComplete Status = "complete"

	// StatusPartial means the provider produced a usable but incomplete result.
	StatusPartial Status = "partial"

	// StatusError means the provider failed or answered with a malformed reply.
	StatusError Status = "error"
)
