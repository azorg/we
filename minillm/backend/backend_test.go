// File: "backend_test.go"

package backend

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/ThiraSoft/golem/chat"
)

// TestTemplateMessages covers role normalization, folding and errors.
func TestTemplateMessages(t *testing.T) {
	got, err := templateMessages([]Message{
		{Role: "system", Content: "sys"},
		{Role: "developer", Content: "dev"},
		{Role: "user", Content: "usr"},
		{Role: "tool", Content: "tl"},
		{Role: "assistant", Content: "asst"},
		{Role: "model", Content: "mod"},
		{Role: "  USER ", Content: "spaced"},
		{Role: "Assistant", Content: "cased"},
	})
	if err != nil {
		t.Fatalf("templateMessages returned error: %v", err)
	}
	want := []chat.Message{
		{Role: "system", Content: "sys"},
		{Role: "system", Content: "dev"},
		{Role: "user", Content: "usr"},
		{Role: "user", Content: "tl"},
		{Role: "assistant", Content: "asst"},
		{Role: "assistant", Content: "mod"},
		{Role: "user", Content: "spaced"},
		{Role: "assistant", Content: "cased"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("templateMessages = %+v, want %+v", got, want)
	}
}

// TestTemplateMessagesEmpty checks that an empty conversation is rejected.
func TestTemplateMessagesEmpty(t *testing.T) {
	got, err := templateMessages(nil)
	if err == nil {
		t.Fatalf("templateMessages(nil) = %+v, want error", got)
	}
	if !strings.Contains(err.Error(), "at least one message is required") {
		t.Errorf("error = %q, want mention of required message", err.Error())
	}
	if got != nil {
		t.Errorf("templateMessages(nil) result = %+v, want nil", got)
	}
}

// TestTemplateMessagesUnknownRole checks that an unsupported role fails.
func TestTemplateMessagesUnknownRole(t *testing.T) {
	for _, role := range []string{"function", "narrator", ""} {
		_, err := templateMessages([]Message{{Role: role, Content: "x"}})
		if err == nil {
			t.Errorf("templateMessages with role %q returned nil error", role)
			continue
		}
		if !strings.Contains(err.Error(), "unsupported role") {
			t.Errorf("error for role %q = %q, want unsupported role", role, err.Error())
		}
		if role != "" && !strings.Contains(err.Error(), role) {
			t.Errorf("error for role %q = %q, want role quoted", role, err.Error())
		}
	}
}

// TestCleanStops checks that empty stop strings are dropped and order kept.
func TestCleanStops(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{name: "nil", in: nil, want: []string{}},
		{name: "empty", in: []string{""}, want: []string{}},
		{name: "mixed", in: []string{"", "END", "", "STOP", "END"}, want: []string{"END", "STOP", "END"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cleanStops(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("cleanStops(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestCutAtStop checks stop detection and earliest-match selection.
func TestCutAtStop(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		stop     []string
		wantText string
		wantHit  bool
	}{
		{name: "no stop empty list", text: "hello", stop: nil, wantText: "hello", wantHit: false},
		{name: "no stop present", text: "hello", stop: []string{"END"}, wantText: "hello", wantHit: false},
		{name: "single stop", text: "hello END world", stop: []string{"END"}, wantText: "hello ", wantHit: true},
		{name: "stop at start", text: "END hello", stop: []string{"END"}, wantText: "", wantHit: true},
		{name: "earliest of several", text: "one two three", stop: []string{"three", "two"}, wantText: "one ", wantHit: true},
		{name: "earliest occurrence of one", text: "aaXbbX", stop: []string{"X"}, wantText: "aa", wantHit: true},
		{name: "multi-char stop", text: "abc<|im_end|>def", stop: []string{"<|im_end|>"}, wantText: "abc", wantHit: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, hit := cutAtStop(tc.text, tc.stop)
			if got != tc.wantText || hit != tc.wantHit {
				t.Errorf("cutAtStop(%q, %q) = (%q, %v), want (%q, %v)", tc.text, tc.stop, got, hit, tc.wantText, tc.wantHit)
			}
		})
	}
}

// TestOpenEmptyPath checks that Open rejects an empty or blank model path
// before touching the filesystem.
func TestOpenEmptyPath(t *testing.T) {
	for _, path := range []string{"", "   ", "\t\n"} {
		b, err := Open(path, "qwen3-0.6b", 0)
		if err == nil {
			t.Fatalf("Open(%q) = %+v, want error", path, b)
		}
		if !strings.Contains(err.Error(), "model path is required") {
			t.Errorf("Open(%q) error = %q, want model path is required", path, err.Error())
		}
		if b != nil {
			t.Errorf("Open(%q) returned non-nil backend on error", path)
		}
	}
}

// TestGolemBackendZeroValue documents the behavior of a backend without a
// loaded model: no model id, zero context, close is a no-op and generation
// reports that the model is closed.
func TestGolemBackendZeroValue(t *testing.T) {
	var b GolemBackend
	if got := b.ModelID(); got != "" {
		t.Errorf("ModelID() = %q, want empty", got)
	}
	if got := b.ContextWindow(); got != 0 {
		t.Errorf("ContextWindow() = %d, want 0", got)
	}
	if err := b.Close(); err != nil {
		t.Errorf("Close() = %v, want nil", err)
	}
	if err := b.Close(); err != nil {
		t.Errorf("second Close() = %v, want nil", err)
	}
	res, err := b.Generate(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if err == nil {
		t.Fatalf("Generate() = %+v, want error", res)
	}
	if !strings.Contains(err.Error(), "model is closed") {
		t.Errorf("Generate() error = %q, want model is closed", err.Error())
	}
	if res.Text != "" || res.PromptTokens != 0 || res.CompletionTokens != 0 || res.FinishReason != "" {
		t.Errorf("Generate() result = %+v, want zero value", res)
	}
}

// EOF: "backend_test.go"
