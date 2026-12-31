// File: "server.go"

// Package server exposes a Backend through a small OpenAI-compatible HTTP API
// bound to a loopback address: /v1/chat/completions (streaming and not),
// /v1/models and /healthz.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/azorg/we-minillm/backend"
)

// ModelAlias is the model identifier accepted as an alias for the served
// model; it is the id of the runtime we/minillm pseudo-model.
const ModelAlias = "minillm"

// maxRequestBytes bounds one request body.
const maxRequestBytes = 4 << 20

// maxMessageBytes bounds the concatenated conversation text sent to the model.
const maxMessageBytes = 1 << 20

// Server serves a Backend over HTTP. One generation runs at a time; other
// requests wait for the slot.
type Server struct {
	backend backend.Backend

	// sem is the single-generation slot.
	sem chan struct{}

	// mu guards closed.
	mu     sync.Mutex
	closed bool
}

// New returns a Server for b.
func New(b backend.Backend) *Server {
	return &Server{backend: b, sem: make(chan struct{}, 1)}
}

// Handler returns the HTTP handler with all routes registered.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/v1/models/", s.handleModelGet)
	mux.HandleFunc("/v1/chat/completions", s.handleChat)
	return mux
}

// Close makes the handler reject new work.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

func (s *Server) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) modelObject() map[string]any {
	return map[string]any{
		"id":             s.backend.ModelID(),
		"object":         "model",
		"created":        0,
		"owned_by":       "we-minillm",
		"context_window": s.backend.ContextWindow(),
	}
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   []any{s.modelObject()},
	})
}

func (s *Server) handleModelGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/models/")
	if id != s.backend.ModelID() && id != ModelAlias {
		writeError(w, http.StatusNotFound, "not_found", "unknown model")
		return
	}
	writeJSON(w, http.StatusOK, s.modelObject())
}

// wireMessage is one OpenAI-chat message as sent by a client.
type wireMessage struct {
	// Role is system, developer, user, assistant or tool.
	Role string `json:"role"`

	// Content is a string or an array of content parts (or null).
	Content json.RawMessage `json:"content"`
}

// contentPart is one element of an array content value.
type contentPart struct {
	// Type is "text" (other types are rejected).
	Type string `json:"type"`

	// Text is the text of a text part.
	Text string `json:"text"`
}

// stopStrings accepts either a single string or an array of strings.
type stopStrings []string

// UnmarshalJSON decodes the OpenAI stop field in both shapes.
func (s *stopStrings) UnmarshalJSON(raw []byte) error {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '"' {
		var one string
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		*s = []string{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil {
		return err
	}
	*s = many
	return nil
}

// chatRequest is the OpenAI chat completions request body.
type chatRequest struct {
	// Model is the requested model identifier.
	Model string `json:"model"`

	// Messages is the conversation in display order.
	Messages []wireMessage `json:"messages"`

	// MaxTokens is the legacy completion token limit.
	MaxTokens *int `json:"max_tokens"`

	// MaxCompletionTokens is the newer completion token limit.
	MaxCompletionTokens *int `json:"max_completion_tokens"`

	// Temperature overrides sampling temperature.
	Temperature *float64 `json:"temperature"`

	// TopP overrides top-p sampling.
	TopP *float64 `json:"top_p"`

	// TopK overrides top-k sampling.
	TopK *int `json:"top_k"`

	// Stop holds stop strings.
	Stop stopStrings `json:"stop"`

	// Stream selects SSE streaming.
	Stream bool `json:"stream"`

	// StreamOptions carries include_usage.
	StreamOptions *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
}

// decodeMessages converts wire messages into backend messages and rejects
// unsupported content shapes.
func decodeMessages(in []wireMessage) ([]backend.Message, error) {
	if len(in) == 0 {
		return nil, errors.New("messages is required")
	}
	total := 0
	out := make([]backend.Message, 0, len(in))
	for i, m := range in {
		var content string
		raw := []byte(strings.TrimSpace(string(m.Content)))
		switch {
		case len(raw) == 0 || string(raw) == "null":
		case raw[0] == '"':
			if err := json.Unmarshal(raw, &content); err != nil {
				return nil, fmt.Errorf("messages[%d].content: %w", i, err)
			}
		default:
			var parts []contentPart
			if err := json.Unmarshal(raw, &parts); err != nil {
				return nil, fmt.Errorf("messages[%d].content: %w", i, err)
			}
			var b strings.Builder
			for _, p := range parts {
				if p.Type != "text" {
					return nil, fmt.Errorf("messages[%d].content: unsupported part type %q", i, p.Type)
				}
				b.WriteString(p.Text)
			}
			content = b.String()
		}
		total += len(content)
		if total > maxMessageBytes {
			return nil, fmt.Errorf("conversation exceeds %d bytes", maxMessageBytes)
		}
		out = append(out, backend.Message{Role: m.Role, Content: content})
	}
	return out, nil
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	if s.isClosed() {
		writeError(w, http.StatusServiceUnavailable, "shutting_down", "server is closing")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "request body is too large or unreadable")
		return
	}
	var req chatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "invalid JSON request body")
		return
	}
	if req.Model != "" && req.Model != s.backend.ModelID() && req.Model != ModelAlias {
		writeError(w, http.StatusNotFound, "model_not_found", "unknown model "+req.Model)
		return
	}
	msgs, err := decodeMessages(req.Messages)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	brainReq := backend.Request{
		Model:       s.backend.ModelID(),
		Messages:    msgs,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		TopK:        req.TopK,
		Stop:        []string(req.Stop),
	}
	if req.MaxTokens != nil {
		brainReq.MaxTokens = *req.MaxTokens
	}
	if req.MaxCompletionTokens != nil {
		brainReq.MaxTokens = *req.MaxCompletionTokens
	}
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-r.Context().Done():
		return
	}
	if s.isClosed() {
		writeError(w, http.StatusServiceUnavailable, "shutting_down", "server is closing")
		return
	}
	if req.Stream {
		s.streamChat(w, r, brainReq)
		return
	}
	var pieces strings.Builder
	res, err := s.backend.Generate(r.Context(), brainReq, func(p string) error {
		pieces.WriteString(p)
		return nil
	})
	if err != nil {
		if errors.Is(err, backend.ErrContextOverflow) {
			writeErrorCode(w, http.StatusBadRequest, "invalid_request_error", "context_length_exceeded", err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "server_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      chatID(),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   s.backend.ModelID(),
		"choices": []any{map[string]any{
			"index": 0,
			"message": map[string]any{
				"role":    "assistant",
				"content": res.Text,
			},
			"finish_reason": res.FinishReason,
		}},
		"usage": map[string]any{
			"prompt_tokens":     res.PromptTokens,
			"completion_tokens": res.CompletionTokens,
			"total_tokens":      res.PromptTokens + res.CompletionTokens,
		},
	})
}

func (s *Server) streamChat(w http.ResponseWriter, r *http.Request, req backend.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "server_error", "streaming is not supported by this connection")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	id := chatID()
	created := time.Now().Unix()
	writeChunk := func(delta map[string]any, finish any, usage map[string]any) error {
		payload := map[string]any{
			"id":      id,
			"object":  "chat.completion.chunk",
			"created": created,
			"model":   s.backend.ModelID(),
			"choices": []any{map[string]any{
				"index":         0,
				"delta":         delta,
				"finish_reason": finish,
			}},
		}
		if usage != nil {
			payload["usage"] = usage
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}
	if err := writeChunk(map[string]any{"role": "assistant"}, nil, nil); err != nil {
		return
	}
	ctx := r.Context()
	writeErr := error(nil)
	res, err := s.backend.Generate(ctx, req, func(piece string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if werr := writeChunk(map[string]any{"content": piece}, nil, nil); werr != nil {
			writeErr = werr
			return werr
		}
		return nil
	})
	if err != nil && writeErr == nil {
		// The client is still connected: report the failure in-band. A
		// context overflow is a terminal client error, not a transient
		// server failure, so the client does not retry it.
		kind, code := "server_error", ""
		if errors.Is(err, backend.ErrContextOverflow) {
			kind, code = "invalid_request_error", "context_length_exceeded"
		}
		errObj := map[string]any{"type": kind, "message": err.Error()}
		if code != "" {
			errObj["code"] = code
		}
		if raw, mErr := json.Marshal(map[string]any{"error": errObj}); mErr == nil {
			writeQuiet(w, "data: "+string(raw)+"\n\n")
		}
		flusher.Flush()
		return
	}
	if writeErr != nil {
		return
	}
	if err := writeChunk(map[string]any{}, res.FinishReason, nil); err != nil {
		return
	}
	if err := writeChunk(map[string]any{}, nil, map[string]any{
		"prompt_tokens":     res.PromptTokens,
		"completion_tokens": res.CompletionTokens,
		"total_tokens":      res.PromptTokens + res.CompletionTokens,
	}); err != nil {
		return
	}
	writeQuiet(w, "data: [DONE]\n\n")
	flusher.Flush()
}

// chatID returns a random completion identifier.
func chatID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "chatcmpl-local"
	}
	return "chatcmpl-" + hex.EncodeToString(b[:])
}

func writeError(w http.ResponseWriter, status int, kind, msg string) {
	writeErrorCode(w, status, kind, "", msg)
}

func writeErrorCode(w http.ResponseWriter, status int, kind, code, msg string) {
	errObj := map[string]any{
		"type":    kind,
		"message": msg,
	}
	if code != "" {
		errObj["code"] = code
	}
	writeJSON(w, status, map[string]any{"error": errObj})
}

// writeQuiet writes a best-effort HTTP response body and discards the write
// error: headers are already sent and the client is gone or closed.
func writeQuiet(w http.ResponseWriter, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		return
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		writeQuiet(w, `{"error":{"type":"server_error","message":"encode response"}}`)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	writeQuiet(w, string(raw))
}

// EOF: "server.go"
