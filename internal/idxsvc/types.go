// File: "types.go"

package idxsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Status is the completeness of one provider reply or record.
type Status string

const (
	// StatusComplete means the provider finished its work without gaps.
	StatusComplete Status = "complete"

	// StatusPartial means the provider produced a usable but incomplete result.
	StatusPartial Status = "partial"

	// StatusError means the provider failed or answered with a malformed reply.
	StatusError Status = "error"
)

// ContractVersion is the index provider contract version supported by the facade.
const ContractVersion = 1

const (
	// DefaultLimit is the default number of returned records.
	DefaultLimit = 200

	// MaxLimit is the maximum number of returned records.
	MaxLimit = 500
)

// Sentinel errors reported by the facade.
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

// Decl is the declaration of one index provider.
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

// Record is one structured provider hit. Records are untrusted provider data
// validated and sanitized by the facade.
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

// Provider is an external index provider implementing the contract
// operations build, query and status.
type Provider interface {
	// Decl returns the provider declaration validated at registration.
	Decl() Decl

	// Call runs one contract operation (build, query or status) with
	// operation parameters and returns a structured JSON reply.
	Call(ctx context.Context, op string, params map[string]any) (json.RawMessage, error)
}

// Filters narrows provider selection.
type Filters struct {
	// Language requires the provider to declare this language.
	Language string

	// Provider requires the provider id to match.
	Provider string

	// Path requires the provider to declare the file extension of this path.
	Path string
}

// Diagnostic is one non-fatal selection or provider finding.
type Diagnostic struct {
	// Provider is the provider id the diagnostic relates to, if any.
	Provider string `json:"provider,omitempty"`

	// Code is a stable machine-readable diagnostic code.
	Code string `json:"code"`

	// Message is a human-readable, redacted diagnostic text.
	Message string `json:"message"`
}

// ProviderStatus is the per-provider outcome of one facade call.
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

// Request is one facade call.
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

// Result is the aggregated outcome of one facade call.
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

// BuildSummary aggregates build, check and stats counters across providers.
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

// Options bounds one facade call. Zero values select the defaults.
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

// explicit returns a copy of o with zeroed limits so callers can tell
// configured budgets from facade defaults.
func (o Options) explicit() Options {
	if o.ProviderTimeout < 0 {
		o.ProviderTimeout = 0
	}
	if o.TotalTimeout < 0 {
		o.TotalTimeout = 0
	}
	if o.BuildTimeout < 0 {
		o.BuildTimeout = 0
	}
	return Options{
		ProviderTimeout: o.ProviderTimeout,
		TotalTimeout:    o.TotalTimeout,
		BuildTimeout:    o.BuildTimeout,
	}
}

// withDefaults returns a copy of o with zero or negative values replaced by
// the facade defaults.
func (o Options) withDefaults() Options {
	if o.MaxRecordBytes <= 0 {
		o.MaxRecordBytes = 4096
	}
	if o.MaxRecordsPerProvider <= 0 {
		o.MaxRecordsPerProvider = 200000
	}
	if o.MaxProviders <= 0 {
		o.MaxProviders = 64
	}
	if o.ProviderTimeout <= 0 {
		o.ProviderTimeout = 30 * time.Second
	}
	if o.TotalTimeout <= 0 {
		o.TotalTimeout = 60 * time.Second
	}
	return o
}

// ConflictError reports an ambiguous coverage overlap between two providers.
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

// Error implements the error interface.
func (e *ConflictError) Error() string {
	return fmt.Sprintf("index provider %q conflicts with provider %q on %s %q",
		e.ID, e.With, e.Kind, e.Key)
}

// EOF: "types.go"
