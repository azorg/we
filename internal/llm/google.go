// File: "google.go"

package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/azorg/we/version"
)

// GoogleClient calls the Google Generative Language generateContent API.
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

type googlePart struct {
	Text         string            `json:"text,omitempty"`
	Thought      bool              `json:"thought,omitempty"`
	FunctionCall *googleCall       `json:"functionCall,omitempty"`
	FunctionResp *googleFnResp     `json:"functionResponse,omitempty"`
	InlineData   *googleInlineData `json:"inlineData,omitempty"`
}

type googleInlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type googleCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

type googleFnResp struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response,omitempty"`
}

type googleContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []googlePart `json:"parts"`
}

type googleGenerationConfig struct {
	MaxOutputTokens int                   `json:"maxOutputTokens,omitempty"`
	ThinkingConfig  *googleThinkingConfig `json:"thinkingConfig,omitempty"`
}

type googleThinkingConfig struct {
	ThinkingBudget int `json:"thinkingBudget,omitempty"`
}

type googleFunctionDecl struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type googleTool struct {
	FunctionDeclarations []googleFunctionDecl `json:"functionDeclarations"`
}

type googleRequest struct {
	Contents          []googleContent         `json:"contents"`
	SystemInstruction *googleContent          `json:"systemInstruction,omitempty"`
	Tools             []googleTool            `json:"tools,omitempty"`
	GenerationConfig  *googleGenerationConfig `json:"generationConfig,omitempty"`
}

type googleError struct {
	Status  string `json:"status"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *googleError) asStreamError(h http.Header, received time.Time) error {
	return newStreamErrorWithCode(h, received, e.Status, strconv.Itoa(e.Code), e.Message)
}

type googleResponse struct {
	Candidates []struct {
		Content struct {
			Role  string       `json:"role"`
			Parts []googlePart `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata map[string]any `json:"usageMetadata,omitempty"`
}

type googleStreamResponse struct {
	googleResponse
	Error *googleError `json:"error"`
}

// Send sends one user prompt to the provider.
func (c *GoogleClient) Send(ctx context.Context, prompt string) (*Response, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, ErrEmptyPrompt
	}
	return c.Messages(ctx, Request{
		Model:     c.Model,
		MaxTokens: DefaultMaxTokens,
		Messages:  []Message{{Role: "user", Content: prompt}},
	})
}

// Messages sends a generateContent request and decodes the response.
func (c *GoogleClient) Messages(ctx context.Context, req Request) (*Response, error) {
	if c.APIKey == "" {
		return nil, ErrMissingAPIKey
	}
	model := req.Model
	if model == "" {
		model = c.Model
	}
	if model == "" {
		return nil, fmt.Errorf("llm: google: model is required")
	}
	wire := googleRequest{}
	if strings.TrimSpace(req.System) != "" {
		wire.SystemInstruction = &googleContent{Parts: []googlePart{{Text: req.System}}}
	}
	if req.MaxTokens > 0 {
		wire.GenerationConfig = &googleGenerationConfig{MaxOutputTokens: req.MaxTokens}
	}
	if budget := googleThinkingBudget(req.Thinking, req.MaxTokens); budget > 0 {
		if wire.GenerationConfig == nil {
			wire.GenerationConfig = &googleGenerationConfig{}
		}
		wire.GenerationConfig.ThinkingConfig = &googleThinkingConfig{ThinkingBudget: budget}
	}
	if budget := googleThinkingBudget(req.Thinking, req.MaxTokens); budget > 0 {
		if wire.GenerationConfig == nil {
			wire.GenerationConfig = &googleGenerationConfig{}
		}
		wire.GenerationConfig.ThinkingConfig = &googleThinkingConfig{ThinkingBudget: budget}
	}
	wire.Contents, wire.Tools = convertGoogleRequest(req.Messages, req.Tools)
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	endpoint := googleEndpoint(c.BaseURL, model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("x-goog-api-key", c.APIKey)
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
	var out googleResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("llm: decode response: %w", err)
	}
	respOut := convertGoogleResponse(&out, model)
	respOut.WireBytes = len(raw)
	if err := NormalizeTextualToolCalls(respOut); err != nil {
		return textualToolCallErrorResponse(respOut, err)
	}
	return respOut, nil
}

func googleEndpoint(base, model string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultBaseURL(APIGoogleGenerative)
	}
	if strings.HasSuffix(base, "/v1beta") || strings.HasSuffix(base, "/v1") {
		base += "/models/"
	} else {
		base += "/v1beta/models/"
	}
	return base + url.PathEscape(model) + ":generateContent"
}

func convertGoogleRequest(messages []Message, tools []Tool) ([]googleContent, []googleTool) {
	var out []googleContent
	toolNames := map[string]string{}
	for _, msg := range messages {
		role := msg.Role
		if role == "assistant" {
			role = "model"
		}
		content := googleContent{Role: role}
		switch blocks := msg.Content.(type) {
		case string:
			content.Parts = append(content.Parts, googlePart{Text: blocks})
		case []ContentBlock:
			for _, b := range blocks {
				switch b.Type {
				case "text":
					if b.Text != "" {
						content.Parts = append(content.Parts, googlePart{Text: b.Text})
					}
				case "image":
					if b.Data != "" {
						content.Parts = append(content.Parts, googlePart{
							InlineData: &googleInlineData{MimeType: b.MediaType, Data: b.Data},
						})
					}
				case "tool_use":
					toolNames[b.ID] = b.Name
					args := map[string]any{}
					if len(b.Input) > 0 {
						_ = json.Unmarshal(b.Input, &args)
					}
					content.Parts = append(content.Parts, googlePart{
						FunctionCall: &googleCall{Name: b.Name, Args: args},
					})
				case "tool_result":
					name := toolNames[b.ToolUseID]
					if name == "" {
						name = b.ToolUseID
					}
					content.Parts = append(content.Parts, googlePart{
						FunctionResp: &googleFnResp{
							Name:     name,
							Response: map[string]any{"output": b.Content},
						},
					})
				}
			}
		}
		if len(content.Parts) > 0 {
			out = append(out, content)
		}
	}
	var gt []googleTool
	if len(tools) > 0 {
		t := googleTool{}
		for _, tool := range tools {
			t.FunctionDeclarations = append(t.FunctionDeclarations, googleFunctionDecl{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  normalizeToolSchema(tool),
			})
		}
		gt = append(gt, t)
	}
	return out, gt
}

func convertGoogleResponse(out *googleResponse, fallbackModel string) *Response {
	resp := &Response{
		Type:  "message",
		Role:  "assistant",
		Model: fallbackModel,
		Usage: out.UsageMetadata,
	}
	if len(out.Candidates) == 0 {
		return resp
	}
	cand := out.Candidates[0]
	for i, part := range cand.Content.Parts {
		switch {
		case part.FunctionCall != nil:
			args := "{}"
			if part.FunctionCall.Args != nil {
				if data, err := json.Marshal(part.FunctionCall.Args); err == nil {
					args = string(data)
				}
			}
			id := fmt.Sprintf("call_%d", i+1)
			resp.Content = append(resp.Content, ContentBlock{
				Type:  "tool_use",
				ID:    id,
				Name:  part.FunctionCall.Name,
				Input: json.RawMessage(args),
			})
		case part.Thought:
			if part.Text != "" {
				resp.Content = append(resp.Content, ContentBlock{Type: "thinking", Thinking: part.Text})
			}
		case part.Text != "":
			resp.Content = append(resp.Content, ContentBlock{Type: "text", Text: part.Text})
		}
	}
	resp.StopReason = mapGoogleFinish(cand.FinishReason)
	return resp
}

func mapGoogleFinish(reason string) string {
	switch strings.ToUpper(reason) {
	case "STOP", "":
		return "end_turn"
	case "MAX_TOKENS":
		return "max_tokens"
	default:
		return strings.ToLower(reason)
	}
}

// MessagesStream sends a streaming generateContent request (SSE) and invokes
// onDelta for incremental text/thinking updates.
func (c *GoogleClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error) {
	if c.APIKey == "" {
		return nil, ErrMissingAPIKey
	}
	model := req.Model
	if model == "" {
		model = c.Model
	}
	if model == "" {
		return nil, fmt.Errorf("llm: google: model is required")
	}
	wire := googleRequest{}
	if strings.TrimSpace(req.System) != "" {
		wire.SystemInstruction = &googleContent{Parts: []googlePart{{Text: req.System}}}
	}
	if req.MaxTokens > 0 {
		wire.GenerationConfig = &googleGenerationConfig{MaxOutputTokens: req.MaxTokens}
	}
	if budget := googleThinkingBudget(req.Thinking, req.MaxTokens); budget > 0 {
		if wire.GenerationConfig == nil {
			wire.GenerationConfig = &googleGenerationConfig{}
		}
		wire.GenerationConfig.ThinkingConfig = &googleThinkingConfig{ThinkingBudget: budget}
	}
	if budget := googleThinkingBudget(req.Thinking, req.MaxTokens); budget > 0 {
		if wire.GenerationConfig == nil {
			wire.GenerationConfig = &googleGenerationConfig{}
		}
		wire.GenerationConfig.ThinkingConfig = &googleThinkingConfig{ThinkingBudget: budget}
	}
	wire.Contents, wire.Tools = convertGoogleRequest(req.Messages, req.Tools)
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request: %w", err)
	}
	endpoint := strings.Replace(googleEndpoint(c.BaseURL, model), ":generateContent", ":streamGenerateContent", 1) + "?alt=sse"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream, application/json")
	httpReq.Header.Set("x-goog-api-key", c.APIKey)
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
		var out googleStreamResponse
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, afterOutput(fmt.Errorf("llm: decode response: %w", err))
		}
		respOut := convertGoogleResponse(&out.googleResponse, model)
		respOut.WireBytes = len(raw)
		if out.Error != nil {
			return mixedJSONFailure(respOut, out.Error.asStreamError(resp.Header, received), len(out.Candidates) != 0, onDelta)
		}
		if err := NormalizeTextualToolCalls(respOut); err != nil {
			return textualToolCallErrorResponse(respOut, err)
		}
		return respOut, nil
	}
	var text, thinking, visible strings.Builder
	var calls []googleCall
	var usage map[string]any
	var finish string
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
		var chunk googleStreamResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			unclear = true
			return nil
		}
		if chunk.UsageMetadata != nil {
			usage = chunk.UsageMetadata
		}
		if chunk.Error != nil {
			received := time.Now()
			unclear = unclear || len(chunk.Candidates) != 0
			if len(chunk.Candidates) > 0 {
				for _, part := range chunk.Candidates[0].Content.Parts {
					if part.FunctionCall == nil && !part.Thought {
						_ = gate.Write(part.Text)
					}
				}
			}
			return chunk.Error.asStreamError(resp.Header, received)
		}
		// Parts outside the display model or an unrecognized event are not
		// evidence that the provider produced no output.
		unclear = true
		if len(chunk.Candidates) == 0 {
			return nil
		}
		cand := chunk.Candidates[0]
		if cand.FinishReason != "" {
			finish = cand.FinishReason
		}
		for _, part := range cand.Content.Parts {
			switch {
			case part.FunctionCall != nil:
				calls = append(calls, *part.FunctionCall)
			case part.Thought:
				if part.Text != "" {
					thinking.WriteString(part.Text)
					if onDelta != nil {
						onDelta(Delta{Type: "thinking", Text: part.Text})
					}
				}
			case part.Text != "":
				text.WriteString(part.Text)
				if werr := gate.Write(part.Text); werr != nil {
					gateErr = werr
					return werr
				}
			default:
				unclear = true
			}
		}
		return nil
	}
	wireBytes, err := readSSE(resp.Body, handle)
	if err != nil {
		if gateErr != nil {
			return textualToolCallErrorResponse(&Response{
				Type: "message", Role: "assistant", Model: model,
				Usage: usage, WireBytes: wireBytes,
			}, err)
		}
		var providerErr *streamError
		if errors.As(err, &providerErr) {
			_ = gate.Flush()
		}
		partial := &Response{Usage: usage, WireBytes: wireBytes}
		keepPartialText(partial, visible.String())
		return streamFailure(partial, err, unclear || text.Len() > 0 || thinking.Len() > 0 || len(calls) > 0)
	}
	out := &Response{Type: "message", Role: "assistant", Model: model, Usage: usage, WireBytes: wireBytes}
	if thinking.Len() > 0 {
		out.Content = append(out.Content, ContentBlock{Type: "thinking", Thinking: thinking.String()})
	}
	if text.Len() > 0 {
		out.Content = append(out.Content, ContentBlock{Type: "text", Text: text.String()})
	}
	for i, call := range calls {
		args := "{}"
		if call.Args != nil {
			if data, err := json.Marshal(call.Args); err == nil {
				args = string(data)
			}
		}
		out.Content = append(out.Content, ContentBlock{
			Type: "tool_use", ID: fmt.Sprintf("call_%d", i+1), Name: call.Name, Input: json.RawMessage(args),
		})
	}
	out.StopReason = mapGoogleFinish(finish)
	if err := gate.Flush(); err != nil {
		return textualToolCallErrorResponse(out, err)
	}
	if err := NormalizeTextualToolCalls(out); err != nil {
		return textualToolCallErrorResponse(out, err)
	}
	return out, nil
}

// EOF: "google.go"
