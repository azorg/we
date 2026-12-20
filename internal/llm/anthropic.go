// File: "anthropic.go"

package llm

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/azorg/we/version"
)

const maxErrorBody = 512

// ErrMissingAPIKey is returned when no API key is supplied.
var ErrMissingAPIKey = errors.New("llm: missing API key")

// ErrEmptyPrompt is returned when a prompt is empty.
var ErrEmptyPrompt = errors.New("llm: empty prompt")

// HTTPError describes a non-2xx provider response without exposing secrets.
type HTTPError struct {
	// StatusCode is the HTTP status code.
	StatusCode int

	// Body is a truncated, safe excerpt of the provider error body.
	Body string
}

// Error implements error.
func (e *HTTPError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("llm: provider returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("llm: provider returned HTTP %d: %s", e.StatusCode, e.Body)
}

// AnthropicClient calls an Anthropic Messages-compatible endpoint.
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

	// Headers are extra request headers (provider/model overrides).
	Headers map[string]string
}

// NewOpenCodeGo constructs an OpenCode Go client with a random session ID.
func NewOpenCodeGo(apiKey, model string) *AnthropicClient {
	if model == "" {
		model = DefaultOpenCodeGoModel
	}
	return &AnthropicClient{
		BaseURL:   DefaultOpenCodeGoBaseURL,
		APIKey:    apiKey,
		Model:     model,
		SessionID: newSessionID(),
		UserAgent: "we/" + version.BuildInfo(),
	}
}

// Send sends one user prompt to the provider.
func (c *AnthropicClient) Send(ctx context.Context, prompt string) (*Response, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, ErrEmptyPrompt
	}
	model := c.Model
	if model == "" {
		model = DefaultOpenCodeGoModel
	}
	return c.Messages(ctx, Request{
		Model:     model,
		MaxTokens: 512,
		Messages:  []Message{{Role: "user", Content: prompt}},
	})
}

// Messages sends a Messages API request and decodes the response.
func (c *AnthropicClient) Messages(ctx context.Context, req Request) (*Response, error) {
	if c.APIKey == "" {
		return nil, ErrMissingAPIKey
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultOpenCodeGoBaseURL
	}
	if req.Model == "" {
		req.Model = DefaultOpenCodeGoModel
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 512
	}
	wire := struct {
		Model     string         `json:"model"`
		MaxTokens int            `json:"max_tokens"`
		System    string         `json:"system,omitempty"`
		Messages  []Message      `json:"messages"`
		Tools     []Tool         `json:"tools,omitempty"`
		Stream    bool           `json:"stream,omitempty"`
		Thinking  map[string]any `json:"thinking,omitempty"`
	}{
		Model: req.Model, MaxTokens: req.MaxTokens, System: req.System,
		Messages: convertAnthropicMessages(req.Messages), Tools: req.Tools, Stream: req.Stream,
		Thinking: anthropicThinking(req.Thinking, req.MaxTokens),
	}
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("x-api-key", c.APIKey)
	httpReq.Header.Set("anthropic-version", AnthropicVersion)
	if c.SessionID != "" {
		httpReq.Header.Set("x-opencode-session", c.SessionID)
	}
	for k, v := range c.Headers {
		if strings.TrimSpace(k) != "" {
			httpReq.Header.Set(k, v)
		}
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "we/" + version.BuildInfo()
	}
	httpReq.Header.Set("User-Agent", ua)

	client := defaultHTTPClient(c.HTTPClient)
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("llm: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("llm: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: truncateBody(raw)}
	}
	var out Response
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("llm: decode response: %w", err)
	}
	out.WireBytes = len(raw)
	return &out, nil
}

// convertAnthropicMessages converts provider-neutral image blocks into the
// Anthropic Messages base64 source shape.
func convertAnthropicMessages(messages []Message) []Message {
	out := make([]Message, len(messages))
	for i, msg := range messages {
		out[i] = msg
		blocks, ok := msg.Content.([]ContentBlock)
		if !ok {
			continue
		}
		wire := make([]any, 0, len(blocks))
		for _, b := range blocks {
			if b.Type == "image" {
				wire = append(wire, map[string]any{
					"type": "image",
					"source": map[string]any{
						"type":       "base64",
						"media_type": b.MediaType,
						"data":       b.Data,
					},
				})
				continue
			}
			wire = append(wire, b)
		}
		out[i].Content = wire
	}
	return out
}

// newSessionID returns a random 128-bit hex session identifier.
func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "we-session"
	}
	return hex.EncodeToString(b[:])
}

// truncateBody returns a short printable error excerpt.
func truncateBody(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > maxErrorBody {
		s = s[:maxErrorBody]
	}
	return s
}

// MessagesStream sends a streaming Messages API request and invokes onDelta
// for incremental text/thinking updates, returning the finalized response.
// Servers that ignore stream:true and return JSON are decoded normally.
func (c *AnthropicClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error) {
	if c.APIKey == "" {
		return nil, ErrMissingAPIKey
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultOpenCodeGoBaseURL
	}
	if req.Model == "" {
		req.Model = DefaultOpenCodeGoModel
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 512
	}
	req.Stream = true
	reqWire := struct {
		Model     string         `json:"model"`
		MaxTokens int            `json:"max_tokens"`
		System    string         `json:"system,omitempty"`
		Messages  []Message      `json:"messages"`
		Tools     []Tool         `json:"tools,omitempty"`
		Stream    bool           `json:"stream,omitempty"`
		Thinking  map[string]any `json:"thinking,omitempty"`
	}{
		Model: req.Model, MaxTokens: req.MaxTokens, System: req.System,
		Messages: convertAnthropicMessages(req.Messages), Tools: req.Tools, Stream: true,
		Thinking: anthropicThinking(req.Thinking, req.MaxTokens),
	}
	body, err := json.Marshal(reqWire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream, application/json")
	httpReq.Header.Set("x-api-key", c.APIKey)
	httpReq.Header.Set("anthropic-version", AnthropicVersion)
	if c.SessionID != "" {
		httpReq.Header.Set("x-opencode-session", c.SessionID)
	}
	for k, v := range c.Headers {
		if strings.TrimSpace(k) != "" {
			httpReq.Header.Set(k, v)
		}
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "we/" + version.BuildInfo()
	}
	httpReq.Header.Set("User-Agent", ua)
	client := defaultHTTPClient(c.HTTPClient)
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("llm: request failed: %w", err)
	}
	defer resp.Body.Close()
	if !isEventStream(resp.Header.Get("Content-Type")) {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return nil, fmt.Errorf("llm: read response: %w", err)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, &HTTPError{StatusCode: resp.StatusCode, Body: truncateBody(raw)}
		}
		var out Response
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("llm: decode response: %w", err)
		}
		out.WireBytes = len(raw)
		return &out, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: truncateBody(raw)}
	}
	type blockState struct {
		kind      string
		text      strings.Builder
		thinking  strings.Builder
		id        string
		name      string
		inputJSON strings.Builder
	}
	out := &Response{Type: "message", Role: "assistant", Model: req.Model, Usage: map[string]any{}}
	blocks := map[int]*blockState{}
	var order []int
	var errorMessage string
	handle := func(_ string, data string) error {
		data = strings.TrimSpace(data)
		if data == "" {
			return nil
		}
		var env struct {
			Type    string `json:"type"`
			Index   int    `json:"index"`
			Message struct {
				ID    string         `json:"id"`
				Model string         `json:"model"`
				Usage map[string]any `json:"usage"`
			} `json:"message"`
			ContentBlock struct {
				Type     string `json:"type"`
				ID       string `json:"id"`
				Name     string `json:"name"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"content_block"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				Thinking    string `json:"thinking"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			Usage map[string]any `json:"usage"`
			Error struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &env); err != nil {
			return nil
		}
		switch env.Type {
		case "message_start":
			if env.Message.ID != "" {
				out.ID = env.Message.ID
			}
			if env.Message.Model != "" {
				out.Model = env.Message.Model
			}
			for k, v := range env.Message.Usage {
				out.Usage[k] = v
			}
		case "content_block_start":
			bs := &blockState{kind: env.ContentBlock.Type, id: env.ContentBlock.ID, name: env.ContentBlock.Name}
			bs.text.WriteString(env.ContentBlock.Text)
			bs.thinking.WriteString(env.ContentBlock.Thinking)
			blocks[env.Index] = bs
			order = append(order, env.Index)
		case "content_block_delta":
			bs := blocks[env.Index]
			if bs == nil {
				bs = &blockState{kind: "text"}
				blocks[env.Index] = bs
				order = append(order, env.Index)
			}
			switch env.Delta.Type {
			case "text_delta":
				bs.text.WriteString(env.Delta.Text)
				if onDelta != nil && env.Delta.Text != "" {
					onDelta(Delta{Type: "text", Text: env.Delta.Text})
				}
			case "thinking_delta":
				bs.thinking.WriteString(env.Delta.Thinking)
				if onDelta != nil && env.Delta.Thinking != "" {
					onDelta(Delta{Type: "thinking", Text: env.Delta.Thinking})
				}
			case "input_json_delta":
				bs.inputJSON.WriteString(env.Delta.PartialJSON)
			}
		case "content_block_stop":
			// finalized after stream end
		case "message_delta":
			if env.Delta.StopReason != "" {
				out.StopReason = env.Delta.StopReason
			}
			for k, v := range env.Usage {
				out.Usage[k] = v
			}
		case "error":
			errorMessage = env.Error.Message
			if errorMessage == "" {
				errorMessage = "stream error"
			}
		}
		return nil
	}
	wire, err := readSSE(resp.Body, handle)
	out.WireBytes = wire
	if err != nil {
		return nil, err
	}
	if errorMessage != "" {
		return nil, fmt.Errorf("llm: stream error: %s", errorMessage)
	}
	for _, idx := range order {
		bs := blocks[idx]
		switch bs.kind {
		case "text":
			if bs.text.Len() > 0 {
				out.Content = append(out.Content, ContentBlock{Type: "text", Text: bs.text.String()})
			}
		case "thinking":
			if bs.thinking.Len() > 0 {
				out.Content = append(out.Content, ContentBlock{Type: "thinking", Thinking: bs.thinking.String()})
			}
		case "tool_use":
			args := strings.TrimSpace(bs.inputJSON.String())
			if args == "" {
				args = "{}"
			}
			out.Content = append(out.Content, ContentBlock{
				Type: "tool_use", ID: bs.id, Name: bs.name, Input: json.RawMessage(args),
			})
		}
	}
	return out, nil
}

// EOF: "anthropic.go"
