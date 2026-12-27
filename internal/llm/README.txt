package llm // import "github.com/azorg/we/internal/llm"

Package llm implements LLM provider clients for We Extend.

Adapters cover the Anthropic Messages API, OpenAI-compatible endpoints,
Google Generative AI and Ollama. Requests are plain JSON over HTTPS; provider
selection, base URLs, models and credentials come from configuration, flags or
environment.

The package is transport-only: it does not read configuration files, persist
sessions, or log secrets. Callers supply credentials and model selection and
should not include API keys in error messages or logs.

CONSTANTS

const (
	// AnthropicVersion is sent in the anthropic-version header.
	AnthropicVersion = "2023-06-01"

	// MaxImageBytes is the maximum raw image size accepted for image attachments.
	MaxImageBytes = 5 << 20
)
    Immutable provider protocol constants, limits and thresholds.

const (
	// DefaultMaxTokens is used when a request does not set MaxTokens.
	DefaultMaxTokens = 512

	// DefaultMaxRetries is the number of retries (total attempts = 1+this).
	DefaultMaxRetries = 2

	// DefaultRetryBaseDelay is the first retry delay (exponential backoff).
	DefaultRetryBaseDelay = 500 * time.Millisecond

	// DefaultUsageLimitWait is the fallback wait when a usage-limit error has
	// no provider reset hint.
	DefaultUsageLimitWait = 60 * time.Second

	// DefaultHTTPTimeout bounds provider HTTP calls when no client is supplied.
	DefaultHTTPTimeout = 90 * time.Second

	// DefaultHeaderMaxTimeout caps escalated streaming response-header timeouts.
	DefaultHeaderMaxTimeout = 5 * time.Minute

	// DefaultThinkingBudgetMinimal is the minimal thinking budget in tokens.
	DefaultThinkingBudgetMinimal = 1024

	// DefaultThinkingBudgetLow is the low thinking budget in tokens.
	DefaultThinkingBudgetLow = 2048

	// DefaultThinkingBudgetMedium is the medium thinking budget in tokens.
	DefaultThinkingBudgetMedium = 4096

	// DefaultThinkingBudgetHigh is the high thinking budget in tokens.
	DefaultThinkingBudgetHigh = 8192

	// DefaultThinkingBudgetXHigh is the xhigh thinking budget in tokens.
	DefaultThinkingBudgetXHigh = 16384

	// DefaultThinkingBudgetMax is the max thinking budget in tokens.
	DefaultThinkingBudgetMax = 32768
)
    Default provider and retry values used when callers leave fields zero.

const (
	// APIAnthropicMessages is the Anthropic Messages API.
	APIAnthropicMessages = "anthropic-messages"

	// APIOpenAICompletions is the OpenAI chat completions API.
	APIOpenAICompletions = "openai-completions"

	// APIGoogleGenerative is the Google Generative Language API.
	APIGoogleGenerative = "google-generative-ai"

	// APIOllama is the native Ollama chat API.
	APIOllama = "ollama"
)
    API identifiers supported by the built-in provider adapters.


VARIABLES

var ErrEmptyPrompt = errors.New("llm: empty prompt")
    ErrEmptyPrompt is returned when a prompt is empty.

var ErrEmptyResponse = errors.New("llm: empty provider response")
    ErrEmptyResponse is returned when a provider response has no usable output.

var ErrMissingAPIKey = errors.New("llm: missing API key")
    ErrMissingAPIKey is returned when no API key is supplied.

var ErrMissingModel = errors.New("llm: missing model")
    ErrMissingModel is returned when no model identifier is provided.


FUNCTIONS

func APIRequiresKey(api string) bool
    APIRequiresKey reports whether api requires a non-empty credential.

func DefaultAPIKeyEnv(api string) string
    DefaultAPIKeyEnv returns a conventional environment variable name for api.

func DefaultBaseURL(api string) string
    DefaultBaseURL returns the built-in API base URL for canonical api.

func HasResponseOutput(resp *Response) bool
    HasResponseOutput reports known response content, not usage or ambiguity.

func HasTextualToolCallMarker(text string) bool
    HasTextualToolCallMarker reports whether text contains a textual
    tool-call envelope or malformed envelope candidate that must fail loud if
    unnormalized.

func ImageMediaType(path string) (string, bool)
    ImageMediaType returns the image MIME type for a supported image extension.

func IsContextOverflow(err error) bool
    IsContextOverflow reports whether err represents a provider context window
    overflow that can be recovered by compacting history and retrying (ADR-0033:
    boundary classification stays in internal/llm, not core).

func IsTimeout(err error) bool
    IsTimeout reports whether err is a classified timeout. User context
    cancellation (context.Canceled) is not a timeout.

func IsUsageLimit(err error) bool
    IsUsageLimit reports whether err represents a provider rate, usage or quota
    limit that may clear after waiting for the provider reset window.

func NewClient(spec ProviderSpec, model string) (MessagesClient, error)
    NewClient constructs the provider client and wraps it with the bounded
    transient-retry policy (429/502/503/504 and network errors before output).

func NormalizeAPI(api string) (string, bool)
    NormalizeAPI maps an API identifier or alias to its canonical form.

func NormalizeTextualToolCalls(resp *Response) error
    NormalizeTextualToolCalls converts textual tool-call envelopes in response
    text blocks into structured tool_use blocks marked Textual. The response is
    modified only when all text blocks parse cleanly.

func NormalizeThinking(level string) string
    NormalizeThinking maps a thinking level
    (off/minimal/low/medium/high/xhigh/max) to its canonical lowercase form;
    unknown/empty returns "".

func OutputStarted(resp *Response, err error) bool
    OutputStarted reports a visible, buffered or indeterminate response barrier.
    The caller must also track every delta callback.

func ParseTextualToolCallEnvelope(text string) (prefix string, calls []TextualToolCall, detected bool, err error)
    ParseTextualToolCallEnvelope parses the textual tool-call envelope at the
    end of text. detected=false means ordinary assistant text; detected=true
    with err!=nil means a malformed or unsupported envelope.

func ProviderResumeCandidate(err error, now time.Time) (time.Time, bool)
    ProviderResumeCandidate reports explicit pre-output evidence and the latest
    provider not-before time for a strictly classified transient error.

func ProviderResumeReason(err error) string
    ProviderResumeReason returns the closed classification of a transient
    pre-output error. It returns an empty string unless the same evidence and
    classification accepted by ProviderResumeCandidate apply.

func Retryable(err error) bool
    Retryable reports whether err is a transient provider/network failure that
    may be retried before response bytes are received.

func ServerAllowsRetryNow(err error, now time.Time) bool
    ServerAllowsRetryNow reports whether the provider's not-before time, if any,
    has been reached. An unrepresentable time does not permit a retry.

func SupportedAPIs() []string
    SupportedAPIs returns the canonical API identifiers in stable order.

func TextualToolCallMarkupError(text string) error
    TextualToolCallMarkupError returns an explicit error when text still carries
    a textual tool-call envelope or malformed envelope candidate.

func ThinkingBudget(level string) int
    ThinkingBudget returns the provider thinking budget for a level (0 = off).

func UsageLimitRetryDelay(err error, now time.Time) (time.Duration, bool)
    UsageLimitRetryDelay returns how long to wait before retrying a usage-limit
    error. The bool result reports whether the provider supplied an explicit
    reset hint; callers may use DefaultUsageLimitWait when it is false.

func WithRetryCallback(ctx context.Context, fn func(RetryInfo)) context.Context
    WithRetryCallback attaches a callback invoked before each retry sleep.


TYPES

type AnthropicClient struct {
	// BaseURL is the API base URL.
	BaseURL string

	// APIKey is the provider API key (sent as x-api-key).
	APIKey string

	// Model is the default model identifier.
	Model string

	// SessionID is sent as x-opencode-session for routing.
	SessionID string

	// UserAgent is sent as User-Agent.
	UserAgent string

	// HTTPClient performs the request; nil uses a default 90s client.
	HTTPClient *http.Client

	// ConnectTimeout bounds TCP/TLS connection setup for streaming requests
	// (zero uses HTTPClient.Timeout or the default 90s budget).
	ConnectTimeout time.Duration

	// IdleTimeout bounds silence between streaming events (zero uses
	// HTTPClient.Timeout or the default 90s budget).
	IdleTimeout time.Duration

	// Headers are extra request headers (provider/model overrides).
	Headers map[string]string
}
    AnthropicClient calls an Anthropic Messages-compatible endpoint.

func (c *AnthropicClient) Messages(ctx context.Context, req Request) (*Response, error)
    Messages sends a Messages API request and decodes the response.

func (c *AnthropicClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error)
    MessagesStream sends a streaming Messages API request and invokes onDelta
    for incremental text/thinking updates, returning the finalized response.
    Servers that ignore stream:true and return JSON are decoded normally.

func (c *AnthropicClient) Send(ctx context.Context, prompt string) (*Response, error)
    Send sends one user prompt to the provider.

type ContentBlock struct {
	// Type is "text", "thinking", "tool_use", "tool_result", or "image".
	Type string `json:"type"`

	// Text is visible text for text blocks.
	Text string `json:"text,omitempty"`

	// MediaType is the image MIME type for image blocks (for example "image/png").
	MediaType string `json:"media_type,omitempty"`

	// Data is base64-encoded image data for image blocks.
	Data string `json:"data,omitempty"`

	// Thinking is reasoning text for thinking blocks.
	Thinking string `json:"thinking,omitempty"`

	// Signature preserves provider thinking signatures.
	Signature string `json:"signature,omitempty"`

	// ID is a tool_use block identifier.
	ID string `json:"id,omitempty"`

	// Name is a tool name for tool_use blocks.
	Name string `json:"name,omitempty"`

	// Input is raw JSON input for tool_use blocks.
	Input json.RawMessage `json:"input,omitempty"`

	// Textual marks a tool_use block normalized from model textual markup.
	Textual bool `json:"-"`

	// ToolUseID links a tool_result to a tool_use block.
	ToolUseID string `json:"tool_use_id,omitempty"`

	// Content is text output for tool_result blocks.
	Content string `json:"content,omitempty"`

	// IsError marks a failed tool_result.
	IsError bool `json:"is_error,omitempty"`
}
    ContentBlock is one block in user/assistant/tool content. Image blocks carry
    base64 data and a media type (for example "image/png").

func ImageBlock(mediaType string, data []byte) ContentBlock
    ImageBlock returns an image ContentBlock with base64-encoded data.

type Delta struct {
	// Type is "text" or "thinking".
	Type string

	// Text is the incremental content.
	Text string
}
    Delta is one incremental streaming update from a provider.

type DeltaHandler func(Delta)
    DeltaHandler receives incremental streaming updates.

type GoogleClient struct {
	// BaseURL is the API base (default https://generativelanguage.googleapis.com).
	BaseURL string

	// APIKey is the Google API key (sent as x-goog-api-key).
	APIKey string

	// Model is the default model identifier.
	Model string

	// UserAgent is sent as User-Agent.
	UserAgent string

	// HTTPClient performs the request; nil uses a default 90s client.
	HTTPClient *http.Client

	// ConnectTimeout bounds TCP/TLS connection setup for streaming requests
	// (zero uses HTTPClient.Timeout or the default 90s budget).
	ConnectTimeout time.Duration

	// IdleTimeout bounds silence between streaming events (zero uses
	// HTTPClient.Timeout or the default 90s budget).
	IdleTimeout time.Duration

	// Headers are extra request headers.
	Headers map[string]string
}
    GoogleClient calls the Google Generative Language generateContent API.

func (c *GoogleClient) Messages(ctx context.Context, req Request) (*Response, error)
    Messages sends a generateContent request and decodes the response.

func (c *GoogleClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error)
    MessagesStream sends a streaming generateContent request (SSE) and invokes
    onDelta for incremental text/thinking updates.

func (c *GoogleClient) Send(ctx context.Context, prompt string) (*Response, error)
    Send sends one user prompt to the provider.

type HTTPError struct {
	// StatusCode is the HTTP status code.
	StatusCode int

	// Body is a truncated, safe excerpt of the provider error body.
	Body string

	// RetryAfter is the server-requested retry delay parsed from response headers.
	RetryAfter time.Duration

	// ResetAt is the absolute reset time parsed from provider limit headers/body.
	ResetAt time.Time

	// Has unexported fields.
}
    HTTPError describes a non-2xx provider response without exposing secrets.

func (e *HTTPError) Error() string
    Error implements error.

type Message struct {
	// Role is "user" or "assistant".
	Role string `json:"role"`

	// Content is either a string or a list of content blocks.
	Content any `json:"content"`
}
    Message is one chat message in an Anthropic Messages request.

type MessagesClient interface {
	// Messages performs one Messages API request.
	Messages(ctx context.Context, req Request) (*Response, error)
}
    MessagesClient is the provider-neutral messages client contract.

type OllamaClient struct {
	// BaseURL is the API base (default http://localhost:11434).
	BaseURL string

	// APIKey is an optional bearer token for protected Ollama endpoints.
	APIKey string

	// Model is the default model identifier.
	Model string

	// UserAgent is sent as User-Agent.
	UserAgent string

	// HTTPClient performs the request; nil uses a default 90s client.
	HTTPClient *http.Client

	// ConnectTimeout bounds TCP/TLS connection setup for streaming requests
	// (zero uses HTTPClient.Timeout or the default 90s budget).
	ConnectTimeout time.Duration

	// IdleTimeout bounds silence between streaming events (zero uses
	// HTTPClient.Timeout or the default 90s budget).
	IdleTimeout time.Duration

	// Headers are extra request headers.
	Headers map[string]string
}
    OllamaClient calls the native Ollama /api/chat endpoint.

func (c *OllamaClient) Messages(ctx context.Context, req Request) (*Response, error)
    Messages sends an Ollama chat request and decodes the response.

func (c *OllamaClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error)
    MessagesStream sends a streaming Ollama /api/chat request (NDJSON) and
    invokes onDelta for incremental content/thinking updates.

func (c *OllamaClient) Send(ctx context.Context, prompt string) (*Response, error)
    Send sends one user prompt to the provider.

type OpenAIClient struct {
	// BaseURL is the API base (for example https://api.openai.com/v1).
	BaseURL string

	// APIKey is the optional provider API key (sent as Bearer token).
	APIKey string

	// Model is the default model identifier.
	Model string

	// UserAgent is sent as User-Agent.
	UserAgent string

	// HTTPClient performs the request; nil uses a default 90s client.
	HTTPClient *http.Client

	// ConnectTimeout bounds TCP/TLS connection setup for streaming requests
	// (zero uses HTTPClient.Timeout or the default 90s budget).
	ConnectTimeout time.Duration

	// IdleTimeout bounds silence between streaming events (zero uses
	// HTTPClient.Timeout or the default 90s budget).
	IdleTimeout time.Duration

	// Headers are extra request headers.
	Headers map[string]string
}
    OpenAIClient calls an OpenAI-compatible chat completions endpoint.

func (c *OpenAIClient) Messages(ctx context.Context, req Request) (*Response, error)
    Messages sends an OpenAI chat completions request and decodes the response.

func (c *OpenAIClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error)
    MessagesStream sends a streaming OpenAI chat completions request and invokes
    onDelta for incremental text/thinking updates.

func (c *OpenAIClient) Send(ctx context.Context, prompt string) (*Response, error)
    Send sends one user prompt to the provider.

type Provider interface {
	// Send sends one user prompt and returns the assistant response.
	Send(ctx context.Context, prompt string) (*Response, error)
}
    Provider is the chat completion component contract.

type ProviderCall struct {
	// OnRetryUsage accounts for a discarded response before the short retry.
	// Returning an error stops the retry without returning the response again.
	OnRetryUsage func(*Response, time.Duration) error

	// Has unexported fields.
}
    ProviderCall keeps the response-header budget of one prepared request.
    Its owner may invoke the short phase once and then make single attempts.

func NewProviderCall(client MessagesClient) *ProviderCall
    NewProviderCall prepares per-request attempt state without sending anything.

func (p *ProviderCall) Call(ctx context.Context, req Request, onDelta DeltaHandler, single bool) (*Response, error)
    Call sends a prepared request, optionally bypassing the short retry phase.

type ProviderSpec struct {
	// API is the API identifier (canonical or alias).
	API string

	// BaseURL overrides the API base URL; empty uses the API default.
	BaseURL string

	// APIKey is the provider credential (may be empty for local providers).
	APIKey string

	// Headers are extra HTTP headers sent with each request.
	Headers map[string]string

	// SessionID is the optional provider session/routing identifier.
	SessionID string

	// HTTPClient overrides the default HTTP client (tests/timeouts).
	HTTPClient *http.Client

	// Timeout overrides the default 90s HTTP timeout when HTTPClient is nil.
	// It bounds the total exchange for non-streaming requests and the
	// response-header/idle budget for streaming requests.
	Timeout time.Duration

	// ConnectTimeout bounds TCP/TLS connection setup for streaming requests
	// (zero uses Timeout or the default 90s budget).
	ConnectTimeout time.Duration

	// IdleTimeout bounds silence between streaming events (zero uses Timeout
	// or the default 90s budget).
	IdleTimeout time.Duration

	// Proxy is the effective HTTP/SOCKS5 proxy URL (http:// or socks5://) from
	// configuration; empty uses environment proxy behavior via DefaultTransport.
	Proxy string

	// TLSInsecure disables TLS certificate verification for this provider
	// client (explicit opt-in from models.yaml tls-insecure, REQ-CFG-021);
	// false keeps the default certificate verification.
	TLSInsecure bool
}
    ProviderSpec configures one provider client created by NewClient.

type Request struct {
	// Model is the provider model identifier.
	Model string `json:"model"`

	// MaxTokens limits the generated response length.
	MaxTokens int `json:"max_tokens"`

	// System is the optional system prompt.
	System string `json:"system,omitempty"`

	// Messages is the conversation transcript.
	Messages []Message `json:"messages"`

	// Tools are tool definitions exposed to the model.
	Tools []Tool `json:"tools,omitempty"`

	// Stream requests streaming responses from the provider.
	Stream bool `json:"stream,omitempty"`

	// Thinking is the normalized thinking level (off..max; provider-specific
	// payloads are built by adapters and not serialized directly).
	Thinking string `json:"-"`
}
    Request is a provider-neutral Messages request.

type Response struct {
	// ID is the provider message identifier.
	ID string `json:"id"`

	// Type is the response object type.
	Type string `json:"type"`

	// Role is the assistant role.
	Role string `json:"role"`

	// Model is the resolved model identifier.
	Model string `json:"model"`

	// Content contains text/thinking blocks returned by the model.
	Content []ContentBlock `json:"content"`

	// StopReason is the provider stop reason.
	StopReason string `json:"stop_reason,omitempty"`

	// Usage is the raw provider usage object.
	Usage map[string]any `json:"usage,omitempty"`

	// WireBytes is the raw provider response size in bytes when known.
	WireBytes int `json:"-"`
}
    Response is a provider-neutral Messages response.

func (r *Response) Text() string
    Text returns all visible text blocks joined with newlines.

type RetryClient struct {
	// Inner is the wrapped provider client.
	Inner MessagesClient

	// MaxRetries is the number of additional attempts (default 2).
	MaxRetries int

	// BaseDelay is the first backoff delay; subsequent delays double (or 3x).
	BaseDelay time.Duration

	// MaxServerDelay can lower the 30-second ceiling on server-directed
	// waits in the short phase; zero uses the ceiling.
	MaxServerDelay time.Duration

	// HeaderMaxTimeout caps escalated response-header timeouts for streaming
	// retries (zero uses DefaultHeaderMaxTimeout).
	HeaderMaxTimeout time.Duration
}
    RetryClient wraps a MessagesClient/StreamingClient with bounded retries for
    transient failures before any response bytes are emitted.

func NewRetryClient(inner MessagesClient) *RetryClient
    NewRetryClient wraps inner with the default retry policy.

func (c *RetryClient) Messages(ctx context.Context, req Request) (*Response, error)
    Messages sends req with retries for transient errors.

func (c *RetryClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error)
    MessagesStream streams req with retries only before a delta or partial
    content.

type RetryInfo struct {
	Attempt int
	Total   int
	Delay   time.Duration
}
    RetryInfo describes one scheduled retry (for UI status indicators).

type StreamingClient interface {
	MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error)
}
    StreamingClient is implemented by providers that support streaming while
    returning the same finalized Response shape as Messages.

type TextualToolCall struct {
	// Name is the requested tool name.
	Name string

	// Params holds raw string parameter values (XML-decoded for XML).
	Params map[string]string
}
    TextualToolCall is one parsed textual tool invocation.

type TextualToolCallEnvelope struct {
	// Prefix is the visible assistant text before the envelope.
	Prefix string

	// Calls contains the parsed invoke entries in order.
	Calls []TextualToolCall

	// Start and End are byte offsets of the envelope in the source text.
	Start int
	End   int
}
    TextualToolCallEnvelope is one canonical textual envelope occurrence.

type TimeoutError struct {
	// Op describes the timed-out phase (for example "stream idle").
	Op string

	// Budget is the configured timeout for the phase.
	Budget time.Duration

	// Err is the underlying timeout cause.
	Err error
}
    TimeoutError classifies a timeout of a bounded request/stream phase.

func (e *TimeoutError) Error() string
    Error implements error.

func (e *TimeoutError) Timeout() bool
    Timeout reports that the error is a timeout.

func (e *TimeoutError) Unwrap() error
    Unwrap returns the underlying cause for errors.Is/errors.As.

type Tool struct {
	// Name is the tool name.
	Name string `json:"name"`

	// Description explains what the tool does.
	Description string `json:"description,omitempty"`

	// InputSchema is a JSON Schema for tool arguments.
	InputSchema map[string]any `json:"input_schema"`
}
    Tool describes a tool exposed to the model (Anthropic schema).

