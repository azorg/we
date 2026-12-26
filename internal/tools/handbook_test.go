// File: "handbook_test.go"

package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// callHandbook invokes the registered handbook tool with raw JSON input.
func callHandbook(t *testing.T, raw string) Result {
	t.Helper()
	reg := NewBuiltins()
	tool, ok := reg.Get("handbook")
	if !ok {
		t.Fatal("builtin handbook tool is not registered")
	}
	res, err := tool.Handler(context.Background(), t.TempDir(), json.RawMessage(raw), Policy{})
	if err != nil {
		t.Fatalf("handbook handler error: %v", err)
	}
	return res
}

func TestHandbookToolListSearchRead(t *testing.T) {
	if _, ok := NewDefaultBuiltins().Get("handbook"); !ok {
		t.Fatal("handbook must be an active default built-in tool")
	}
	res := callHandbook(t, `{"action":"list","lang":"en"}`)
	if res.IsError || !strings.Contains(res.Output, "overview (topic)") || !strings.Contains(res.Output, "manual (doc)") {
		t.Fatalf("list = %+v", res)
	}
	res = callHandbook(t, `{"action":"search","query":"redaction","lang":"en","limit":3}`)
	if res.IsError || !strings.Contains(res.Output, "redaction (topic)") {
		t.Fatalf("search = %+v", res)
	}
	res = callHandbook(t, `{"action":"search","query":"zzzz-no-match-zzzz"}`)
	if res.IsError || !strings.Contains(res.Output, "no matches") {
		t.Fatalf("search no match = %+v", res)
	}
	res = callHandbook(t, `{"action":"read","topic":"overview","lang":"en"}`)
	if res.IsError || !strings.Contains(res.Output, "# What we is") {
		t.Fatalf("read overview = %+v", res)
	}
	res = callHandbook(t, `{"action":"read","topic":"manual","query":"Providers","lang":"en"}`)
	if res.IsError || !strings.Contains(res.Output, "Providers") {
		t.Fatalf("read section = %+v", res)
	}
	res = callHandbook(t, `{"action":"read","topic":"manual","query":"zzzz-no-section","lang":"en"}`)
	if !res.IsError || !strings.Contains(res.Output, "section") {
		t.Fatalf("read missing section = %+v", res)
	}
	// Truncation keeps the result bounded.
	res = callHandbook(t, `{"action":"read","topic":"manual","query":"Sensitive-data masking","lang":"en"}`)
	if res.IsError || len(res.Output) > handbookMaxReadBytes+200 {
		t.Fatalf("read large section len=%d err=%v output=%q", len(res.Output), res.IsError, res.Output)
	}
}

func TestHandbookToolErrorsAndLang(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"bad json", `{`, "invalid input"},
		{"bad action", `{"action":"export"}`, "unknown action"},
		{"missing topic", `{"action":"read"}`, "requires a topic"},
		{"unknown topic", `{"action":"read","topic":"nope"}`, "unknown topic"},
		{"missing query", `{"action":"search"}`, "requires a query"},
		{"bad lang", `{"action":"list","lang":"de"}`, "invalid lang"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := callHandbook(t, tc.raw)
			if !res.IsError || !strings.Contains(res.Output, tc.want) {
				t.Fatalf("result = %+v, want error containing %q", res, tc.want)
			}
		})
	}
	// Default locale language and unknown action case-insensitivity.
	t.Setenv("WE_LANG", "ru")
	res := callHandbook(t, `{"action":"list"}`)
	if res.IsError || !strings.Contains(res.Output, "Обзор") && !strings.Contains(res.Output, "Что такое we") {
		t.Fatalf("default ru list = %s", res.Output)
	}
	res = callHandbook(t, `{"action":"LIST","lang":"ru"}`)
	if res.IsError || !strings.Contains(res.Output, "Что такое we") {
		t.Fatalf("upper LIST ru = %s", res.Output)
	}
	// Guard resource for the pathless read-only tool.
	if got := CallResource("handbook", json.RawMessage(`{"action":"list"}`)); got != "." {
		t.Errorf("CallResource(handbook) = %q, want .", got)
	}
	if got := handbookSuggestions("en", "redaction"); !strings.Contains(got, "redaction") {
		t.Errorf("handbookSuggestions(redaction) = %q, want a redaction topic", got)
	}
}

// EOF: "handbook_test.go"
