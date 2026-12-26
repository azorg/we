// File: "openai.go"

package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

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

	// ConnectTimeout bounds TCP/TLS connection setup for streaming requests
	// (zero uses HTTPClient.Timeout or the default 90s budget).
	ConnectTimeout time.Duration

	// IdleTimeout bounds silence between streaming events (zero uses
	// HTTPClient.Timeout or the default 90s budget).
	IdleTimeout time.Duration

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

type openAIContentPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *openAIImageURL `json:"image_url,omitempty"`
}

type openAIImageURL struct {
	URL string `json:"url"`
}

type openAIRequest struct {
	Model     string          `json:"model"`
	Messages  []openAIMessage `json:"messages"`
	Tools     []openAITool    `json:"tools,omitempty"`
	MaxTokens int             `json:"max_tokens,omitempty"`
	Stream    bool            `json:"stream,omitempty"`

	// StreamOptions asks OpenAI-compatible servers to include a usage chunk
	// in streamed responses; vLLM omits usage unless include_usage is set.
	StreamOptions *openAIStreamOptions `json:"stream_options,omitempty"`

	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

// openAIStreamOptions controls optional streaming behavior of the provider.
type openAIStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAIError struct {
	Type    string          `json:"type"`
	Code    json.RawMessage `json:"code"`
	Message string          `json:"message"`
}

func providerErrorCode(raw json.RawMessage) string {
	var code string
	if err := json.Unmarshal(raw, &code); err != nil {
		// Some providers send numeric instead of string codes.
		return string(raw)
	}
	return code
}

func (e *openAIError) asStreamError(h http.Header, received time.Time) error {
	return newStreamErrorWithCode(h, received, e.Type, providerErrorCode(e.Code), e.Message)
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

type openAIJSONResponse struct {
	openAIResponse
	Error *openAIError `json:"error"`
}

// Send sends one user prompt to the provider.
func (c *OpenAIClient) Send(ctx context.Context, prompt string) (*Response, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, ErrEmptyPrompt
	}
	return c.Messages(ctx, Request{
		Model:     c.Model,
		MaxTokens: DefaultMaxTokens,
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
		maxTokens = DefaultMaxTokens
	}
	wire := openAIRequest{
		Model:           model,
		MaxTokens:       maxTokens,
		Messages:        convertOpenAIMessages(req.System, req.Messages),
		Tools:           convertOpenAITools(req.Tools),
		ReasoningEffort: openAIReasoningEffort(req.Thinking),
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
		return nil, beforeOutput(fmt.Errorf("llm: request failed: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < httpStatusMin || resp.StatusCode >= httpStatusMax {
		return readHTTPError(resp)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return nil, afterOutput(fmt.Errorf("llm: read response: %w", err))
	}
	var out openAIResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("llm: decode response: %w", err)
	}
	respOut := convertOpenAIResponse(&out, model)
	respOut.WireBytes = len(raw)
	if err := NormalizeTextualToolCalls(respOut); err != nil {
		return textualToolCallErrorResponse(respOut, err)
	}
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
	var parts []openAIContentPart
	hasImage := false
	flush := func() {
		if len(parts) == 0 {
			return
		}
		var content any
		if hasImage {
			content = parts
		} else {
			var texts []string
			for _, p := range parts {
				if p.Text != "" {
					texts = append(texts, p.Text)
				}
			}
			content = strings.Join(texts, "\n")
		}
		*out = append(*out, openAIMessage{Role: role, Content: content})
		parts = nil
		hasImage = false
	}
	for _, b := range blocks {
		switch b.Type {
		case "tool_result":
			flush()
			*out = append(*out, openAIMessage{Role: "tool", ToolCallID: b.ToolUseID, Content: b.Content})
		case "text":
			if b.Text != "" {
				parts = append(parts, openAIContentPart{Type: "text", Text: b.Text})
			}
		case "image":
			if b.Data != "" {
				parts = append(parts, openAIContentPart{
					Type:     "image_url",
					ImageURL: &openAIImageURL{URL: "data:" + b.MediaType + ";base64," + b.Data},
				})
				hasImage = true
			}
		}
	}
	flush()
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
				Parameters:  normalizeToolSchema(t),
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

// MessagesStream sends a streaming OpenAI chat completions request and
// invokes onDelta for incremental text/thinking updates.
func (c *OpenAIClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error) {
	model := req.Model
	if model == "" {
		model = c.Model
	}
	if model == "" {
		return nil, fmt.Errorf("llm: openai: model is required")
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = DefaultMaxTokens
	}
	wire := openAIRequest{
		Model:           model,
		MaxTokens:       maxTokens,
		Messages:        convertOpenAIMessages(req.System, req.Messages),
		Tools:           convertOpenAITools(req.Tools),
		Stream:          true,
		StreamOptions:   &openAIStreamOptions{IncludeUsage: true},
		ReasoningEffort: openAIReasoningEffort(req.Thinking),
	}
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, openAIEndpoint(c.BaseURL), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream, application/json")
	if c.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	applyHeaders(httpReq, c.Headers)
	ua := c.UserAgent
	if ua == "" {
		ua = "we/" + version.BuildInfo()
	}
	httpReq.Header.Set("User-Agent", ua)
	resp, err := doStreamRequest(ctx, defaultHTTPClient(c.HTTPClient), httpReq, c.ConnectTimeout, c.IdleTimeout)
	if err != nil {
		return nil, beforeOutput(fmt.Errorf("llm: request failed: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < httpStatusMin || resp.StatusCode >= httpStatusMax {
		return readHTTPError(resp)
	}
	if !isEventStream(resp.Header.Get("Content-Type")) {
		received := time.Now()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
		if err != nil {
			return nil, afterOutput(fmt.Errorf("llm: read response: %w", err))
		}
		if len(raw) > maxResponseBody {
			return nil, afterOutput(fmt.Errorf("llm: response body exceeds %d bytes", maxResponseBody))
		}
		var out openAIJSONResponse
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, afterOutput(fmt.Errorf("llm: decode response: %w", err))
		}
		respOut := convertOpenAIResponse(&out.openAIResponse, model)
		respOut.WireBytes = len(raw)
		if out.Error != nil {
			return mixedJSONFailure(respOut, out.Error.asStreamError(resp.Header, received), len(out.Choices) != 0, onDelta)
		}
		if err := NormalizeTextualToolCalls(respOut); err != nil {
			return textualToolCallErrorResponse(respOut, err)
		}
		return respOut, nil
	}
	type callState struct {
		id   string
		name string
		args strings.Builder
	}
	out := &Response{Type: "message", Role: "assistant", Model: model, Usage: map[string]any{}}
	calls := map[int]*callState{}
	var callOrder []int
	var text, reasoning, visible strings.Builder
	var finishReason string
	gate := newTextualToolCallStreamGate(func(d Delta) {
		visible.WriteString(d.Text)
		if onDelta != nil {
			onDelta(d)
		}
	})
	var gateErr error
	var unclear bool
	handle := func(_ string, data string) error {
		data = strings.TrimSpace(data)
		if data == "" || data == "[DONE]" {
			return nil
		}
		var chunk struct {
			ID      string `json:"id"`
			Model   string `json:"model"`
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage map[string]any `json:"usage"`
			Error *openAIError   `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			unclear = true
			return nil
		}
		if chunk.ID != "" {
			out.ID = chunk.ID
		}
		if chunk.Model != "" {
			out.Model = chunk.Model
		}
		for k, v := range chunk.Usage {
			out.Usage[k] = v
		}
		if chunk.Error != nil {
			received := time.Now()
			unclear = unclear || len(chunk.Choices) != 0
			if len(chunk.Choices) > 0 {
				// Keep text in the selected delta, not structured calls in the failed chunk.
				_ = gate.Write(chunk.Choices[0].Delta.Content)
			}
			return chunk.Error.asStreamError(resp.Header, received)
		}
		if len(chunk.Choices) == 0 {
			// Do not claim absence of output for an unrecognized JSON event.
			unclear = unclear || chunk.ID == "" && chunk.Model == "" && chunk.Usage == nil
			return nil
		}
		// Unselected choices and fields outside our display model can contain output.
		unclear = true
		ch := chunk.Choices[0]
		if ch.Delta.Content != "" {
			text.WriteString(ch.Delta.Content)
			if werr := gate.Write(ch.Delta.Content); werr != nil {
				gateErr = werr
				return werr
			}
		}
		if ch.Delta.ReasoningContent != "" {
			reasoning.WriteString(ch.Delta.ReasoningContent)
			if onDelta != nil {
				onDelta(Delta{Type: "thinking", Text: ch.Delta.ReasoningContent})
			}
		}
		for _, tc := range ch.Delta.ToolCalls {
			cs := calls[tc.Index]
			if cs == nil {
				cs = &callState{}
				calls[tc.Index] = cs
				callOrder = append(callOrder, tc.Index)
			}
			if tc.ID != "" {
				cs.id = tc.ID
			}
			if tc.Function.Name != "" {
				cs.name += tc.Function.Name
			}
			cs.args.WriteString(tc.Function.Arguments)
		}
		if ch.FinishReason != "" {
			finishReason = ch.FinishReason
		}
		return nil
	}
	wireBytes, err := readSSE(resp.Body, handle)
	out.WireBytes = wireBytes
	if err != nil {
		if gateErr != nil {
			return textualToolCallErrorResponse(out, err)
		}
		var providerErr *streamError
		if errors.As(err, &providerErr) {
			_ = gate.Flush()
		}
		keepPartialText(out, visible.String())
		return streamFailure(out, err, unclear || text.Len() > 0 || reasoning.Len() > 0 || len(calls) > 0)
	}
	if reasoning.Len() > 0 {
		out.Content = append(out.Content, ContentBlock{Type: "thinking", Thinking: reasoning.String()})
	}
	if text.Len() > 0 {
		out.Content = append(out.Content, ContentBlock{Type: "text", Text: text.String()})
	}
	for i, idx := range callOrder {
		cs := calls[idx]
		id := cs.id
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		args := strings.TrimSpace(cs.args.String())
		if args == "" {
			args = "{}"
		}
		out.Content = append(out.Content, ContentBlock{Type: "tool_use", ID: id, Name: cs.name, Input: json.RawMessage(args)})
	}
	out.StopReason = mapOpenAIFinish(finishReason)
	if err := gate.Flush(); err != nil {
		return textualToolCallErrorResponse(out, err)
	}
	if err := NormalizeTextualToolCalls(out); err != nil {
		return textualToolCallErrorResponse(out, err)
	}
	return out, nil
}

// EOF: "openai.go"
