// File: "anthropic_test.go"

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

func TestAnthropic_Send_Success(t *testing.T) {
	var gotPath, gotAPIKey, gotVersion, gotSession, gotUA string
	var gotReq Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		gotSession = r.Header.Get("x-opencode-session")
		gotUA = r.Header.Get("User-Agent")
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"test-model","content":[{"type":"thinking","thinking":"thinking..."},{"type":"text","text":"Привет!"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()

	c := &AnthropicClient{
		BaseURL:    srv.URL,
		APIKey:     "test-key",
		Model:      "test-model",
		SessionID:  "sess-1",
		HTTPClient: srv.Client(),
	}
	resp, err := c.Send(context.Background(), "привет")
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", gotPath)
	}
	if gotAPIKey != "test-key" || gotVersion != AnthropicVersion || gotSession != "sess-1" {
		t.Errorf("headers: key=%q version=%q session=%q", gotAPIKey, gotVersion, gotSession)
	}
	if gotUA == "" {
		t.Errorf("User-Agent is empty")
	}
	if gotReq.Model != "test-model" || gotReq.MaxTokens != 512 {
		t.Errorf("request model/max_tokens = %q/%d", gotReq.Model, gotReq.MaxTokens)
	}
	if len(gotReq.Messages) != 1 || gotReq.Messages[0].Content != "привет" {
		t.Errorf("request messages = %+v", gotReq.Messages)
	}
	if got := resp.Text(); got != "Привет!" {
		t.Errorf("Text() = %q, want Привет!", got)
	}
}

func TestAnthropic_Send_Errors(t *testing.T) {
	if _, err := (&AnthropicClient{APIKey: "", Model: "m"}).Send(context.Background(), "привет"); !errors.Is(err, ErrMissingAPIKey) {
		t.Errorf("missing key error = %v, want ErrMissingAPIKey", err)
	}
	if _, err := (&AnthropicClient{APIKey: "k"}).Send(context.Background(), "  "); !errors.Is(err, ErrEmptyPrompt) {
		t.Errorf("empty prompt error = %v, want ErrEmptyPrompt", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"auth","message":"invalid credential"}}`))
	}))
	defer srv.Close()
	_, err := (&AnthropicClient{BaseURL: srv.URL, APIKey: "super-secret-key", Model: "test-model", HTTPClient: srv.Client()}).Send(context.Background(), "привет")
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("HTTP error = %v, want HTTP 401", err)
	}
	if strings.Contains(err.Error(), "super-secret-key") {
		t.Errorf("error leaks API key: %v", err)
	}
}

func TestAnthropic_MissingModelAndDefaults(t *testing.T) {
	if _, err := (&AnthropicClient{APIKey: "k"}).Send(context.Background(), "hi"); !errors.Is(err, ErrMissingModel) {
		t.Errorf("missing model error = %v, want ErrMissingModel", err)
	}
	if _, err := (&AnthropicClient{APIKey: "k"}).Messages(context.Background(), Request{}); !errors.Is(err, ErrMissingModel) {
		t.Errorf("missing request model error = %v, want ErrMissingModel", err)
	}
	c := &AnthropicClient{APIKey: "k", Model: "m"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-opencode-session") != "" {
			t.Errorf("session header set without SessionID")
		}
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	c.BaseURL = srv.URL
	c.HTTPClient = srv.Client()
	if _, err := c.Send(context.Background(), "hi"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if DefaultBaseURL(APIAnthropicMessages) != "https://api.anthropic.com" {
		t.Errorf("anthropic default base = %q", DefaultBaseURL(APIAnthropicMessages))
	}
}

// EOF: "anthropic_test.go"
