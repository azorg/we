// File: "textual_tool_calls_test.go"

package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func readTextualCorpus(t *testing.T) []struct {
	File      string
	Family    string
	Placement string
	Expect    string
	Calls     string
	Text      string
} {
	t.Helper()
	dir := filepath.Join("testdata", "textual-toolcalls")
	data, err := os.ReadFile(filepath.Join(dir, "manifest.tsv"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 {
		t.Fatalf("manifest too short: %q", data)
	}
	var entries []struct {
		File      string
		Family    string
		Placement string
		Expect    string
		Calls     string
		Text      string
	}
	for n, line := range lines[1:] {
		cols := strings.Split(line, "\t")
		if len(cols) != 6 {
			t.Fatalf("manifest line %d has %d columns, want 6", n+2, len(cols))
		}
		text, err := os.ReadFile(filepath.Join(dir, cols[0]))
		if err != nil {
			t.Fatalf("read corpus %s: %v", cols[0], err)
		}
		entries = append(entries, struct {
			File      string
			Family    string
			Placement string
			Expect    string
			Calls     string
			Text      string
		}{
			File: cols[0], Family: cols[1], Placement: cols[2],
			Expect: cols[3], Calls: cols[4], Text: string(text),
		})
	}
	return entries
}

func TestTextualToolCallCorpus(t *testing.T) {
	for _, tc := range readTextualCorpus(t) {
		tc := tc
		t.Run(tc.File, func(t *testing.T) {
			prefix, calls, detected, err := ParseTextualToolCallEnvelope(tc.Text)
			switch tc.Expect {
			case "text":
				if detected || err != nil || len(calls) != 0 {
					t.Fatalf("ordinary text detected=%v err=%v calls=%d", detected, err, len(calls))
				}
				resp := &Response{Content: []ContentBlock{{Type: "text", Text: tc.Text}}}
				if nerr := NormalizeTextualToolCalls(resp); nerr != nil {
					t.Fatalf("Normalize ordinary text: %v", nerr)
				}
				if len(resp.Content) != 1 || resp.Content[0].Type != "text" || resp.Content[0].Text != tc.Text {
					t.Fatalf("ordinary text changed: %+v", resp.Content)
				}
				return
			case "error":
				if !detected || err == nil {
					t.Fatalf("malformed detected=%v err=%v, want explicit error", detected, err)
				}
				resp := &Response{Content: []ContentBlock{{Type: "text", Text: tc.Text}}}
				if nerr := NormalizeTextualToolCalls(resp); nerr == nil {
					t.Fatalf("Normalize malformed succeeded")
				}
				if len(resp.Content) != 1 || resp.Content[0].Text != tc.Text {
					t.Fatalf("malformed response mutated on error: %+v", resp.Content)
				}
				return
			}
			if !detected || err != nil {
				t.Fatalf("valid envelope detected=%v err=%v", detected, err)
			}
			var names []string
			for _, call := range calls {
				names = append(names, call.Name)
			}
			if got := strings.Join(names, ","); got != tc.Calls {
				t.Fatalf("calls = %q, want %q", got, tc.Calls)
			}
			_ = prefix
			resp := &Response{Content: []ContentBlock{{Type: "text", Text: tc.Text}}}
			if nerr := NormalizeTextualToolCalls(resp); nerr != nil {
				t.Fatalf("Normalize valid: %v", nerr)
			}
			seen := map[string]bool{}
			var gotCalls []string
			for _, block := range resp.Content {
				switch block.Type {
				case "text":
					if HasTextualToolCallMarker(block.Text) {
						t.Errorf("raw marker remains in text block: %q", block.Text)
					}
				case "tool_use":
					if !block.Textual {
						t.Errorf("normalized tool_use missing Textual: %+v", block)
					}
					if block.ID == "" || seen[block.ID] {
						t.Errorf("duplicate/empty normalized id %q", block.ID)
					}
					seen[block.ID] = true
					if !json.Valid(block.Input) {
						t.Errorf("invalid normalized input: %s", block.Input)
					}
					var params map[string]any
					if uerr := json.Unmarshal(block.Input, &params); uerr != nil {
						t.Errorf("decode normalized input: %v", uerr)
					}
					for k, v := range params {
						if _, ok := v.(string); !ok {
							t.Errorf("normalized input %s=%#v is not a string", k, v)
						}
					}
					gotCalls = append(gotCalls, block.Name)
				default:
					t.Errorf("unexpected block type %q", block.Type)
				}
			}
			if got := strings.Join(gotCalls, ","); got != tc.Calls {
				t.Errorf("normalized calls = %q, want %q", got, tc.Calls)
			}
		})
	}
}

func TestTextualToolCallCorpusValues(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "textual-toolcalls", "xml-entities-two-calls.txt"))
	if err != nil {
		t.Fatal(err)
	}
	_, calls, detected, err := ParseTextualToolCallEnvelope(string(data))
	if err != nil || !detected || len(calls) != 2 {
		t.Fatalf("parse XML = detected=%v calls=%v err=%v", detected, calls, err)
	}
	if calls[0].Params["content"] != `hello & <world> "x" 'y'` {
		t.Errorf("XML decoded content = %q", calls[0].Params["content"])
	}
	dsml, err := os.ReadFile(filepath.Join("testdata", "textual-toolcalls", "dsml-single-bar.txt"))
	if err != nil {
		t.Fatal(err)
	}
	_, calls, detected, err = ParseTextualToolCallEnvelope(string(dsml))
	if err != nil || !detected || len(calls) != 2 {
		t.Fatalf("parse DSML = detected=%v calls=%v err=%v", detected, calls, err)
	}
	if calls[0].Params["content"] != "a < b & c" {
		t.Errorf("DSML raw content = %q", calls[0].Params["content"])
	}
	if calls[1].Params["content"] != "" {
		t.Errorf("DSML self-closing content = %q, want empty", calls[1].Params["content"])
	}
}

func TestTextualToolCallNormalizeIDCollision(t *testing.T) {
	resp := &Response{Content: []ContentBlock{
		{Type: "tool_use", ID: "call_text_0_1", Name: "ls", Input: json.RawMessage(`{}`)},
		{Type: "text", Text: "<tool_calls><tool_invoke name=\"ls\"></tool_invoke></tool_calls>"},
	}}
	if err := NormalizeTextualToolCalls(resp); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	seen := map[string]bool{}
	for _, block := range resp.Content {
		if block.Type != "tool_use" {
			continue
		}
		if seen[block.ID] {
			t.Fatalf("duplicate id %q in %+v", block.ID, resp.Content)
		}
		seen[block.ID] = true
	}
	if len(resp.Content) != 2 || resp.Content[1].Type != "tool_use" || !resp.Content[1].Textual {
		t.Fatalf("content = %+v", resp.Content)
	}
}

func TestTextualToolCallLimits(t *testing.T) {
	var calls strings.Builder
	calls.WriteString("<tool_calls>")
	for i := 0; i < maxTextualToolCalls+1; i++ {
		calls.WriteString(`<tool_invoke name="ls"></tool_invoke>`)
	}
	calls.WriteString("</tool_calls>")
	if _, _, detected, err := ParseTextualToolCallEnvelope(calls.String()); !detected || err == nil || !strings.Contains(err.Error(), "too many tool calls") {
		t.Errorf("call limit = detected=%v err=%v", detected, err)
	}
	var params strings.Builder
	params.WriteString(`<tool_calls><tool_invoke name="write">`)
	for i := 0; i < maxTextualToolCallParameters+1; i++ {
		params.WriteString(fmt.Sprintf(`<parameter name="p%d">v</parameter>`, i))
	}
	params.WriteString("</tool_invoke></tool_calls>")
	if _, _, detected, err := ParseTextualToolCallEnvelope(params.String()); !detected || err == nil || !strings.Contains(err.Error(), "too many parameters") {
		t.Errorf("parameter limit = detected=%v err=%v", detected, err)
	}
	big := "<tool_calls><tool_invoke name=\"write\"><parameter name=\"content\">" +
		strings.Repeat("x", maxTextualToolCallBytes+16) +
		"</parameter></tool_invoke></tool_calls>"
	if _, _, detected, err := ParseTextualToolCallEnvelope(big); !detected || err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Errorf("size limit = detected=%v err=%v", detected, err)
	}
}

func TestTextualToolCallStreamEquivalence(t *testing.T) {
	for _, tc := range readTextualCorpus(t) {
		if tc.Expect != "ok" {
			continue
		}
		tc := tc
		t.Run(tc.File, func(t *testing.T) {
			want := &Response{Content: []ContentBlock{{Type: "text", Text: tc.Text}}}
			if err := NormalizeTextualToolCalls(want); err != nil {
				t.Fatalf("non-stream normalize: %v", err)
			}
			wantVisible := visibleResponseText(want)
			for split := 0; split <= len(tc.Text); split++ {
				if got, visible, err := runTextualGate(tc.Text, []string{tc.Text[:split], tc.Text[split:]}); err != nil {
					t.Fatalf("split %d: %v", split, err)
				} else if !reflect.DeepEqual(got.Content, want.Content) {
					t.Fatalf("split %d blocks differ:\n got %+v\nwant %+v", split, got.Content, want.Content)
				} else if visible != wantVisible {
					t.Fatalf("split %d visible = %q, want %q", split, visible, wantVisible)
				}
			}
			chunks := make([]string, 0, len(tc.Text))
			for i := 0; i < len(tc.Text); i++ {
				chunks = append(chunks, tc.Text[i:i+1])
			}
			got, visible, err := runTextualGate(tc.Text, chunks)
			if err != nil {
				t.Fatalf("single-byte chunks: %v", err)
			}
			if !reflect.DeepEqual(got.Content, want.Content) || visible != wantVisible {
				t.Fatalf("single-byte chunks differ: blocks=%+v visible=%q want=%+v/%q", got.Content, visible, want.Content, wantVisible)
			}
		})
	}
}

func TestTextualToolCallStreamMalformedFailLoud(t *testing.T) {
	for _, tc := range readTextualCorpus(t) {
		if tc.Expect != "error" {
			continue
		}
		tc := tc
		t.Run(tc.File, func(t *testing.T) {
			chunks := make([]string, 0, len(tc.Text))
			for i := 0; i < len(tc.Text); i++ {
				chunks = append(chunks, tc.Text[i:i+1])
			}
			_, visible, err := runTextualGate(tc.Text, chunks)
			if err == nil {
				t.Fatalf("malformed stream did not fail")
			}
			if strings.Contains(visible, "DSML") || strings.Contains(visible, "<tool_") || strings.Contains(visible, "<parameter") {
				t.Fatalf("raw malformed markup streamed: %q", visible)
			}
		})
	}
}

func runTextualGate(text string, chunks []string) (*Response, string, error) {
	var deltas strings.Builder
	gate := newTextualToolCallStreamGate(func(d Delta) {
		if d.Type == "text" {
			deltas.WriteString(d.Text)
		}
	})
	for _, chunk := range chunks {
		if err := gate.Write(chunk); err != nil {
			return nil, deltas.String(), err
		}
	}
	if err := gate.Flush(); err != nil {
		return nil, deltas.String(), err
	}
	resp := &Response{Content: []ContentBlock{{Type: "text", Text: text}}}
	if err := NormalizeTextualToolCalls(resp); err != nil {
		return nil, deltas.String(), err
	}
	return resp, deltas.String(), nil
}

func visibleResponseText(resp *Response) string {
	var parts []string
	for _, b := range resp.Content {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "")
}

func TestTextualToolCallProviderNormalization(t *testing.T) {
	corpus, err := os.ReadFile(filepath.Join("testdata", "textual-toolcalls", "061637.dsml-double-bar-prefix.txt"))
	if err != nil {
		t.Fatal(err)
	}
	malformed, err := os.ReadFile(filepath.Join("testdata", "textual-toolcalls", "malformed-dsml-unterminated.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(corpus)
	bad := string(malformed)
	cases := []struct {
		name      string
		api       string
		body      func(string) string
		stream    bool
		streamFmt func(string) string
	}{
		{
			name: "anthropic", api: APIAnthropicMessages,
			body: func(s string) string {
				b, _ := json.Marshal(map[string]any{
					"id": "msg_1", "type": "message", "role": "assistant", "model": "m1",
					"content": []any{map[string]any{"type": "text", "text": s}}, "stop_reason": "end_turn",
				})
				return string(b)
			},
			stream: true,
			streamFmt: func(s string) string {
				payload, _ := json.Marshal(map[string]any{
					"type": "content_block_delta", "index": 0,
					"delta": map[string]any{"type": "text_delta", "text": s},
				})
				return "event: content_block_delta\ndata: " + string(payload) + "\n\n"
			},
		},
		{
			name: "openai", api: APIOpenAICompletions,
			body: func(s string) string {
				b, _ := json.Marshal(map[string]any{
					"id": "c1", "model": "m1",
					"choices": []any{map[string]any{
						"message":       map[string]any{"role": "assistant", "content": s},
						"finish_reason": "stop",
					}},
				})
				return string(b)
			},
			stream: true,
			streamFmt: func(s string) string {
				payload, _ := json.Marshal(map[string]any{
					"choices": []any{map[string]any{"delta": map[string]any{"content": s}}},
				})
				return "data: " + string(payload) + "\n\n"
			},
		},
		{
			name: "google", api: APIGoogleGenerative,
			body: func(s string) string {
				b, _ := json.Marshal(map[string]any{
					"candidates": []any{map[string]any{
						"content":      map[string]any{"role": "model", "parts": []any{map[string]any{"text": s}}},
						"finishReason": "STOP",
					}},
				})
				return string(b)
			},
			stream: true,
			streamFmt: func(s string) string {
				payload, _ := json.Marshal(map[string]any{
					"candidates": []any{map[string]any{
						"content": map[string]any{"role": "model", "parts": []any{map[string]any{"text": s}}},
					}},
				})
				return "data: " + string(payload) + "\n\n"
			},
		},
		{
			name: "ollama", api: APIOllama,
			body: func(s string) string {
				b, _ := json.Marshal(map[string]any{
					"model": "m1", "message": map[string]any{"role": "assistant", "content": s},
					"done": true, "done_reason": "stop",
				})
				return string(b)
			},
			stream: true,
			streamFmt: func(s string) string {
				b, _ := json.Marshal(map[string]any{
					"model": "m1", "message": map[string]any{"role": "assistant", "content": s},
					"done": false,
				})
				return string(b) + "\n"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := func(stream bool, content string) (*Response, error) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tc.api == APIAnthropicMessages {
						w.Header().Set("Content-Type", "text/event-stream, application/json")
					}
					if stream {
						if tc.api == APIAnthropicMessages {
							w.Header().Set("Content-Type", "text/event-stream")
							_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"m1\"}}\n\n"))
							_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n\n"))
							mid := safeSplit(content)
							_, _ = w.Write([]byte(tc.streamFmt(content[:mid])))
							_, _ = w.Write([]byte(tc.streamFmt(content[mid:])))
							_, _ = w.Write([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n"))
							return
						}
						if tc.api == APIGoogleGenerative {
							w.Header().Set("Content-Type", "text/event-stream")
						} else if tc.api == APIOllama {
							w.Header().Set("Content-Type", "application/x-ndjson")
						} else {
							w.Header().Set("Content-Type", "text/event-stream")
						}
						mid := safeSplit(content)
						_, _ = w.Write([]byte(tc.streamFmt(content[:mid])))
						_, _ = w.Write([]byte(tc.streamFmt(content[mid:])))
						if tc.api == APIOpenAICompletions {
							_, _ = w.Write([]byte("data: [DONE]\n\n"))
						}
						if tc.api == APIOllama {
							_, _ = w.Write([]byte("{\"model\":\"m1\",\"message\":{\"role\":\"assistant\",\"content\":\"\"},\"done\":true,\"done_reason\":\"stop\"}\n"))
						}
						return
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(tc.body(content)))
				}))
				defer srv.Close()
				c, err := NewClient(ProviderSpec{API: tc.api, BaseURL: srv.URL, APIKey: "k", HTTPClient: srv.Client()}, "m1")
				if err != nil {
					t.Fatalf("NewClient: %v", err)
				}
				req := Request{Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}}}
				if stream {
					sc := c.(StreamingClient)
					var deltas []string
					resp, err := sc.MessagesStream(context.Background(), req, func(d Delta) {
						if d.Type == "text" {
							deltas = append(deltas, d.Text)
						}
					})
					joined := strings.Join(deltas, "")
					if strings.Contains(joined, "DSML") || strings.Contains(joined, "<tool_") {
						t.Errorf("%s streamed raw markup: %q", tc.name, joined)
					}
					return resp, err
				}
				return c.Messages(context.Background(), req)
			}
			for _, stream := range []bool{false, true} {
				label := "non-stream"
				if stream {
					label = "stream"
				}
				resp, err := run(stream, text)
				if err != nil {
					t.Fatalf("%s valid: %v", label, err)
				}
				if resp == nil || len(resp.Content) < 2 {
					t.Fatalf("%s content = %+v", label, resp)
				}
				var names []string
				for _, block := range resp.Content {
					if block.Type == "text" && strings.Contains(block.Text, "DSML") {
						t.Errorf("%s raw text leaked: %q", label, block.Text)
					}
					if block.Type == "tool_use" {
						if !block.Textual {
							t.Errorf("%s tool_use not Textual: %+v", label, block)
						}
						names = append(names, block.Name)
					}
				}
				if strings.Join(names, ",") != "edit,bash" {
					t.Errorf("%s tools = %v", label, names)
				}
				if _, err := run(stream, bad); err == nil {
					t.Errorf("%s malformed returned nil error", label)
				}
			}
		})
	}
}

func safeSplit(s string) int {
	mid := len(s) / 2
	for mid > 0 && !utf8.ValidString(s[:mid]) {
		mid--
	}
	return mid
}

func FuzzTextualToolCallNormalize(f *testing.F) {
	for _, tc := range readTextualCorpusF(f) {
		f.Add(tc)
	}
	f.Fuzz(func(t *testing.T, text string) {
		prefix, calls, detected, err := ParseTextualToolCallEnvelope(text)
		if detected && err == nil {
			if strings.TrimSpace(prefix) != "" && !strings.HasPrefix(text, prefix) {
				t.Fatalf("prefix %q not a prefix of input", prefix)
			}
			for _, call := range calls {
				if strings.TrimSpace(call.Name) == "" {
					t.Fatalf("empty tool name")
				}
			}
		}
		resp := &Response{Content: []ContentBlock{{Type: "text", Text: text}}}
		nerr := NormalizeTextualToolCalls(resp)
		if nerr != nil {
			return
		}
		first, _ := json.Marshal(resp.Content)
		if err := NormalizeTextualToolCalls(resp); err != nil {
			t.Fatalf("second normalize failed: %v", err)
		}
		second, _ := json.Marshal(resp.Content)
		if string(first) != string(second) {
			t.Fatalf("normalize not idempotent")
		}
		for _, block := range resp.Content {
			if block.Textual && (block.ID == "" || !json.Valid(block.Input)) {
				t.Fatalf("invalid normalized block: %+v", block)
			}
		}
		var deltas strings.Builder
		gate := newTextualToolCallStreamGate(func(d Delta) {
			if d.Type == "text" {
				deltas.WriteString(d.Text)
			}
		})
		if len(text) > 0 {
			mid := len(text) / 2
			_ = gate.Write(text[:mid])
			_ = gate.Write(text[mid:])
		}
		_ = gate.Flush()
	})
}

func readTextualCorpusF(f *testing.F) []string {
	f.Helper()
	dir := filepath.Join("testdata", "textual-toolcalls")
	entries, err := os.ReadDir(dir)
	if err != nil {
		f.Fatalf("read corpus dir: %v", err)
	}
	var seeds []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".txt") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			f.Fatalf("read %s: %v", entry.Name(), err)
		}
		seeds = append(seeds, string(data))
	}
	return seeds
}

// EOF: "textual_tool_calls_test.go"
