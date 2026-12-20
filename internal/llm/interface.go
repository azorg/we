// File: "interface.go"

package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
)

// Default provider settings for the OpenCode Go endpoint.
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

// Message is one chat message in an Anthropic Messages request.
type Message struct {
	// Role is "user" or "assistant".
	Role string `json:"role"`

	// Content is either a string or a list of content blocks.
	Content any `json:"content"`
}

// Tool describes a tool exposed to the model (Anthropic schema).
type Tool struct {
	// Name is the tool name.
	Name string `json:"name"`

	// Description explains what the tool does.
	Description string `json:"description,omitempty"`

	// InputSchema is a JSON Schema for tool arguments.
	InputSchema map[string]any `json:"input_schema"`
}

// ContentBlock is one block in user/assistant/tool content. Image blocks
// carry base64 data and a media type (for example "image/png").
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

	// ToolUseID links a tool_result to a tool_use block.
	ToolUseID string `json:"tool_use_id,omitempty"`

	// Content is text output for tool_result blocks.
	Content string `json:"content,omitempty"`

	// IsError marks a failed tool_result.
	IsError bool `json:"is_error,omitempty"`
}

// MaxImageBytes is the maximum raw image size accepted for image attachments.
const MaxImageBytes = 5 << 20

// ImageMediaType returns the image MIME type for a supported image extension.
func ImageMediaType(path string) (string, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".gif":
		return "image/gif", true
	case ".webp":
		return "image/webp", true
	case ".bmp":
		return "image/bmp", true
	default:
		return "", false
	}
}

// ImageBlock returns an image ContentBlock with base64-encoded data.
func ImageBlock(mediaType string, data []byte) ContentBlock {
	return ContentBlock{
		Type:      "image",
		MediaType: mediaType,
		Data:      base64.StdEncoding.EncodeToString(data),
	}
}

// Request is a provider-neutral Messages request.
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

// Delta is one incremental streaming update from a provider.
type Delta struct {
	// Type is "text" or "thinking".
	Type string

	// Text is the incremental content.
	Text string
}

// DeltaHandler receives incremental streaming updates.
type DeltaHandler func(Delta)

// StreamingClient is implemented by providers that support streaming while
// returning the same finalized Response shape as Messages.
type StreamingClient interface {
	MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error)
}

// Response is a provider-neutral Messages response.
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

// Text returns all visible text blocks joined with newlines.
func (r *Response) Text() string {
	var out []string
	for _, block := range r.Content {
		if block.Type == "text" && block.Text != "" {
			out = append(out, block.Text)
		}
	}
	if len(out) == 0 {
		return ""
	}
	result := out[0]
	for _, s := range out[1:] {
		result += "\n" + s
	}
	return result
}

// Provider is the chat completion component contract.
type Provider interface {
	// Send sends one user prompt and returns the assistant response.
	Send(ctx context.Context, prompt string) (*Response, error)
}

// Compile-time check that the Anthropic-compatible client satisfies Provider.
var _ Provider = (*AnthropicClient)(nil)

// EOF: "interface.go"

// API identifiers supported by the built-in provider adapters.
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

// SupportedAPIs returns the canonical API identifiers in stable order.
func SupportedAPIs() []string {
	return []string{APIAnthropicMessages, APIOpenAICompletions, APIGoogleGenerative, APIOllama}
}

// NormalizeAPI maps an API identifier or alias to its canonical form.
func NormalizeAPI(api string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(api)) {
	case APIAnthropicMessages, "anthropic":
		return APIAnthropicMessages, true
	case APIOpenAICompletions, "openai", "openai-compatible", "openai_chat":
		return APIOpenAICompletions, true
	case APIGoogleGenerative, "google", "gemini", "gemini-generative-ai":
		return APIGoogleGenerative, true
	case APIOllama, "ollama-chat":
		return APIOllama, true
	default:
		return "", false
	}
}

// DefaultBaseURL returns the built-in API base URL for canonical api.
func DefaultBaseURL(api string) string {
	switch api {
	case APIAnthropicMessages:
		return DefaultOpenCodeGoBaseURL
	case APIOpenAICompletions:
		return "https://api.openai.com/v1"
	case APIGoogleGenerative:
		return "https://generativelanguage.googleapis.com"
	case APIOllama:
		return "http://localhost:11434"
	default:
		return ""
	}
}

// APIRequiresKey reports whether api requires a non-empty credential.
func APIRequiresKey(api string) bool {
	switch api {
	case APIAnthropicMessages, APIGoogleGenerative:
		return true
	default:
		return false
	}
}

// DefaultAPIKeyEnv returns a conventional environment variable name for api.
func DefaultAPIKeyEnv(api string) string {
	switch api {
	case APIAnthropicMessages:
		return "ANTHROPIC_API_KEY"
	case APIOpenAICompletions:
		return "OPENAI_API_KEY"
	case APIGoogleGenerative:
		return "GOOGLE_API_KEY"
	default:
		return ""
	}
}
