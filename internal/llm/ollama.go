// File: "ollama.go"

package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/azorg/we/version"
)

// OllamaClient calls the native Ollama /api/chat endpoint.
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

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content,omitempty"`
	Images    []string         `json:"images,omitempty"`
	Thinking  string           `json:"thinking,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
}

type ollamaToolCall struct {
	Function ollamaFunctionCall `json:"function"`
}

type ollamaFunctionCall struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type ollamaTool struct {
	Type     string       `json:"type"`
	Function ollamaFnSpec `json:"function"`
}

type ollamaFnSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Tools    []ollamaTool    `json:"tools,omitempty"`
	Think    any             `json:"think,omitempty"`
}

type ollamaResponse struct {
	Model   string `json:"model"`
	Message struct {
		Role      string           `json:"role"`
		Content   string           `json:"content"`
		Thinking  string           `json:"thinking"`
		ToolCalls []ollamaToolCall `json:"tool_calls"`
	} `json:"message"`
	Done          bool   `json:"done"`
	DoneReason    string `json:"done_reason"`
	PromptEvalCnt int    `json:"prompt_eval_count"`
	EvalCount     int    `json:"eval_count"`
	Error         string `json:"error"`
}

// Send sends one user prompt to the provider.
func (c *OllamaClient) Send(ctx context.Context, prompt string) (*Response, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, ErrEmptyPrompt
	}
	return c.Messages(ctx, Request{
		Model:     c.Model,
		MaxTokens: DefaultMaxTokens,
		Messages:  []Message{{Role: "user", Content: prompt}},
	})
}

// Messages sends an Ollama chat request and decodes the response.
func (c *OllamaClient) Messages(ctx context.Context, req Request) (*Response, error) {
	model := req.Model
	if model == "" {
		model = c.Model
	}
	if model == "" {
		return nil, fmt.Errorf("llm: ollama: model is required")
	}
	wire := ollamaRequest{
		Model:    model,
		Stream:   false,
		Messages: convertOllamaMessages(req.System, req.Messages),
		Tools:    convertOllamaTools(req.Tools),
		Think:    ollamaThink(req.Thinking),
	}
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	endpoint := ollamaEndpoint(c.BaseURL)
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
	var out ollamaResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("llm: decode response: %w", err)
	}
	respOut := convertOllamaResponse(&out, model)
	respOut.WireBytes = len(raw)
	if err := NormalizeTextualToolCalls(respOut); err != nil {
		return textualToolCallErrorResponse(respOut, err)
	}
	return respOut, nil
}

func ollamaEndpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultBaseURL(APIOllama)
	}
	if strings.HasSuffix(base, "/api/chat") {
		return base
	}
	return base + "/api/chat"
}

func convertOllamaMessages(system string, messages []Message) []ollamaMessage {
	var out []ollamaMessage
	if strings.TrimSpace(system) != "" {
		out = append(out, ollamaMessage{Role: "system", Content: system})
	}
	for _, msg := range messages {
		switch content := msg.Content.(type) {
		case string:
			out = append(out, ollamaMessage{Role: msg.Role, Content: content})
		case []ContentBlock:
			var texts []string
			var images []string
			for _, b := range content {
				switch b.Type {
				case "text":
					if b.Text != "" {
						texts = append(texts, b.Text)
					}
				case "image":
					if b.Data != "" {
						images = append(images, b.Data)
					}
				case "thinking":
					if b.Thinking != "" {
						out = append(out, ollamaMessage{Role: "assistant", Thinking: b.Thinking})
					}
				case "tool_use":
					args := map[string]any{}
					if len(b.Input) > 0 {
						_ = json.Unmarshal(b.Input, &args)
					}
					out = append(out, ollamaMessage{
						Role: "assistant",
						ToolCalls: []ollamaToolCall{{
							Function: ollamaFunctionCall{Name: b.Name, Arguments: args},
						}},
					})
				case "tool_result":
					out = append(out, ollamaMessage{Role: "tool", Content: b.Content})
				}
			}
			if len(texts) > 0 || len(images) > 0 {
				out = append(out, ollamaMessage{Role: msg.Role, Content: strings.Join(texts, "\n"), Images: images})
			}
		}
	}
	return out
}

func convertOllamaTools(tools []Tool) []ollamaTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]ollamaTool, 0, len(tools))
	for _, t := range tools {
		out = append(out, ollamaTool{
			Type: "function",
			Function: ollamaFnSpec{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  normalizeToolSchema(t),
			},
		})
	}
	return out
}

func convertOllamaResponse(out *ollamaResponse, fallbackModel string) *Response {
	resp := &Response{
		Type:  "message",
		Role:  "assistant",
		Model: out.Model,
		Usage: map[string]any{
			"prompt_tokens":     out.PromptEvalCnt,
			"completion_tokens": out.EvalCount,
		},
	}
	if resp.Model == "" {
		resp.Model = fallbackModel
	}
	if out.Message.Thinking != "" {
		resp.Content = append(resp.Content, ContentBlock{Type: "thinking", Thinking: out.Message.Thinking})
	}
	if out.Message.Content != "" {
		resp.Content = append(resp.Content, ContentBlock{Type: "text", Text: out.Message.Content})
	}
	for i, call := range out.Message.ToolCalls {
		args := "{}"
		if call.Function.Arguments != nil {
			if data, err := json.Marshal(call.Function.Arguments); err == nil {
				args = string(data)
			}
		}
		resp.Content = append(resp.Content, ContentBlock{
			Type:  "tool_use",
			ID:    fmt.Sprintf("call_%d", i+1),
			Name:  call.Function.Name,
			Input: json.RawMessage(args),
		})
	}
	switch out.DoneReason {
	case "length":
		resp.StopReason = "max_tokens"
	default:
		resp.StopReason = "end_turn"
	}
	return resp
}

// MessagesStream sends a streaming Ollama /api/chat request (NDJSON) and
// invokes onDelta for incremental content/thinking updates.
func (c *OllamaClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error) {
	model := req.Model
	if model == "" {
		model = c.Model
	}
	if model == "" {
		return nil, fmt.Errorf("llm: ollama: model is required")
	}
	wire := ollamaRequest{
		Model:    model,
		Stream:   true,
		Messages: convertOllamaMessages(req.System, req.Messages),
		Tools:    convertOllamaTools(req.Tools),
		Think:    ollamaThink(req.Thinking),
	}
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ollamaEndpoint(c.BaseURL), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/x-ndjson, application/json")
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
	cr := &countingReader{r: resp.Body}
	sc := bufio.NewScanner(cr)
	sc.Buffer(make([]byte, 0, sseInitialBuffer), sseMaxBuffer)
	var text, thinking strings.Builder
	var toolCalls []ollamaToolCall
	var final ollamaResponse
	var usage map[string]any
	var sawChunk bool
	gate := newTextualToolCallStreamGate(onDelta)
	failure := func(err error, unclear bool) (*Response, error) {
		return streamFailure(&Response{Usage: usage, WireBytes: cr.n}, err, unclear || sawChunk)
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var chunk ollamaResponse
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return failure(fmt.Errorf("llm: decode stream: %w", err), true)
		}
		var frameErr error
		if chunk.Error != "" {
			frameErr = newStreamError(resp.Header, time.Now(), "", chunk.Error)
		}
		if chunk.PromptEvalCnt != 0 || chunk.EvalCount != 0 || chunk.Done {
			usage = convertOllamaResponse(&chunk, model).Usage
		}
		if frameErr != nil {
			return failure(frameErr, chunk.Message.Content != "" || chunk.Message.Thinking != "" || len(chunk.Message.ToolCalls) > 0)
		}
		sawChunk = true
		if chunk.Message.Content != "" {
			text.WriteString(chunk.Message.Content)
			if werr := gate.Write(chunk.Message.Content); werr != nil {
				return textualToolCallErrorResponse(&Response{
					Type: "message", Role: "assistant", Model: model, Usage: usage, WireBytes: cr.n,
				}, werr)
			}
		}
		if chunk.Message.Thinking != "" {
			thinking.WriteString(chunk.Message.Thinking)
			if onDelta != nil {
				onDelta(Delta{Type: "thinking", Text: chunk.Message.Thinking})
			}
		}
		if len(chunk.Message.ToolCalls) > 0 {
			toolCalls = append(toolCalls, chunk.Message.ToolCalls...)
		}
		final = chunk
	}
	if err := sc.Err(); err != nil {
		return failure(fmt.Errorf("llm: read stream: %w", err), true)
	}
	final.Message.Content = text.String()
	final.Message.Thinking = thinking.String()
	final.Message.ToolCalls = toolCalls
	out := convertOllamaResponse(&final, model)
	out.WireBytes = cr.n
	if err := gate.Flush(); err != nil {
		return textualToolCallErrorResponse(out, err)
	}
	if err := NormalizeTextualToolCalls(out); err != nil {
		return textualToolCallErrorResponse(out, err)
	}
	return out, nil
}

// EOF: "ollama.go"
