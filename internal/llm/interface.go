// File: "interface.go"

package llm

import "context"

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

	// Content is the text content of the message.
	Content string `json:"content"`
}

// ContentBlock is one block in an assistant response.
type ContentBlock struct {
	// Type is "text", "thinking", or another provider block type.
	Type string `json:"type"`

	// Text is the visible assistant text for text blocks.
	Text string `json:"text,omitempty"`

	// Thinking is the reasoning text for thinking blocks.
	Thinking string `json:"thinking,omitempty"`
}

// Request is a provider-neutral Messages request.
type Request struct {
	// Model is the provider model identifier.
	Model string `json:"model"`

	// MaxTokens limits the generated response length.
	MaxTokens int `json:"max_tokens"`

	// Messages is the conversation transcript.
	Messages []Message `json:"messages"`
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
