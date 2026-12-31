// File: "server_test.go"

package server

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azorg/we-minillm/backend"
)

// fakeBackend is a scripted backend.Backend for handler tests.
type fakeBackend struct {
	mu            sync.Mutex
	modelID       string
	contextWindow int
	result        backend.Result
	err           error
	pieces        []string
	requests      []backend.Request
}

// newFakeBackend returns a fake backend that answers "hello world".
func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		modelID:       "qwen3-0.6b",
		contextWindow: 4096,
		result: backend.Result{
			Text:             "hello world",
			PromptTokens:     5,
			CompletionTokens: 2,
			FinishReason:     "stop",
		},
		pieces: []string{"hello ", "world"},
	}
}

func (f *fakeBackend) ModelID() string { return f.modelID }

func (f *fakeBackend) ContextWindow() int { return f.contextWindow }

func (f *fakeBackend) Close() error { return nil }

func (f *fakeBackend) Generate(_ context.Context, req backend.Request, emit func(piece string) error) (backend.Result, error) {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	result := f.result
	err := f.err
	pieces := append([]string(nil), f.pieces...)
	f.mu.Unlock()
	for _, piece := range pieces {
		if emit != nil {
			if emitErr := emit(piece); emitErr != nil {
				return result, emitErr
			}
		}
	}
	return result, err
}

func (f *fakeBackend) lastRequest() backend.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		return backend.Request{}
	}
	return f.requests[len(f.requests)-1]
}

// requestCount reports how many Generate calls reached the backend.
func (f *fakeBackend) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// newTestServer returns a server and its fake backend.
func newTestServer() (*Server, *fakeBackend) {
	fb := newFakeBackend()
	return New(fb), fb
}

// doRequest sends one request through the handler and returns the recorder.
func doRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// apiErrorBody is the error envelope returned by writeError.
type apiErrorBody struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// decodeAPIError decodes an error envelope from a response recorder.
func decodeAPIError(t *testing.T, rec *httptest.ResponseRecorder) apiErrorBody {
	t.Helper()
	var out apiErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return out
}

// ssePayloads extracts the data payloads from an SSE response body.
func ssePayloads(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		out = append(out, strings.TrimPrefix(line, "data: "))
	}
	return out
}

// sseChunk is one decoded chat.completion.chunk payload.
type sseChunk struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Model   string `json:"model"`
	Created int64  `json:"created"`
	Choices []struct {
		Index        int            `json:"index"`
		Delta        map[string]any `json:"delta"`
		FinishReason *string        `json:"finish_reason"`
	} `json:"choices"`
	Usage map[string]any `json:"usage"`
}

// decodeSSEChunks parses every non-[DONE] SSE payload into sseChunk.
func decodeSSEChunks(t *testing.T, body string) ([]sseChunk, []string) {
	t.Helper()
	payloads := ssePayloads(body)
	if len(payloads) == 0 {
		t.Fatalf("no SSE payloads in %q", body)
	}
	out := make([]sseChunk, 0, len(payloads))
	for _, p := range payloads {
		if p == "[DONE]" {
			continue
		}
		var chunk sseChunk
		if err := json.Unmarshal([]byte(p), &chunk); err != nil {
			t.Fatalf("decode SSE payload %q: %v", p, err)
		}
		out = append(out, chunk)
	}
	return out, payloads
}

// TestHealthz covers the GET health probe and the method guard.
func TestHealthz(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	h := s.Handler()

	rec := doRequest(t, h, http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health body: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("health status = %q, want ok", body["status"])
	}
	if fb.requestCount() != 0 {
		t.Errorf("health probe reached backend %d times", fb.requestCount())
	}

	rec = doRequest(t, h, http.MethodPost, "/healthz", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz status = %d, want 405", rec.Code)
	}
	if got := decodeAPIError(t, rec); got.Error.Type != "method_not_allowed" {
		t.Errorf("POST /healthz error type = %q, want method_not_allowed", got.Error.Type)
	}
}

// TestModelsList covers GET /v1/models and its method guard.
func TestModelsList(t *testing.T) {
	s, _ := newTestServer()
	defer s.Close()
	h := s.Handler()

	rec := doRequest(t, h, http.MethodGet, "/v1/models", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/models status = %d, want 200", rec.Code)
	}
	var body struct {
		Object string `json:"object"`
		Data   []struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			Created int64  `json:"created"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode models body: %v", err)
	}
	if body.Object != "list" {
		t.Errorf("object = %q, want list", body.Object)
	}
	if len(body.Data) != 1 {
		t.Fatalf("data length = %d, want 1", len(body.Data))
	}
	model := body.Data[0]
	if model.ID != "qwen3-0.6b" || model.Object != "model" || model.OwnedBy != "we-minillm" {
		t.Errorf("model object = %+v, want id=qwen3-0.6b object=model owned_by=we-minillm", model)
	}

	rec = doRequest(t, h, http.MethodPost, "/v1/models", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /v1/models status = %d, want 405", rec.Code)
	}
}

// TestModelGet covers known and unknown model lookups.
func TestModelGet(t *testing.T) {
	s, _ := newTestServer()
	defer s.Close()
	h := s.Handler()

	rec := doRequest(t, h, http.MethodGet, "/v1/models/qwen3-0.6b", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET known model status = %d, want 200", rec.Code)
	}
	var model struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		OwnedBy string `json:"owned_by"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &model); err != nil {
		t.Fatalf("decode model body: %v", err)
	}
	if model.ID != "qwen3-0.6b" || model.Object != "model" || model.OwnedBy != "we-minillm" {
		t.Errorf("model = %+v, want the served model", model)
	}

	rec = doRequest(t, h, http.MethodGet, "/v1/models/unknown-model", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET unknown model status = %d, want 404", rec.Code)
	}
	if got := decodeAPIError(t, rec); got.Error.Type != "not_found" {
		t.Errorf("GET unknown model error type = %q, want not_found", got.Error.Type)
	}

	rec = doRequest(t, h, http.MethodPost, "/v1/models/qwen3-0.6b", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST model status = %d, want 405", rec.Code)
	}
}

// TestChatParse checks that request fields reach the backend unchanged.
func TestChatParse(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	body := `{
		"model": "qwen3-0.6b",
		"messages": [
			{"role": "system", "content": "be brief"},
			{"role": "user", "content": "hi"}
		],
		"max_tokens": 64,
		"temperature": 0.5,
		"top_p": 0.9,
		"top_k": 40,
		"stop": ["END", "STOP"],
		"stream": false
	}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	req := fb.lastRequest()
	if req.Model != "qwen3-0.6b" {
		t.Errorf("backend request Model = %q, want qwen3-0.6b", req.Model)
	}
	wantMsgs := []backend.Message{
		{Role: "system", Content: "be brief"},
		{Role: "user", Content: "hi"},
	}
	if !reflect.DeepEqual(req.Messages, wantMsgs) {
		t.Errorf("backend messages = %+v, want %+v", req.Messages, wantMsgs)
	}
	if req.MaxTokens != 64 {
		t.Errorf("MaxTokens = %d, want 64", req.MaxTokens)
	}
	if req.Temperature == nil || *req.Temperature != 0.5 {
		t.Errorf("Temperature = %v, want 0.5", req.Temperature)
	}
	if req.TopP == nil || *req.TopP != 0.9 {
		t.Errorf("TopP = %v, want 0.9", req.TopP)
	}
	if req.TopK == nil || *req.TopK != 40 {
		t.Errorf("TopK = %v, want 40", req.TopK)
	}
	if !reflect.DeepEqual(req.Stop, []string{"END", "STOP"}) {
		t.Errorf("Stop = %q, want [END STOP]", req.Stop)
	}

	var resp struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		Model   string `json:"model"`
		Choices []struct {
			Index   int `json:"index"`
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !strings.HasPrefix(resp.ID, "chatcmpl-") {
		t.Errorf("id = %q, want chatcmpl- prefix", resp.ID)
	}
	if resp.Object != "chat.completion" || resp.Model != "qwen3-0.6b" {
		t.Errorf("object/model = %q/%q, want chat.completion/qwen3-0.6b", resp.Object, resp.Model)
	}
	if resp.Created <= 0 {
		t.Errorf("created = %d, want positive unix time", resp.Created)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("choices length = %d, want 1", len(resp.Choices))
	}
	choice := resp.Choices[0]
	if choice.Index != 0 || choice.Message.Role != "assistant" || choice.Message.Content != "hello world" {
		t.Errorf("choice = %+v, want assistant hello world", choice)
	}
	if choice.FinishReason != "stop" {
		t.Errorf("finish_reason = %q, want stop", choice.FinishReason)
	}
	if resp.Usage.PromptTokens != 5 || resp.Usage.CompletionTokens != 2 || resp.Usage.TotalTokens != 7 {
		t.Errorf("usage = %+v, want prompt 5 completion 2 total 7", resp.Usage)
	}
}

// TestChatSingleStopString checks the string form of the stop field.
func TestChatSingleStopString(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}],"stop":"END"}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := fb.lastRequest().Stop; !reflect.DeepEqual(got, []string{"END"}) {
		t.Errorf("Stop = %q, want [END]", got)
	}
}

// TestChatMaxCompletionTokensOverridesMaxTokens checks the newer limit wins.
func TestChatMaxCompletionTokensOverridesMaxTokens(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}],"max_tokens":10,"max_completion_tokens":20}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := fb.lastRequest().MaxTokens; got != 20 {
		t.Errorf("MaxTokens = %d, want 20", got)
	}
}

// TestChatFinishReasonLength checks that a length finish reason is reported.
func TestChatFinishReasonLength(t *testing.T) {
	s, fb := newTestServer()
	fb.result.FinishReason = "length"
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}]}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Choices) != 1 || resp.Choices[0].FinishReason != "length" {
		t.Errorf("choices = %+v, want finish_reason length", resp.Choices)
	}
}

// TestChatContentParts checks text content parts, plain and null content.
func TestChatContentParts(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	body := `{"messages":[
		{"role":"user","content":[{"type":"text","text":"hi "},{"type":"text","text":"there"}]},
		{"role":"assistant","content":"plain"},
		{"role":"user","content":null}
	]}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	want := []backend.Message{
		{Role: "user", Content: "hi there"},
		{Role: "assistant", Content: "plain"},
		{Role: "user", Content: ""},
	}
	if got := fb.lastRequest().Messages; !reflect.DeepEqual(got, want) {
		t.Errorf("messages = %+v, want %+v", got, want)
	}
}

// TestChatStream covers SSE role, content, finish, usage chunks and [DONE].
func TestChatStream(t *testing.T) {
	s, fb := newTestServer()
	fb.pieces = []string{"he", "llo"}
	fb.result = backend.Result{Text: "hello", PromptTokens: 3, CompletionTokens: 2, FinishReason: "stop"}
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}],"stream":true,"stream_options":{"include_usage":true}}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	chunks, payloads := decodeSSEChunks(t, rec.Body.String())
	if payloads[len(payloads)-1] != "[DONE]" {
		t.Fatalf("last SSE payload = %q, want [DONE]", payloads[len(payloads)-1])
	}
	if len(chunks) != 5 {
		t.Fatalf("chunk count = %d, want 5 (role, 2 content, finish, usage)", len(chunks))
	}
	if chunks[0].Choices[0].Delta["role"] != "assistant" || chunks[0].Choices[0].FinishReason != nil {
		t.Errorf("first chunk = %+v, want role assistant and no finish_reason", chunks[0])
	}
	if chunks[1].Choices[0].Delta["content"] != "he" || chunks[2].Choices[0].Delta["content"] != "llo" {
		t.Errorf("content deltas = %v, %v, want he, llo", chunks[1].Choices[0].Delta, chunks[2].Choices[0].Delta)
	}
	if chunks[3].Choices[0].FinishReason == nil || *chunks[3].Choices[0].FinishReason != "stop" {
		t.Errorf("finish chunk = %+v, want finish_reason stop", chunks[3])
	}
	if len(chunks[3].Choices[0].Delta) != 0 {
		t.Errorf("finish delta = %+v, want empty", chunks[3].Choices[0].Delta)
	}
	usage := chunks[4].Usage
	if usage == nil {
		t.Fatalf("usage chunk missing usage: %+v", chunks[4])
	}
	if usage["prompt_tokens"] != float64(3) || usage["completion_tokens"] != float64(2) || usage["total_tokens"] != float64(5) {
		t.Errorf("usage = %+v, want 3/2/5", usage)
	}
	if chunks[4].Choices[0].FinishReason != nil {
		t.Errorf("usage chunk finish_reason = %v, want nil", chunks[4].Choices[0].FinishReason)
	}
	for i, chunk := range chunks {
		if chunk.Object != "chat.completion.chunk" {
			t.Errorf("chunk %d object = %q, want chat.completion.chunk", i, chunk.Object)
		}
		if chunk.Model != "qwen3-0.6b" {
			t.Errorf("chunk %d model = %q, want qwen3-0.6b", i, chunk.Model)
		}
		if !strings.HasPrefix(chunk.ID, "chatcmpl-") {
			t.Errorf("chunk %d id = %q, want chatcmpl- prefix", i, chunk.ID)
		}
		if chunk.ID != chunks[0].ID {
			t.Errorf("chunk %d id = %q, want shared id %q", i, chunk.ID, chunks[0].ID)
		}
	}
}

// TestChatStreamLength checks the length finish reason in streaming mode.
func TestChatStreamLength(t *testing.T) {
	s, fb := newTestServer()
	fb.pieces = []string{"par"}
	fb.result = backend.Result{Text: "par", PromptTokens: 2, CompletionTokens: 1, FinishReason: "length"}
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}],"stream":true}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	chunks, payloads := decodeSSEChunks(t, rec.Body.String())
	if payloads[len(payloads)-1] != "[DONE]" {
		t.Fatalf("last SSE payload = %q, want [DONE]", payloads[len(payloads)-1])
	}
	finish := chunks[len(chunks)-2].Choices[0].FinishReason
	if finish == nil || *finish != "length" {
		t.Errorf("finish_reason = %v, want length", finish)
	}
}

// TestChatStreamBackendError checks the in-band error chunk and absent [DONE].
func TestChatStreamBackendError(t *testing.T) {
	s, fb := newTestServer()
	fb.pieces = []string{"par"}
	fb.err = errors.New("generation failed")
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}],"stream":true}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 with in-band error", rec.Code)
	}
	payloads := ssePayloads(rec.Body.String())
	if len(payloads) != 3 {
		t.Fatalf("payload count = %d (%q), want role, content, error", len(payloads), payloads)
	}
	if !strings.Contains(payloads[1], `"content":"par"`) {
		t.Errorf("second payload = %q, want content chunk", payloads[1])
	}
	if payloads[len(payloads)-1] == "[DONE]" {
		t.Fatalf("stream ended with [DONE] despite backend error")
	}
	var errPayload apiErrorBody
	if err := json.Unmarshal([]byte(payloads[len(payloads)-1]), &errPayload); err != nil {
		t.Fatalf("decode in-band error %q: %v", payloads[len(payloads)-1], err)
	}
	if errPayload.Error.Type != "server_error" || !strings.Contains(errPayload.Error.Message, "generation failed") {
		t.Errorf("in-band error = %+v, want server_error generation failed", errPayload.Error)
	}
}

// TestChatErrors covers method, JSON, model, message and size failures.
func TestChatErrors(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		body       string
		wantStatus int
		wantType   string
		wantMsg    string
	}{
		{
			name:       "wrong method",
			method:     http.MethodGet,
			body:       "",
			wantStatus: http.StatusMethodNotAllowed,
			wantType:   "method_not_allowed",
			wantMsg:    "POST required",
		},
		{
			name:       "bad json",
			method:     http.MethodPost,
			body:       `{"messages":`,
			wantStatus: http.StatusBadRequest,
			wantType:   "invalid_request_error",
			wantMsg:    "invalid JSON",
		},
		{
			name:       "empty messages",
			method:     http.MethodPost,
			body:       `{"messages":[]}`,
			wantStatus: http.StatusBadRequest,
			wantType:   "invalid_request_error",
			wantMsg:    "messages is required",
		},
		{
			name:       "unknown model",
			method:     http.MethodPost,
			body:       `{"model":"other-model","messages":[{"role":"user","content":"hi"}]}`,
			wantStatus: http.StatusNotFound,
			wantType:   "model_not_found",
			wantMsg:    "unknown model other-model",
		},
		{
			name:       "unsupported part type",
			method:     http.MethodPost,
			body:       `{"messages":[{"role":"user","content":[{"type":"image_url","text":"x"}]}]}`,
			wantStatus: http.StatusBadRequest,
			wantType:   "invalid_request_error",
			wantMsg:    "unsupported part type",
		},
		{
			name:       "numeric content",
			method:     http.MethodPost,
			body:       `{"messages":[{"role":"user","content":123}]}`,
			wantStatus: http.StatusBadRequest,
			wantType:   "invalid_request_error",
			wantMsg:    "messages[0].content",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, fb := newTestServer()
			defer s.Close()
			rec := doRequest(t, s.Handler(), tc.method, "/v1/chat/completions", tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			got := decodeAPIError(t, rec)
			if got.Error.Type != tc.wantType {
				t.Errorf("error type = %q, want %q", got.Error.Type, tc.wantType)
			}
			if !strings.Contains(got.Error.Message, tc.wantMsg) {
				t.Errorf("error message = %q, want substring %q", got.Error.Message, tc.wantMsg)
			}
			if fb.requestCount() != 0 {
				t.Errorf("backend called %d times on rejected request", fb.requestCount())
			}
		})
	}
}

// TestChatOversizedBody checks the 4 MiB request body limit.
func TestChatOversizedBody(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"` + strings.Repeat("a", maxRequestBytes+16) + `"}]}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	got := decodeAPIError(t, rec)
	if got.Error.Type != "invalid_request_error" || !strings.Contains(got.Error.Message, "too large") {
		t.Errorf("error = %+v, want invalid_request_error about size", got.Error)
	}
	if fb.requestCount() != 0 {
		t.Errorf("backend called %d times on oversized body", fb.requestCount())
	}
}

// TestChatMessagesTooLarge checks the conversation text size limit.
func TestChatMessagesTooLarge(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"` + strings.Repeat("a", maxMessageBytes+1) + `"}]}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %s)", rec.Code, rec.Body.String())
	}
	got := decodeAPIError(t, rec)
	if !strings.Contains(got.Error.Message, "conversation exceeds") {
		t.Errorf("error message = %q, want conversation exceeds", got.Error.Message)
	}
	if fb.requestCount() != 0 {
		t.Errorf("backend called %d times on oversized conversation", fb.requestCount())
	}
}

// TestChatBackendError checks the 500 response for a backend failure.
func TestChatBackendError(t *testing.T) {
	s, fb := newTestServer()
	fb.pieces = nil
	fb.err = errors.New("boom")
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}]}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 (body %s)", rec.Code, rec.Body.String())
	}
	got := decodeAPIError(t, rec)
	if got.Error.Type != "server_error" || !strings.Contains(got.Error.Message, "boom") {
		t.Errorf("error = %+v, want server_error boom", got.Error)
	}
}

// TestChatClosedServer checks that a closed server rejects new work.
func TestChatClosedServer(t *testing.T) {
	s, fb := newTestServer()
	s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}]}`
	rec := doRequest(t, s.Handler(), http.MethodPost, "/v1/chat/completions", body)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	got := decodeAPIError(t, rec)
	if got.Error.Type != "shutting_down" {
		t.Errorf("error type = %q, want shutting_down", got.Error.Type)
	}
	if fb.requestCount() != 0 {
		t.Errorf("backend called %d times on closed server", fb.requestCount())
	}
}

// noFlushWriter is a ResponseWriter without http.Flusher to exercise the
// streaming capability check.
type noFlushWriter struct {
	header http.Header
	status int
	buf    bytes.Buffer
}

func (w *noFlushWriter) Header() http.Header {
	if w.header == nil {
		w.header = http.Header{}
	}
	return w.header
}

func (w *noFlushWriter) Write(p []byte) (int, error) {
	return w.buf.Write(p)
}

func (w *noFlushWriter) WriteHeader(status int) {
	w.status = status
}

// TestChatStreamRequiresFlusher checks the error for a non-flushing writer.
func TestChatStreamRequiresFlusher(t *testing.T) {
	s, _ := newTestServer()
	defer s.Close()
	body := `{"messages":[{"role":"user","content":"hi"}],"stream":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := &noFlushWriter{}
	s.Handler().ServeHTTP(w, req)
	if w.status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.status)
	}
	var got apiErrorBody
	if err := json.Unmarshal(w.buf.Bytes(), &got); err != nil {
		t.Fatalf("decode error body %q: %v", w.buf.String(), err)
	}
	if got.Error.Type != "server_error" || !strings.Contains(got.Error.Message, "streaming is not supported") {
		t.Errorf("error = %+v, want streaming not supported", got.Error)
	}
}

// TestServerOverHTTP exercises the handler through a real loopback listener.
func TestServerOverHTTP(t *testing.T) {
	s, _ := newTestServer()
	defer s.Close()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET healthz: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Post(ts.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatalf("POST chat: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat status = %d, want 200", resp.StatusCode)
	}
}

// TestChatID checks the shape and uniqueness of generated identifiers.
func TestChatID(t *testing.T) {
	first := chatID()
	second := chatID()
	if !strings.HasPrefix(first, "chatcmpl-") {
		t.Fatalf("chatID() = %q, want chatcmpl- prefix", first)
	}
	suffix := strings.TrimPrefix(first, "chatcmpl-")
	if len(suffix) != 16 {
		t.Errorf("id suffix length = %d, want 16", len(suffix))
	}
	if _, err := hex.DecodeString(suffix); err != nil {
		t.Errorf("id suffix %q is not hex: %v", suffix, err)
	}
	if first == second {
		t.Errorf("two chatID calls returned the same id %q", first)
	}
}

// TestStopStringsUnmarshal checks both JSON shapes of the stop field.
func TestStopStringsUnmarshal(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    []string
		wantErr bool
	}{
		{name: "single string", raw: `"END"`, want: []string{"END"}},
		{name: "array", raw: `["A","B"]`, want: []string{"A", "B"}},
		{name: "null", raw: `null`, want: nil},
		{name: "empty array", raw: `[]`, want: []string{}},
		{name: "trimmed whitespace", raw: "  \n\"END\"  ", want: []string{"END"}},
		{name: "invalid array", raw: `[1]`, wantErr: true},
		{name: "invalid object", raw: `{"a":"b"}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got stopStrings
			err := got.UnmarshalJSON([]byte(tc.raw))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("UnmarshalJSON(%q) = %q, want error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("UnmarshalJSON(%q) error: %v", tc.raw, err)
			}
			if !reflect.DeepEqual([]string(got), tc.want) {
				t.Errorf("UnmarshalJSON(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
	var empty stopStrings
	if err := empty.UnmarshalJSON(nil); err != nil || len(empty) != 0 {
		t.Errorf("UnmarshalJSON(nil) = %q, %v, want empty and nil error", empty, err)
	}
}

// TestDecodeMessages checks decoding of every supported content shape.
func TestDecodeMessages(t *testing.T) {
	if _, err := decodeMessages(nil); err == nil || !strings.Contains(err.Error(), "messages is required") {
		t.Errorf("decodeMessages(nil) error = %v, want messages is required", err)
	}
	got, err := decodeMessages([]wireMessage{
		{Role: "system", Content: json.RawMessage(`"sys"`)},
		{Role: "user", Content: json.RawMessage(`"usr"`)},
		{Role: "assistant", Content: json.RawMessage(`null`)},
		{Role: "user", Content: nil},
		{Role: "user", Content: json.RawMessage(`[{"type":"text","text":"a"},{"type":"text","text":"b"}]`)},
	})
	if err != nil {
		t.Fatalf("decodeMessages returned error: %v", err)
	}
	want := []backend.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "usr"},
		{Role: "assistant", Content: ""},
		{Role: "user", Content: ""},
		{Role: "user", Content: "ab"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decodeMessages = %+v, want %+v", got, want)
	}

	badCases := []struct {
		name    string
		msgs    []wireMessage
		wantMsg string
	}{
		{
			name:    "non-text part",
			msgs:    []wireMessage{{Role: "user", Content: json.RawMessage(`[{"type":"image"}]`)}},
			wantMsg: "unsupported part type",
		},
		{
			name:    "broken array",
			msgs:    []wireMessage{{Role: "user", Content: json.RawMessage(`[`)}},
			wantMsg: "messages[0].content",
		},
		{
			name:    "number content",
			msgs:    []wireMessage{{Role: "user", Content: json.RawMessage(`123`)}},
			wantMsg: "messages[0].content",
		},
		{
			name:    "oversized",
			msgs:    []wireMessage{{Role: "user", Content: json.RawMessage(`"` + strings.Repeat("a", maxMessageBytes+1) + `"`)}},
			wantMsg: "conversation exceeds",
		},
		{
			name: "total overflow across messages",
			msgs: []wireMessage{
				{Role: "user", Content: json.RawMessage(`"` + strings.Repeat("a", maxMessageBytes/2+1) + `"`)},
				{Role: "user", Content: json.RawMessage(`"` + strings.Repeat("b", maxMessageBytes/2+1) + `"`)},
			},
			wantMsg: "conversation exceeds",
		},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeMessages(tc.msgs)
			if err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("decodeMessages error = %v, want substring %q", err, tc.wantMsg)
			}
		})
	}
}

// TestWriteErrorAndJSON checks the response helpers.
func TestWriteErrorAndJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusTeapot, "teapot", "short and stout")
	if rec.Code != http.StatusTeapot {
		t.Errorf("status = %d, want 418", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	got := decodeAPIError(t, rec)
	if got.Error.Type != "teapot" || got.Error.Message != "short and stout" {
		t.Errorf("error = %+v, want teapot short and stout", got.Error)
	}

	rec = httptest.NewRecorder()
	writeJSON(rec, http.StatusCreated, map[string]string{"a": "b"})
	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201", rec.Code)
	}
	if rec.Body.String() != `{"a":"b"}` {
		t.Errorf("body = %q, want {\"a\":\"b\"}", rec.Body.String())
	}
}

// TestModelAliasMinillm checks that the model id "minillm" is accepted as an
// alias for the served model in /v1/models/{id} and /v1/chat/completions.
func TestModelAliasMinillm(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	h := s.Handler()

	rec := doRequest(t, h, http.MethodGet, "/v1/models/minillm", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/models/minillm status = %d, want 200", rec.Code)
	}
	var model struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		OwnedBy string `json:"owned_by"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &model); err != nil {
		t.Fatalf("decode model body: %v", err)
	}
	if model.ID != "qwen3-0.6b" || model.Object != "model" || model.OwnedBy != "we-minillm" {
		t.Errorf("model = %+v, want the served model", model)
	}

	rec = doRequest(t, h, http.MethodPost, "/v1/chat/completions", `{"model":"minillm","messages":[{"role":"user","content":"hi"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("chat with alias status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(fb.requests) != 1 {
		t.Fatalf("backend requests = %d, want 1", len(fb.requests))
	}
	if fb.requests[0].Model != "qwen3-0.6b" {
		t.Errorf("backend model = %q, want the served model id", fb.requests[0].Model)
	}

	// Other unknown model ids are still rejected.
	rec = doRequest(t, h, http.MethodPost, "/v1/chat/completions", `{"model":"other","messages":[{"role":"user","content":"hi"}]}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("chat with unknown model status = %d, want 404", rec.Code)
	}
}

// TestModelsAdvertiseContextWindow checks the non-standard context_window
// field that lets we/minillm discovery learn the serving context.
func TestModelsAdvertiseContextWindow(t *testing.T) {
	s, _ := newTestServer()
	defer s.Close()
	rec := doRequest(t, s.Handler(), http.MethodGet, "/v1/models", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/models status = %d, want 200", rec.Code)
	}
	var body struct {
		Data []struct {
			ContextWindow int `json:"context_window"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode models body: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ContextWindow != 4096 {
		t.Errorf("context_window = %+v, want 4096", body.Data)
	}
}

// TestContextOverflowIsClientError checks that a backend context overflow is
// reported as HTTP 400 with the context_length_exceeded code (not a
// retryable 500) in both non-stream and stream modes.
func TestContextOverflowIsClientError(t *testing.T) {
	s, fb := newTestServer()
	defer s.Close()
	fb.err = errors.Join(backend.ErrContextOverflow, errors.New("prompt is 20 tokens, context limit is 8"))
	h := s.Handler()

	rec := doRequest(t, h, http.MethodPost, "/v1/chat/completions", `{"messages":[{"role":"user","content":"hi"}]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-stream overflow status = %d, want 400", rec.Code)
	}
	var apiErr struct {
		Error struct {
			Type    string `json:"type"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &apiErr); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if apiErr.Error.Type != "invalid_request_error" || apiErr.Error.Code != "context_length_exceeded" {
		t.Errorf("error = %+v, want invalid_request_error/context_length_exceeded", apiErr.Error)
	}

	rec = doRequest(t, h, http.MethodPost, "/v1/chat/completions", `{"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("stream overflow status = %d, want 200 (stream started)", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "context_length_exceeded") || !strings.Contains(body, "invalid_request_error") {
		t.Errorf("stream body = %q, want terminal context_length_exceeded error chunk", body)
	}
}

// blockingBackend is a Backend whose Generate signals entry, blocks until the
// test releases it or the request context ends, and tracks concurrent calls.
type blockingBackend struct {
	mu        sync.Mutex
	entered   chan struct{}
	release   chan struct{}
	failFirst bool
	active    int
	maxActive int
	starts    int
}

// newBlockingBackend returns a blockingBackend with fresh channels.
func newBlockingBackend() *blockingBackend {
	return &blockingBackend{
		entered: make(chan struct{}, 8),
		release: make(chan struct{}),
	}
}

func (b *blockingBackend) ModelID() string { return "qwen3-0.6b" }

func (b *blockingBackend) ContextWindow() int { return 4096 }

func (b *blockingBackend) Close() error { return nil }

func (b *blockingBackend) Generate(ctx context.Context, _ backend.Request, emit func(string) error) (backend.Result, error) {
	b.mu.Lock()
	b.active++
	b.starts++
	if b.active > b.maxActive {
		b.maxActive = b.active
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.active--
		b.mu.Unlock()
	}()
	b.entered <- struct{}{}
	select {
	case <-b.release:
	case <-ctx.Done():
		return backend.Result{}, ctx.Err()
	}
	b.mu.Lock()
	fail := b.failFirst
	if fail {
		b.failFirst = false
	}
	b.mu.Unlock()
	if fail {
		return backend.Result{}, errors.New("boom")
	}
	if emit != nil {
		if err := emit("hello world"); err != nil {
			return backend.Result{}, err
		}
	}
	return backend.Result{
		Text:             "hello world",
		PromptTokens:     5,
		CompletionTokens: 2,
		FinishReason:     "stop",
	}, nil
}

// stats returns the active, peak and total Generate call counts.
func (b *blockingBackend) stats() (active, maxActive, starts int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.active, b.maxActive, b.starts
}

// TestSingleSlotSerializesRequests checks AC-MINILLM-04 / REQ-MINILLM-037:
// parallel requests are serialized through the single slot and both succeed.
func TestSingleSlotSerializesRequests(t *testing.T) {
	b := newBlockingBackend()
	s := New(b)
	defer s.Close()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	const body = `{"messages":[{"role":"user","content":"hi"}]}`
	type result struct {
		status int
		text   string
		err    error
	}
	client := ts.Client()
	post := func() chan result {
		out := make(chan result, 1)
		go func() {
			resp, err := client.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
			if err != nil {
				out <- result{err: err}
				return
			}
			defer func() { _ = resp.Body.Close() }()
			raw, rerr := io.ReadAll(resp.Body)
			if rerr != nil {
				out <- result{err: rerr}
				return
			}
			var parsed struct {
				Choices []struct {
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if jerr := json.Unmarshal(raw, &parsed); jerr != nil {
				out <- result{err: jerr}
				return
			}
			text := ""
			if len(parsed.Choices) > 0 {
				text = parsed.Choices[0].Message.Content
			}
			out <- result{status: resp.StatusCode, text: text}
		}()
		return out
	}

	first := post()
	select {
	case <-b.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first request never entered Generate")
	}
	second := post()
	// The second request must not enter Generate while the first holds the
	// slot; a missing semaphore signals entered within this bounded wait.
	select {
	case <-b.entered:
		t.Fatal("second request entered Generate while the first held the slot")
	case <-time.After(250 * time.Millisecond):
	}
	if _, maxActive, starts := b.stats(); maxActive != 1 || starts != 1 {
		t.Fatalf("while first held slot: maxActive=%d starts=%d, want 1/1", maxActive, starts)
	}
	close(b.release)
	for i, ch := range []chan result{first, second} {
		select {
		case res := <-ch:
			if res.err != nil {
				t.Fatalf("request %d: %v", i+1, res.err)
			}
			if res.status != http.StatusOK || res.text != "hello world" {
				t.Errorf("request %d = %d/%q, want 200/hello world", i+1, res.status, res.text)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("request %d did not complete", i+1)
		}
	}
	active, maxActive, starts := b.stats()
	if active != 0 || maxActive != 1 || starts != 2 {
		t.Errorf("stats active=%d maxActive=%d starts=%d, want 0/1/2", active, maxActive, starts)
	}
}

// TestSlotReleasedAfterBackendError checks REQ-MINILLM-037: a backend error
// releases the slot so the next request is served.
func TestSlotReleasedAfterBackendError(t *testing.T) {
	b := newBlockingBackend()
	b.failFirst = true
	s := New(b)
	defer s.Close()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	client := ts.Client()
	const body = `{"messages":[{"role":"user","content":"hi"}]}`

	firstStatus := make(chan int, 1)
	go func() {
		resp, err := client.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
		if err != nil {
			firstStatus <- 0
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		firstStatus <- resp.StatusCode
	}()
	select {
	case <-b.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first request never entered Generate")
	}
	close(b.release)
	select {
	case st := <-firstStatus:
		if st != http.StatusInternalServerError {
			t.Fatalf("first status = %d, want 500", st)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first request did not finish")
	}

	resp, err := client.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second status = %d, want 200", resp.StatusCode)
	}
	active, maxActive, starts := b.stats()
	if active != 0 || maxActive != 1 || starts != 2 {
		t.Errorf("stats active=%d maxActive=%d starts=%d, want 0/1/2", active, maxActive, starts)
	}
}

// TestSlotReleasedAfterRequestCanceled checks REQ-MINILLM-037: canceling the
// request that holds the slot releases it for the next request.
func TestSlotReleasedAfterRequestCanceled(t *testing.T) {
	b := newBlockingBackend()
	s := New(b)
	defer s.Close()
	h := s.Handler()
	const body = `{"messages":[{"role":"user","content":"hi"}]}`

	ctx, cancel := context.WithCancel(context.Background())
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body)).WithContext(ctx)
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(rec, req)
		close(done)
	}()
	select {
	case <-b.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first request never entered Generate")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("canceled first request did not finish")
	}
	close(b.release)

	rec2 := httptest.NewRecorder()
	done2 := make(chan struct{})
	go func() {
		h.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body)))
		close(done2)
	}()
	select {
	case <-done2:
	case <-time.After(5 * time.Second):
		t.Fatal("second request did not finish after slot release")
	}
	if rec2.Code != http.StatusOK {
		t.Fatalf("second status = %d, want 200 (body %s)", rec2.Code, rec2.Body.String())
	}
	active, maxActive, starts := b.stats()
	if active != 0 || maxActive != 1 || starts != 2 {
		t.Errorf("stats active=%d maxActive=%d starts=%d, want 0/1/2", active, maxActive, starts)
	}
}

// TestWaitingRequestCanceled checks REQ-MINILLM-037: a request waiting for the
// slot ends on context cancellation without calling Generate.
func TestWaitingRequestCanceled(t *testing.T) {
	b := newBlockingBackend()
	s := New(b)
	defer s.Close()
	h := s.Handler()
	const body = `{"messages":[{"role":"user","content":"hi"}]}`

	rec1 := httptest.NewRecorder()
	done1 := make(chan struct{})
	go func() {
		h.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body)))
		close(done1)
	}()
	select {
	case <-b.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first request never entered Generate")
	}

	ctx, cancel := context.WithCancel(context.Background())
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body)).WithContext(ctx)
	done2 := make(chan struct{})
	go func() {
		h.ServeHTTP(rec2, req2)
		close(done2)
	}()
	cancel()
	select {
	case <-done2:
	case <-time.After(5 * time.Second):
		t.Fatal("canceled waiting request did not return")
	}
	if _, _, starts := b.stats(); starts != 1 {
		t.Errorf("Generate started %d times, want 1 (canceled waiting request must not generate)", starts)
	}

	close(b.release)
	select {
	case <-done1:
	case <-time.After(5 * time.Second):
		t.Fatal("first request did not finish")
	}
	if rec1.Code != http.StatusOK {
		t.Errorf("first status = %d, want 200", rec1.Code)
	}
}

// EOF: "server_test.go"
