// File: "tools_schemas_wire_test.go"

package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestOpenAIMessagesSendsObjectProperties sends a parameterless tool through
// the OpenAI-compatible client and checks the wire body: properties must be
// an object, so llama.cpp answers instead of failing with HTTP 500.
func TestOpenAIMessagesSendsObjectProperties(t *testing.T) {
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-1","model":"m1","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()

	client := &OpenAIClient{BaseURL: srv.URL + "/v1", APIKey: "test-key", Model: "m1"}
	_, err := client.Messages(context.Background(), Request{
		Model:    "m1",
		Messages: []Message{{Role: "user", Content: "hi"}},
		Tools: []Tool{
			{Name: "beep_test", InputSchema: map[string]any{"type": "object", "properties": []any{}}},
		},
	})
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	props := toolFunctionProperties(t, gotReq)
	if _, ok := props.(map[string]any); !ok {
		t.Errorf("wire tools = %#v, want function.parameters.properties to be an object", gotReq["tools"])
	}
}

// TestOpenAIMessagesStreamSendsObjectProperties is the streaming counterpart of
// TestOpenAIMessagesSendsObjectProperties.
func TestOpenAIMessagesStreamSendsObjectProperties(t *testing.T) {
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			`data: {"choices":[{"delta":{"content":"ok"}}]}`,
			`data: [DONE]`,
		}
		_, _ = w.Write([]byte(joinChunks(chunks)))
	}))
	defer srv.Close()

	client := &OpenAIClient{BaseURL: srv.URL + "/v1", APIKey: "test-key", Model: "m1"}
	_, err := client.MessagesStream(context.Background(), Request{
		Model:    "m1",
		Messages: []Message{{Role: "user", Content: "hi"}},
		Tools: []Tool{
			{Name: "beep_test", InputSchema: map[string]any{"type": "object", "properties": []any{}}},
		},
	}, nil)
	if err != nil {
		t.Fatalf("MessagesStream: %v", err)
	}

	props := toolFunctionProperties(t, gotReq)
	if _, ok := props.(map[string]any); !ok {
		t.Errorf("wire tools = %#v, want function.parameters.properties to be an object", gotReq["tools"])
	}
}

// joinChunks builds an event-stream body from SSE chunks.
func joinChunks(chunks []string) string {
	body := ""
	for _, chunk := range chunks {
		body += chunk + "\n\n"
	}
	return body
}

// EOF: "tools_schemas_wire_test.go"
