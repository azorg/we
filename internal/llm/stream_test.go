// File: "stream_test.go"

package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnthropicMessagesStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !req.Stream {
			t.Errorf("stream flag not set in request")
		}
		if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`event: message_start` + "\n" + `data: {"type":"message_start","message":{"id":"msg_1","model":"m1","usage":{"input_tokens":3}}}` + "\n\n",
			`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}` + "\n\n",
			`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"plan"}}` + "\n\n",
			`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":1,"content_block":{"type":"text"}}` + "\n\n",
			`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hel"}}` + "\n\n",
			`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"lo"}}` + "\n\n",
			`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"t1","name":"echo"}}` + "\n\n",
			`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"text\":"}}` + "\n\n",
			`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"hi\"}"}}` + "\n\n",
			`event: message_delta` + "\n" + `data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}` + "\n\n",
			`event: message_stop` + "\n" + `data: {"type":"message_stop"}` + "\n\n",
		}
		_, _ = w.Write([]byte(strings.Join(events, "")))
	}))
	defer srv.Close()
	c := &AnthropicClient{BaseURL: srv.URL, APIKey: "k", Model: "m1"}
	var deltas []Delta
	resp, err := c.MessagesStream(context.Background(), Request{Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}}}, func(d Delta) {
		deltas = append(deltas, d)
	})
	if err != nil {
		t.Fatalf("MessagesStream: %v", err)
	}
	if resp.ID != "msg_1" || resp.Model != "m1" || resp.StopReason != "tool_use" {
		t.Errorf("resp = %+v", resp)
	}
	if len(deltas) != 3 || deltas[0].Type != "thinking" || deltas[0].Text != "plan" || deltas[1].Text != "Hel" || deltas[2].Text != "lo" {
		t.Errorf("deltas = %+v", deltas)
	}
	if len(resp.Content) != 3 {
		t.Fatalf("content = %+v", resp.Content)
	}
	if resp.Content[0].Type != "thinking" || resp.Content[0].Thinking != "plan" {
		t.Errorf("thinking block = %+v", resp.Content[0])
	}
	if resp.Content[1].Type != "text" || resp.Content[1].Text != "Hello" {
		t.Errorf("text block = %+v", resp.Content[1])
	}
	if resp.Content[2].Type != "tool_use" || resp.Content[2].ID != "t1" || resp.Content[2].Name != "echo" || string(resp.Content[2].Input) != `{"text":"hi"}` {
		t.Errorf("tool block = %+v input=%s", resp.Content[2], string(resp.Content[2].Input))
	}
	if resp.Usage["input_tokens"] != float64(3) || resp.Usage["output_tokens"] != float64(5) {
		t.Errorf("usage = %v", resp.Usage)
	}
	if resp.WireBytes <= 0 {
		t.Errorf("wire bytes = %d", resp.WireBytes)
	}
}

func TestAnthropicMessagesStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"try later\"}}\n\n"))
	}))
	defer srv.Close()
	c := &AnthropicClient{BaseURL: srv.URL, APIKey: "k", Model: "m1"}
	if _, err := c.MessagesStream(context.Background(), Request{Model: "m1", Messages: []Message{{Role: "user", Content: "hi"}}}, nil); err == nil || !strings.Contains(err.Error(), "try later") {
		t.Fatalf("stream error = %v", err)
	}
}

func TestOpenAIMessagesStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var wire openAIRequest
		_ = json.NewDecoder(r.Body).Decode(&wire)
		if !wire.Stream {
			t.Errorf("stream flag not set in request")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			`data: {"id":"c1","model":"m1","choices":[{"delta":{"reasoning_content":"think"}}]}`,
			`data: {"choices":[{"delta":{"content":"Hel"}}]}`,
			`data: {"choices":[{"delta":{"content":"lo","tool_calls":[{"index":0,"id":"call1","function":{"name":"echo","arguments":"{\"x\":"}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]},"finish_reason":"tool_calls"}]}`,
			`data: {"usage":{"total_tokens":7}}`,
			`data: [DONE]`,
		}
		_, _ = w.Write([]byte(strings.Join(chunks, "\n\n") + "\n\n"))
	}))
	defer srv.Close()
	c := &OpenAIClient{BaseURL: srv.URL, APIKey: "k", Model: "m1"}
	var deltas []Delta
	resp, err := c.MessagesStream(context.Background(), Request{Model: "m1", MaxTokens: 50, Messages: []Message{{Role: "user", Content: "hi"}}}, func(d Delta) {
		deltas = append(deltas, d)
	})
	if err != nil {
		t.Fatalf("MessagesStream: %v", err)
	}
	if resp.ID != "c1" || resp.StopReason != "tool_use" || resp.Usage["total_tokens"] != float64(7) {
		t.Errorf("resp = %+v", resp)
	}
	if len(deltas) != 3 || deltas[0].Type != "thinking" || deltas[1].Text != "Hel" || deltas[2].Text != "lo" {
		t.Errorf("deltas = %+v", deltas)
	}
	if len(resp.Content) != 3 || resp.Content[0].Thinking != "think" || resp.Content[1].Text != "Hello" {
		t.Errorf("content = %+v", resp.Content)
	}
	if resp.Content[2].Type != "tool_use" || resp.Content[2].Name != "echo" || string(resp.Content[2].Input) != `{"x":1}` {
		t.Errorf("tool = %+v input=%s", resp.Content[2], string(resp.Content[2].Input))
	}
}

// EOF: "stream_test.go"
