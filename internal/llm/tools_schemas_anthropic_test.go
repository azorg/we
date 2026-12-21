// File: "tools_schemas_anthropic_test.go"

package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAnthropicMessagesSendsObjectSchema sends a parameterless tool through the
// Anthropic Messages client and checks the wire body: input_schema must be a
// JSON Schema object.
func TestAnthropicMessagesSendsObjectSchema(t *testing.T) {
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()

	client := &AnthropicClient{BaseURL: srv.URL, APIKey: "test-key", Model: "m1"}
	_, err := client.Messages(context.Background(), Request{
		Model:    "m1",
		Messages: []Message{{Role: "user", Content: "hi"}},
		Tools: []Tool{
			{Name: "beep_test", InputSchema: map[string]any{"properties": []any{}}},
		},
	})
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	tools, _ := gotReq["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %#v, want one tool", gotReq["tools"])
	}
	tool, _ := tools[0].(map[string]any)
	schema, _ := tool["input_schema"].(map[string]any)
	if _, ok := schema["properties"].(map[string]any); !ok {
		t.Errorf("tool = %#v, want input_schema.properties to be an object", tool)
	}
}

// EOF: "tools_schemas_anthropic_test.go"
