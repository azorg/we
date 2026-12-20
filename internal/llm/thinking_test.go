// File: "thinking_test.go"

package llm_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestThinkingPayloadAnthropic(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	c := &llm.AnthropicClient{BaseURL: srv.URL, APIKey: "k", Model: "m1"}
	req := llm.Request{Model: "m1", MaxTokens: 10000, Thinking: "high", Messages: []llm.Message{{Role: "user", Content: "hi"}}}
	if _, err := c.Messages(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	th, _ := bodies[0]["thinking"].(map[string]any)
	if th == nil || th["type"] != "enabled" || th["budget_tokens"] != float64(8192) {
		t.Errorf("anthropic high thinking = %v", bodies[0]["thinking"])
	}
	req.Thinking = "high"
	req.MaxTokens = 4096
	if _, err := c.Messages(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	th, _ = bodies[1]["thinking"].(map[string]any)
	if th == nil || th["budget_tokens"] != float64(3072) {
		t.Errorf("anthropic clamped thinking = %v", bodies[1]["thinking"])
	}
	req.Thinking = "off"
	if _, err := c.Messages(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if _, ok := bodies[2]["thinking"]; ok {
		t.Errorf("off should omit thinking: %v", bodies[2]["thinking"])
	}
}

func TestThinkingPayloadOpenAIGoogleOllama(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		switch r.URL.Path {
		case "/v1/chat/completions":
			_, _ = w.Write([]byte(`{"id":"c","model":"m1","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
		case "/api/chat":
			_, _ = w.Write([]byte(`{"model":"m1","message":{"role":"assistant","content":"ok"},"done":true}`))
		default:
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}]}`))
		}
	}))
	defer srv.Close()
	base := llm.Request{Model: "m1", MaxTokens: 32768, Messages: []llm.Message{{Role: "user", Content: "hi"}}, Thinking: "high"}

	oc := &llm.OpenAIClient{BaseURL: srv.URL, Model: "m1"}
	if _, err := oc.Messages(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	if bodies[len(bodies)-1]["reasoning_effort"] != "high" {
		t.Errorf("openai reasoning_effort = %v", bodies[len(bodies)-1]["reasoning_effort"])
	}
	base.Thinking = "xhigh"
	if _, err := oc.Messages(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	if bodies[len(bodies)-1]["reasoning_effort"] != "high" {
		t.Errorf("openai xhigh mapping = %v", bodies[len(bodies)-1]["reasoning_effort"])
	}
	base.Thinking = "high"
	gc := &llm.GoogleClient{BaseURL: srv.URL, APIKey: "k", Model: "m1"}
	if _, err := gc.Messages(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	gcfg, _ := bodies[len(bodies)-1]["generationConfig"].(map[string]any)
	tcfg, _ := gcfg["thinkingConfig"].(map[string]any)
	if tcfg == nil || tcfg["thinkingBudget"] != float64(8192) {
		t.Errorf("google thinkingConfig = %v", gcfg)
	}
	ol := &llm.OllamaClient{BaseURL: srv.URL, Model: "m1"}
	if _, err := ol.Messages(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	if bodies[len(bodies)-1]["think"] != "high" {
		t.Errorf("ollama think = %v", bodies[len(bodies)-1]["think"])
	}
	base.Thinking = "off"
	before := len(bodies)
	if _, err := gc.Messages(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	if gcfg, _ := bodies[before]["generationConfig"].(map[string]any); gcfg != nil {
		if _, ok := gcfg["thinkingConfig"]; ok {
			t.Errorf("google off should omit thinkingConfig: %v", gcfg)
		}
	}
}

// EOF: "thinking_test.go"
