package llm // import "github.com/azorg/we/internal/llm"

Package llm implements LLM provider clients for We Extend.

The initial slice provides the OpenCode Go provider using the Anthropic
Messages-compatible endpoint at opencode.ai/inference/go/anthropic. Requests are
plain JSON over HTTPS and require both x-api-key and x-opencode-session headers.

The package is transport-only: it does not read configuration files, persist
sessions, or log secrets. Callers supply credentials and model selection and
should not include API keys in error messages or logs.

CONSTANTS

const (
	// DefaultOpenCodeGoProvider is the built-in provider identifier.
	DefaultOpenCodeGoProvider = "opencode-go"

	// DefaultOpenCodeGoBaseURL is the Anthropic-compatible OpenCode Go API base.
	DefaultOpenCodeGoBaseURL = "https://opencode.ai/inference/go/anthropic"

	// DefaultOpenCodeGoModel is the default chat model identifier.
	DefaultOpenCodeGoModel = "deepseek-v4.1-flash"

	// AnthropicVersion is sent in the anthropic-version header.
	AnthropicVersion = "2023-06-01"
)
    Default provider settings for the OpenCode Go endpoint.


VARIABLES

var ErrEmptyPrompt = errors.New("llm: empty prompt")
    ErrEmptyPrompt is returned when a prompt is empty.

var ErrMissingAPIKey = errors.New("llm: missing API key")
    ErrMissingAPIKey is returned when no API key is supplied.


TYPES

type AnthropicClient struct {
	// BaseURL is the API base (for OpenCode Go:
	// https://opencode.ai/inference/go/anthropic).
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
}
    AnthropicClient calls an Anthropic Messages-compatible endpoint.

func NewOpenCodeGo(apiKey, model string) *AnthropicClient
    NewOpenCodeGo constructs an OpenCode Go client with a random session ID.

func (c *AnthropicClient) Messages(ctx context.Context, req Request) (*Response, error)
    Messages sends a Messages API request and decodes the response.

func (c *AnthropicClient) Send(ctx context.Context, prompt string) (*Response, error)
    Send sends one user prompt to the provider.

type ContentBlock struct {
	// Type is "text", "thinking", or another provider block type.
	Type string `json:"type"`

	// Text is the visible assistant text for text blocks.
	Text string `json:"text,omitempty"`

	// Thinking is the reasoning text for thinking blocks.
	Thinking string `json:"thinking,omitempty"`
}
    ContentBlock is one block in an assistant response.

type HTTPError struct {
	// StatusCode is the HTTP status code.
	StatusCode int

	// Body is a truncated, safe excerpt of the provider error body.
	Body string
}
    HTTPError describes a non-2xx provider response without exposing secrets.

func (e *HTTPError) Error() string
    Error implements error.

type Message struct {
	// Role is "user" or "assistant".
	Role string `json:"role"`

	// Content is the text content of the message.
	Content string `json:"content"`
}
    Message is one chat message in an Anthropic Messages request.

type Provider interface {
	// Send sends one user prompt and returns the assistant response.
	Send(ctx context.Context, prompt string) (*Response, error)
}
    Provider is the chat completion component contract.

type Request struct {
	// Model is the provider model identifier.
	Model string `json:"model"`

	// MaxTokens limits the generated response length.
	MaxTokens int `json:"max_tokens"`

	// Messages is the conversation transcript.
	Messages []Message `json:"messages"`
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
}
    Response is a provider-neutral Messages response.

func (r *Response) Text() string
    Text returns all visible text blocks joined with newlines.

