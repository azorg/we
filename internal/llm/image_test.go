// File: "image_test.go"

package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func imageTestMessages() []Message {
	return []Message{{
		Role: "user",
		Content: []ContentBlock{
			{Type: "text", Text: "describe this"},
			{Type: "image", MediaType: "image/png", Data: "UE5HREFUQQ=="},
		},
	}}
}

func TestImageMediaTypeAndBlock(t *testing.T) {
	cases := map[string]string{
		"a.png":  "image/png",
		"a.JPG":  "image/jpeg",
		"a.jpeg": "image/jpeg",
		"a.gif":  "image/gif",
		"a.webp": "image/webp",
		"a.bmp":  "image/bmp",
	}
	for path, want := range cases {
		got, ok := ImageMediaType(path)
		if !ok || got != want {
			t.Errorf("ImageMediaType(%q) = %q/%v, want %q", path, got, ok, want)
		}
	}
	if _, ok := ImageMediaType("a.txt"); ok {
		t.Errorf("text file reported as image")
	}
	block := ImageBlock("image/png", []byte("PNGDATA"))
	if block.Type != "image" || block.MediaType != "image/png" || block.Data != "UE5HREFUQQ==" {
		t.Errorf("ImageBlock = %+v", block)
	}
}

func TestAdapters_ImageContentBlocks(t *testing.T) {
	t.Run("anthropic", func(t *testing.T) {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
		}))
		defer srv.Close()
		c := &AnthropicClient{BaseURL: srv.URL, APIKey: "k", Model: "m1", HTTPClient: srv.Client()}
		if _, err := c.Messages(context.Background(), Request{Model: "m1", Messages: imageTestMessages()}); err != nil {
			t.Fatalf("Messages: %v", err)
		}
		msgs := got["messages"].([]any)
		blocks := msgs[0].(map[string]any)["content"].([]any)
		if len(blocks) != 2 {
			t.Fatalf("anthropic blocks = %#v", blocks)
		}
		img := blocks[1].(map[string]any)
		src := img["source"].(map[string]any)
		if img["type"] != "image" || src["type"] != "base64" || src["media_type"] != "image/png" || src["data"] != "UE5HREFUQQ==" {
			t.Errorf("anthropic image block = %#v", img)
		}
	})

	t.Run("openai", func(t *testing.T) {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
		}))
		defer srv.Close()
		c := &OpenAIClient{BaseURL: srv.URL, Model: "m1", HTTPClient: srv.Client()}
		if _, err := c.Messages(context.Background(), Request{Model: "m1", Messages: imageTestMessages()}); err != nil {
			t.Fatalf("Messages: %v", err)
		}
		msgs := got["messages"].([]any)
		parts := msgs[0].(map[string]any)["content"].([]any)
		if len(parts) != 2 {
			t.Fatalf("openai parts = %#v", parts)
		}
		textPart := parts[0].(map[string]any)
		imagePart := parts[1].(map[string]any)
		imgURL := imagePart["image_url"].(map[string]any)
		if textPart["type"] != "text" || textPart["text"] != "describe this" ||
			imagePart["type"] != "image_url" || imgURL["url"] != "data:image/png;base64,UE5HREFUQQ==" {
			t.Errorf("openai parts = %#v", parts)
		}
	})

	t.Run("google", func(t *testing.T) {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}]}`))
		}))
		defer srv.Close()
		c := &GoogleClient{BaseURL: srv.URL, APIKey: "k", Model: "m1", HTTPClient: srv.Client()}
		if _, err := c.Messages(context.Background(), Request{Model: "m1", Messages: imageTestMessages()}); err != nil {
			t.Fatalf("Messages: %v", err)
		}
		contents := got["contents"].([]any)
		parts := contents[0].(map[string]any)["parts"].([]any)
		if len(parts) != 2 {
			t.Fatalf("google parts = %#v", parts)
		}
		inline := parts[1].(map[string]any)["inlineData"].(map[string]any)
		if inline["mimeType"] != "image/png" || inline["data"] != "UE5HREFUQQ==" {
			t.Errorf("google inlineData = %#v", inline)
		}
	})

	t.Run("ollama", func(t *testing.T) {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"model":"m1","message":{"role":"assistant","content":"ok"},"done_reason":"stop"}`))
		}))
		defer srv.Close()
		c := &OllamaClient{BaseURL: srv.URL, Model: "m1", HTTPClient: srv.Client()}
		if _, err := c.Messages(context.Background(), Request{Model: "m1", Messages: imageTestMessages()}); err != nil {
			t.Fatalf("Messages: %v", err)
		}
		msgs := got["messages"].([]any)
		msg := msgs[0].(map[string]any)
		images := msg["images"].([]any)
		if len(images) != 1 || images[0] != "UE5HREFUQQ==" || msg["content"] != "describe this" {
			t.Errorf("ollama message = %#v", msg)
		}
	})
}

// EOF: "image_test.go"
