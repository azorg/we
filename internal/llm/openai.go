// File: "openai.go"

package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/azorg/we/version"
)

// OpenAIClient calls an OpenAI-compatible chat completions endpoint.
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

	// Headers are extra request headers.
	Headers map[string]string
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function openAIFunctionCall `json:"function"`
}

type openAIFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAIFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type openAIRequest struct {
	Model     string          `json:"model"`
	Messages  []openAIMessage `json:"messages"`
	Tools     []openAITool    `json:"tools,omitempty"`
	MaxTokens int             `json:"max_tokens,omitempty"`
}

type openAIResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Role             string           `json:"role"`
			Content          string           `json:"content"`
			ReasoningContent string           `json:"reasoning_content"`
			ToolCalls        []openAIToolCall `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage map[string]any `json:"usage,omitempty"`
}

// Send sends one user prompt to the provider.
func (c *OpenAIClient) Send(ctx context.Context, prompt string) (*Response, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, ErrEmptyPrompt
	}
	return c.Messages(ctx, Request{
		Model:     c.Model,
		MaxTokens: 512,
		Messages:  []Message{{Role: "user", Content: prompt}},
	})
}

// Messages sends an OpenAI chat completions request and decodes the response.
func (c *OpenAIClient) Messages(ctx context.Context, req Request) (*Response, error) {
	model := req.Model
	if model == "" {
		model = c.Model
	}
	if model == "" {
		return nil, fmt.Errorf("llm: openai: model is required")
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 512
	}
	wire := openAIRequest{
		Model:     model,
		MaxTokens: maxTokens,
		Messages:  convertOpenAIMessages(req.System, req.Messages),
		Tools:     convertOpenAITools(req.Tools),
	}
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	endpoint := openAIEndpoint(c.BaseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if c.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	applyHeaders(httpReq, c.Headers)
	ua := c.UserAgent
	if ua == "" {
		ua = "we/" + version.BuildInfo()
	}
	httpReq.Header.Set("User-Agent", ua)
	resp, err := defaultHTTPClient(c.HTTPClient).Do(httpReq)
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
	var out openAIResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("llm: decode response: %w", err)
	}
	respOut := convertOpenAIResponse(&out, model)
	respOut.WireBytes = len(raw)
	return respOut, nil
}

func openAIEndpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultBaseURL(APIOpenAICompletions)
	}
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

func convertOpenAIMessages(system string, messages []Message) []openAIMessage {
	out := make([]openAIMessage, 0, len(messages)+1)
	if strings.TrimSpace(system) != "" {
		out = append(out, openAIMessage{Role: "system", Content: system})
	}
	for _, msg := range messages {
		switch content := msg.Content.(type) {
		case string:
			out = append(out, openAIMessage{Role: msg.Role, Content: content})
		case []ContentBlock:
			convertOpenAIBlocks(msg.Role, content, &out)
		case nil:
			// skip empty
		default:
			data, err := json.Marshal(content)
			if err != nil {
				continue
			}
			out = append(out, openAIMessage{Role: msg.Role, Content: string(data)})
		}
	}
	return out
}

func convertOpenAIBlocks(role string, blocks []ContentBlock, out *[]openAIMessage) {
	if role == "assistant" {
		var texts []string
		var calls []openAIToolCall
		for _, b := range blocks {
			switch b.Type {
			case "text":
				if b.Text != "" {
					texts = append(texts, b.Text)
				}
			case "tool_use":
				args := "{}"
				if len(b.Input) > 0 {
					args = string(b.Input)
				}
				calls = append(calls, openAIToolCall{
					ID:       b.ID,
					Type:     "function",
					Function: openAIFunctionCall{Name: b.Name, Arguments: args},
				})
			}
		}
		msg := openAIMessage{Role: "assistant", ToolCalls: calls}
		if len(texts) > 0 {
			msg.Content = strings.Join(texts, "\n")
		}
		if msg.Content != nil || len(calls) > 0 {
			*out = append(*out, msg)
		}
		return
	}
	var texts []string
	for _, b := range blocks {
		switch b.Type {
		case "tool_result":
			if len(texts) > 0 {
				*out = append(*out, openAIMessage{Role: role, Content: strings.Join(texts, "\n")})
				texts = nil
			}
			*out = append(*out, openAIMessage{Role: "tool", ToolCallID: b.ToolUseID, Content: b.Content})
		case "text":
			if b.Text != "" {
				texts = append(texts, b.Text)
			}
		}
	}
	if len(texts) > 0 {
		*out = append(*out, openAIMessage{Role: role, Content: strings.Join(texts, "\n")})
	}
}

func convertOpenAITools(tools []Tool) []openAITool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]openAITool, 0, len(tools))
	for _, t := range tools {
		out = append(out, openAITool{
			Type: "function",
			Function: openAIFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	return out
}

func convertOpenAIResponse(out *openAIResponse, fallbackModel string) *Response {
	resp := &Response{
		ID:    out.ID,
		Type:  "message",
		Role:  "assistant",
		Model: out.Model,
		Usage: out.Usage,
	}
	if resp.Model == "" {
		resp.Model = fallbackModel
	}
	if len(out.Choices) == 0 {
		return resp
	}
	choice := out.Choices[0]
	if choice.Message.ReasoningContent != "" {
		resp.Content = append(resp.Content, ContentBlock{Type: "thinking", Thinking: choice.Message.ReasoningContent})
	}
	if choice.Message.Content != "" {
		resp.Content = append(resp.Content, ContentBlock{Type: "text", Text: choice.Message.Content})
	}
	for i, call := range choice.Message.ToolCalls {
		id := call.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		args := call.Function.Arguments
		if strings.TrimSpace(args) == "" {
			args = "{}"
		}
		resp.Content = append(resp.Content, ContentBlock{
			Type:  "tool_use",
			ID:    id,
			Name:  call.Function.Name,
			Input: json.RawMessage(args),
		})
	}
	resp.StopReason = mapOpenAIFinish(choice.FinishReason)
	return resp
}

func mapOpenAIFinish(reason string) string {
	switch reason {
	case "tool_calls", "function_call":
		return "tool_use"
	case "length":
		return "max_tokens"
	case "stop", "":
		return "end_turn"
	default:
		return reason
	}
}

// EOF: "openai.go"
