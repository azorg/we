// File: "models_patterns_test.go"

package config

import (
	"reflect"
	"testing"
)

func testPatternModels() []ModelEntry {
	return []ModelEntry{
		{Provider: "anthropic", Model: "sonnet", Ref: "anthropic/sonnet", Name: "Claude Sonnet"},
		{Provider: "anthropic", Model: "haiku", Ref: "anthropic/haiku", Name: "Claude Haiku"},
		{Provider: "openai", Model: "gpt-4o", Ref: "openai/gpt-4o", Name: "GPT-4o"},
		{Provider: "local", Model: "llama3.1", Ref: "local/llama3.1", Name: "Llama 3.1"},
	}
}

func TestParseModelPatterns(t *testing.T) {
	got := ParseModelPatterns(" sonnet:high , anthropic/*,, haiku ")
	want := []string{"sonnet:high", "anthropic/*", "haiku"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseModelPatterns = %#v, want %#v", got, want)
	}
	if got := ParseModelPatterns(""); len(got) != 0 {
		t.Fatalf("ParseModelPatterns empty = %#v", got)
	}
}

func TestMatchModelPattern(t *testing.T) {
	entries := testPatternModels()
	cases := []struct {
		pattern string
		ref     string
		want    bool
	}{
		{"anthropic/*", "anthropic/sonnet", true},
		{"anthropic/*", "openai/gpt-4o", false},
		{"sonnet", "anthropic/sonnet", true},
		{"sonnet:high", "anthropic/sonnet", true},
		{"gpt*", "openai/gpt-4o", true},
		{"LLAMA", "local/llama3.1", true},
		{"local/llama3.1:off", "local/llama3.1", true},
		{"?pt-4o", "openai/gpt-4o", true},
		{"missing", "openai/gpt-4o", false},
		{"", "openai/gpt-4o", false},
	}
	for _, tc := range cases {
		var entry ModelEntry
		for _, e := range entries {
			if e.Ref == tc.ref {
				entry = e
				break
			}
		}
		if got := MatchModelPattern(tc.pattern, entry); got != tc.want {
			t.Errorf("MatchModelPattern(%q, %q) = %v, want %v", tc.pattern, tc.ref, got, tc.want)
		}
	}
}

func TestFilterModelsByPatterns(t *testing.T) {
	entries := testPatternModels()
	filtered := FilterModelsByPatterns(entries, []string{"anthropic/*", "llama"})
	var refs []string
	for _, e := range filtered {
		refs = append(refs, e.Ref)
	}
	want := []string{"anthropic/sonnet", "anthropic/haiku", "local/llama3.1"}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("FilterModelsByPatterns = %#v, want %#v", refs, want)
	}
	if got := FilterModelsByPatterns(entries, nil); len(got) != len(entries) {
		t.Fatalf("FilterModelsByPatterns nil = %d, want %d", len(got), len(entries))
	}
	if got := FilterModelsByPatterns(entries, []string{"nomatch*"}); len(got) != 0 {
		t.Fatalf("FilterModelsByPatterns nomatch = %d, want 0", len(got))
	}
}

// EOF: "models_patterns_test.go"
