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
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"deepseek-v4.1-flash","content":[{"type":"thinking","thinking":"thinking..."},{"type":"text","text":"Привет!"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()

	c := &AnthropicClient{
		BaseURL:    srv.URL,
		APIKey:     "test-key",
		Model:      "deepseek-v4.1-flash",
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
	if gotReq.Model != "deepseek-v4.1-flash" || gotReq.MaxTokens != 512 {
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
	if _, err := (&AnthropicClient{APIKey: ""}).Send(context.Background(), "привет"); !errors.Is(err, ErrMissingAPIKey) {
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
	_, err := (&AnthropicClient{BaseURL: srv.URL, APIKey: "super-secret-key", HTTPClient: srv.Client()}).Send(context.Background(), "привет")
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("HTTP error = %v, want HTTP 401", err)
	}
	if strings.Contains(err.Error(), "super-secret-key") {
		t.Errorf("error leaks API key: %v", err)
	}
}

func TestNewOpenCodeGo_Defaults(t *testing.T) {
	c := NewOpenCodeGo("k", "")
	if c.BaseURL != DefaultOpenCodeGoBaseURL || c.Model != DefaultOpenCodeGoModel {
		t.Errorf("defaults = %q / %q", c.BaseURL, c.Model)
	}
	if c.SessionID == "" || c.SessionID == newSessionID() && false {
		t.Errorf("SessionID empty")
	}
	if c2 := NewOpenCodeGo("k", "m"); c2.SessionID == c.SessionID {
		// Collision is astronomically unlikely; treat equal IDs as a bug.
		t.Errorf("session IDs are not random")
	}
}

// EOF: "anthropic_test.go"
