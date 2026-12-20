// File: "adapters_test.go"

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func Test_NewClientSupportedAPIs(t *testing.T) {
	for _, api := range SupportedAPIs() {
		c, err := NewClient(ProviderSpec{API: api, APIKey: "k"}, "m1")
		if err != nil || c == nil {
			t.Errorf("NewClient(%s) = %v err=%v", api, c, err)
		}
	}
	if _, err := NewClient(ProviderSpec{API: "unknown-api"}, "m1"); err == nil {
		t.Errorf("NewClient(unknown) did not fail")
	}
	if api, ok := NormalizeAPI("OpenAI-Compatible"); !ok || api != APIOpenAICompletions {
		t.Errorf("NormalizeAPI alias = %q/%v", api, ok)
	}
}

func Test_OpenAIClient_MessagesAndTools(t *testing.T) {
	var gotPath, gotAuth, gotHeader string
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotHeader = r.Header.Get("X-Test")
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-1","model":"m1",
			"choices":[{"message":{"role":"assistant","content":"hello","reasoning_content":"think","tool_calls":[{"id":"call_a","type":"function","function":{"name":"read","arguments":"{\"path\":\"x\"}"}}]},"finish_reason":"tool_calls"}],
			"usage":{"total_tokens":7}
		}`))
	}))
	defer srv.Close()
	c, err := NewClient(ProviderSpec{
		API:     APIOpenAICompletions,
		BaseURL: srv.URL + "/v1",
		APIKey:  "test-key",
		Headers: map[string]string{"X-Test": "yes"},
	}, "m1")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	resp, err := c.Messages(context.Background(), Request{
		Model:     "m1",
		MaxTokens: 100,
		System:    "sys",
		Messages:  []Message{{Role: "user", Content: "hi"}},
		Tools:     []Tool{{Name: "read", Description: "read file", InputSchema: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer test-key" || gotHeader != "yes" {
		t.Errorf("headers auth=%q test=%q", gotAuth, gotHeader)
	}
	if gotReq["model"] != "m1" || gotReq["max_tokens"] != float64(100) {
		t.Errorf("request body = %+v", gotReq)
	}
	msgs, _ := gotReq["messages"].([]any)
	if len(msgs) != 2 {
		t.Errorf("messages = %#v", msgs)
	}
	tools, _ := gotReq["tools"].([]any)
	if len(tools) != 1 {
		t.Errorf("tools = %#v", tools)
	}
	if resp.Text() != "hello" || len(resp.Content) != 3 {
		t.Errorf("response content = %+v", resp.Content)
	}
	if resp.Content[0].Type != "thinking" || resp.Content[2].Type != "tool_use" || resp.Content[2].Name != "read" {
		t.Errorf("response blocks = %+v", resp.Content)
	}
	if resp.StopReason != "tool_use" {
		t.Errorf("stop reason = %q", resp.StopReason)
	}
}

func Test_OpenAIClient_ConversationWithToolResult(t *testing.T) {
	var gotReq openAIRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	c := &OpenAIClient{BaseURL: srv.URL, Model: "m1", HTTPClient: srv.Client()}
	_, err := c.Messages(context.Background(), Request{
		Model: "m1",
		Messages: []Message{
			{Role: "user", Content: "read x"},
			{Role: "assistant", Content: []ContentBlock{{Type: "tool_use", ID: "c1", Name: "read", Input: json.RawMessage(`{"path":"x"}`)}}},
			{Role: "user", Content: []ContentBlock{{Type: "tool_result", ToolUseID: "c1", Content: "contents"}}},
		},
	})
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(gotReq.Messages) != 3 {
		t.Fatalf("wire messages = %+v", gotReq.Messages)
	}
	if gotReq.Messages[1].Role != "assistant" || len(gotReq.Messages[1].ToolCalls) != 1 {
		t.Errorf("assistant tool call message = %+v", gotReq.Messages[1])
	}
	if gotReq.Messages[2].Role != "tool" || gotReq.Messages[2].ToolCallID != "c1" || gotReq.Messages[2].Content != "contents" {
		t.Errorf("tool result message = %+v", gotReq.Messages[2])
	}
}

func Test_GoogleClient_Messages(t *testing.T) {
	var gotPath, gotKey string
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		_, _ = w.Write([]byte(`{
			"candidates":[{"content":{"role":"model","parts":[{"text":"thinking","thought":true},{"text":"hi"}]},"finishReason":"STOP"}],
			"usageMetadata":{"totalTokenCount":5}
		}`))
	}))
	defer srv.Close()
	c, err := NewClient(ProviderSpec{API: APIGoogleGenerative, BaseURL: srv.URL, APIKey: "gkey"}, "gemini-test")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	resp, err := c.Messages(context.Background(), Request{
		Model:     "gemini-test",
		MaxTokens: 50,
		System:    "sys",
		Messages:  []Message{{Role: "user", Content: "hello"}},
		Tools:     []Tool{{Name: "read", InputSchema: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if gotPath != "/v1beta/models/gemini-test:generateContent" {
		t.Errorf("path = %q", gotPath)
	}
	if gotKey != "gkey" {
		t.Errorf("key header = %q", gotKey)
	}
	if gotReq["systemInstruction"] == nil || gotReq["contents"] == nil || gotReq["tools"] == nil {
		t.Errorf("request body = %+v", gotReq)
	}
	if resp.Text() != "hi" || len(resp.Content) != 2 || resp.Content[0].Type != "thinking" {
		t.Errorf("response = %+v", resp.Content)
	}
	if _, err := (&GoogleClient{}).Messages(context.Background(), Request{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}}); !errors.Is(err, ErrMissingAPIKey) {
		t.Errorf("missing key error = %v", err)
	}
}

func Test_OllamaClient_Messages(t *testing.T) {
	var gotPath string
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		_, _ = w.Write([]byte(`{"model":"llama3","message":{"role":"assistant","content":"local hi"},"done_reason":"stop","prompt_eval_count":3,"eval_count":4}`))
	}))
	defer srv.Close()
	c, err := NewClient(ProviderSpec{API: APIOllama, BaseURL: srv.URL}, "llama3")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	resp, err := c.Messages(context.Background(), Request{
		Model:    "llama3",
		Messages: []Message{{Role: "user", Content: "hello"}},
		Tools:    []Tool{{Name: "ls", InputSchema: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if gotPath != "/api/chat" {
		t.Errorf("path = %q", gotPath)
	}
	if gotReq["stream"] != false || gotReq["model"] != "llama3" {
		t.Errorf("request = %+v", gotReq)
	}
	if resp.Text() != "local hi" || resp.StopReason != "end_turn" {
		t.Errorf("response = %+v", resp)
	}
}

func Test_Clients_HTTPErrorNoSecretLeak(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid credential"}`))
	}))
	defer srv.Close()
	c := &OpenAIClient{BaseURL: srv.URL, APIKey: "super-secret", Model: "m1", HTTPClient: srv.Client()}
	_, err := c.Messages(context.Background(), Request{Model: "m1", Messages: []Message{{Role: "user", Content: "x"}}})
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Errorf("error leaks API key: %v", err)
	}
}

// EOF: "adapters_test.go"
