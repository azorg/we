// File: "text_tool_calls_test.go"

package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestCoerceTextualParameter(t *testing.T) {
	cases := []struct {
		raw  string
		typ  string
		want any
	}{
		{"42", "integer", int64(42)},
		{"1.5", "number", 1.5},
		{"true", "boolean", true},
		{`{"a":1}`, "object", map[string]any{"a": float64(1)}},
		{`[1,2]`, "array", []any{float64(1), float64(2)}},
		{"  keep spaces  ", "string", "  keep spaces  "},
		{"123", "", "123"},
	}
	for _, tc := range cases {
		got, err := coerceTextualParameter(tc.raw, tc.typ)
		if err != nil {
			t.Fatalf("coerce(%q,%q): %v", tc.raw, tc.typ, err)
		}
		if !jsonEqual(got, tc.want) {
			t.Errorf("coerce(%q,%q) = %#v, want %#v", tc.raw, tc.typ, got, tc.want)
		}
	}
	for _, tc := range []struct{ raw, typ string }{
		{"x", "integer"}, {"x", "number"}, {"x", "boolean"}, {"{", "object"}, {"[", "array"},
	} {
		if _, err := coerceTextualParameter(tc.raw, tc.typ); err == nil {
			t.Errorf("coerce(%q,%q) succeeded, want error", tc.raw, tc.typ)
		}
	}
}

func jsonEqual(a, b any) bool {
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	return string(aj) == string(bj)
}

func normalizeBoundaryResponse(t *testing.T, resp *llm.Response) *llm.Response {
	t.Helper()
	if err := llm.NormalizeTextualToolCalls(resp); err != nil {
		t.Fatalf("llm.NormalizeTextualToolCalls: %v", err)
	}
	return resp
}

func TestRunRecoversTextualToolCalls(t *testing.T) {
	dir := t.TempDir()
	envelope := "\n\n<tool_calls>\n" +
		`<tool_invoke name="write">` + "\n" +
		`<parameter name="path">a.txt</parameter>` + "\n" +
		`<parameter name="content">hello &amp; &lt;world&gt;</parameter>` + "\n" +
		"</tool_invoke>\n" +
		`<tool_invoke name="write">` + "\n" +
		`<parameter name="path">b.txt</parameter>` + "\n" +
		`<parameter name="content">second</parameter>` + "\n" +
		"</tool_invoke>\n" +
		"</tool_calls>\n"
	first := normalizeBoundaryResponse(t, &llm.Response{
		Content:    []llm.ContentBlock{{Type: "text", Text: envelope}},
		StopReason: "end_turn",
		Usage:      map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
	})
	fc := &fakeClient{responses: []*llm.Response{
		first,
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}, Usage: map[string]any{"input_tokens": 4, "output_tokens": 1, "total_tokens": 5}},
	}}
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "do task")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done", res.Text, err)
	}
	for path, want := range map[string]string{"a.txt": "hello & <world>", "b.txt": "second"} {
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q err=%v, want %q", path, data, err, want)
		}
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("provider requests = %d, want 2", len(fc.reqs))
	}
	msgs := fc.reqs[1].Messages
	if len(msgs) != 3 || msgs[1].Role != "assistant" || msgs[2].Role != "user" {
		t.Fatalf("replay messages = %+v, want user, assistant, tool results", msgs)
	}
	blocks, ok := msgs[1].Content.([]llm.ContentBlock)
	if !ok || len(blocks) != 2 {
		t.Fatalf("replayed assistant blocks = %+v", msgs[1].Content)
	}
	seenIDs := map[string]bool{}
	for i, b := range blocks {
		if b.Type != "tool_use" || b.Name != "write" || b.ID == "" || !json.Valid(b.Input) {
			t.Fatalf("replayed block %d = %+v", i, b)
		}
		if seenIDs[b.ID] {
			t.Errorf("duplicate recovered tool id %q", b.ID)
		}
		seenIDs[b.ID] = true
	}
	results, ok := msgs[2].Content.([]llm.ContentBlock)
	if !ok || len(results) != 2 {
		t.Fatalf("tool results = %+v", msgs[2].Content)
	}
	for i, r := range results {
		if r.Type != "tool_result" || r.ToolUseID != blocks[i].ID || r.IsError {
			t.Errorf("tool result %d = %+v, want id %q", i, r, blocks[i].ID)
		}
	}
	turnEnds := 0
	for _, ev := range events {
		if ev.Type == EventTurnEnd {
			turnEnds++
			if strings.Contains(ev.Delta, "<tool_calls") {
				t.Errorf("raw textual envelope committed as assistant text: %q", ev.Delta)
			}
		}
	}
	if turnEnds != 2 {
		t.Errorf("turn_end events = %d, want 2 (normalized tool turn + final answer)", turnEnds)
	}
}

func TestRunRawTextualToolCallIsNotSilentlyFinal(t *testing.T) {
	dir := t.TempDir()
	raw := `<tool_calls><tool_invoke name="write"><parameter name="path">out.txt</parameter><parameter name="content">x</parameter></tool_invoke></tool_calls>`
	fc := &fakeClient{responses: []*llm.Response{{
		Content:    []llm.ContentBlock{{Type: "text", Text: raw}},
		StopReason: "end_turn",
	}}}
	_, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
	}, "write file")
	if err == nil || !strings.Contains(err.Error(), "textual tool-call markup") || !strings.Contains(err.Error(), "not executed") {
		t.Fatalf("raw envelope err = %v, want explicit not-executed error", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "out.txt")); !os.IsNotExist(statErr) {
		t.Errorf("raw textual tool call was executed: stat err=%v", statErr)
	}
}

func TestRunMalformedTextualToolCallIsExplicitError(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{
		Content:    []llm.ContentBlock{{Type: "text", Text: `<tool_calls><tool_invoke name="write"><parameter name="path">out.txt</parameter><parameter name="content">x</parameter></tool_invoke>`}},
		StopReason: "end_turn",
		Usage:      map[string]any{"input_tokens": 7, "output_tokens": 3, "total_tokens": 10},
	}}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
	}, "write file")
	if err == nil || !strings.Contains(err.Error(), "textual tool-call markup") || !strings.Contains(err.Error(), "not executed") {
		t.Fatalf("err = %v, want explicit textual tool-call error", err)
	}
	if len(fc.reqs) != 1 {
		t.Errorf("provider requests = %d, want 1", len(fc.reqs))
	}
	if _, statErr := os.Stat(filepath.Join(dir, "out.txt")); !os.IsNotExist(statErr) {
		t.Errorf("malformed textual tool call was executed: stat err=%v", statErr)
	}
	if res.Usage.TotalTokens != 10 {
		t.Errorf("usage = %+v, want preserved total 10", res.Usage)
	}
	if len(res.Messages) == 0 || res.Messages[len(res.Messages)-1].Role != "user" {
		t.Errorf("partial history not preserved: %+v", res.Messages)
	}
}

func TestRunRecoversDSMLTextualToolCalls(t *testing.T) {
	dir := t.TempDir()
	envelope := "\n\n<｜DSML｜ calls>\n" +
		`<｜DSML｜ invoke name="write">` + "\n" +
		`<｜DSML｜ parameter name="path" string="true">a.txt</｜DSML｜ parameter>` + "\n" +
		`<｜DSML｜ parameter name="content" string="true">hello & <world></｜DSML｜ parameter>` + "\n" +
		`</｜DSML｜ invoke>` + "\n" +
		`<｜DSML｜ invoke name="write"><｜DSML｜ parameter name="path" string="true">b.txt</｜DSML｜ parameter><｜DSML｜ parameter name="content" string="true">second</｜DSML｜ parameter></｜DSML｜ invoke>` + "\n" +
		`</｜DSML｜ calls>` + "\n"
	first := normalizeBoundaryResponse(t, &llm.Response{
		Content:    []llm.ContentBlock{{Type: "text", Text: envelope}},
		StopReason: "end_turn",
		Usage:      map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
	})
	fc := &fakeClient{responses: []*llm.Response{
		first,
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}, Usage: map[string]any{"input_tokens": 4, "output_tokens": 1, "total_tokens": 5}},
	}}
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "do task")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done", res.Text, err)
	}
	for path, want := range map[string]string{"a.txt": "hello & <world>", "b.txt": "second"} {
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q err=%v, want %q", path, data, err, want)
		}
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("provider requests = %d, want 2", len(fc.reqs))
	}
	msgs := fc.reqs[1].Messages
	if len(msgs) != 3 || msgs[1].Role != "assistant" || msgs[2].Role != "user" {
		t.Fatalf("replay messages = %+v, want user, assistant, tool results", msgs)
	}
	blocks, ok := msgs[1].Content.([]llm.ContentBlock)
	if !ok || len(blocks) != 2 {
		t.Fatalf("replayed assistant blocks = %+v", msgs[1].Content)
	}
	for i, b := range blocks {
		if b.Type != "tool_use" || b.Name != "write" || b.ID == "" || !json.Valid(b.Input) {
			t.Fatalf("replayed block %d = %+v", i, b)
		}
	}
	results, ok := msgs[2].Content.([]llm.ContentBlock)
	if !ok || len(results) != 2 {
		t.Fatalf("tool results = %+v", msgs[2].Content)
	}
	for i, r := range results {
		if r.Type != "tool_result" || r.ToolUseID != blocks[i].ID || r.IsError {
			t.Errorf("tool result %d = %+v, want id %q", i, r, blocks[i].ID)
		}
	}
	for _, ev := range events {
		if ev.Type == EventTurnEnd && strings.Contains(ev.Delta, "DSML") {
			t.Errorf("raw DSML envelope committed as assistant text: %q", ev.Delta)
		}
	}
}

func TestRunMalformedDSMLTextualToolCallIsExplicitError(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{
		Content:    []llm.ContentBlock{{Type: "text", Text: `<｜DSML｜ calls><｜DSML｜ invoke name="write"><｜DSML｜ parameter name="path" string="true">out.txt</｜DSML｜ parameter><｜DSML｜ parameter name="content" string="true">x</｜DSML｜ parameter></｜DSML｜ invoke>`}},
		StopReason: "end_turn",
		Usage:      map[string]any{"input_tokens": 7, "output_tokens": 3, "total_tokens": 10},
	}}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
	}, "write file")
	if err == nil || !strings.Contains(err.Error(), "textual tool-call markup") || !strings.Contains(err.Error(), "not executed") {
		t.Fatalf("err = %v, want explicit textual tool-call error", err)
	}
	if len(fc.reqs) != 1 {
		t.Errorf("provider requests = %d, want 1", len(fc.reqs))
	}
	if _, statErr := os.Stat(filepath.Join(dir, "out.txt")); !os.IsNotExist(statErr) {
		t.Errorf("malformed DSML tool call was executed: stat err=%v", statErr)
	}
	if res.Usage.TotalTokens != 10 {
		t.Errorf("usage = %+v, want preserved total 10", res.Usage)
	}
	if len(res.Messages) == 0 || res.Messages[len(res.Messages)-1].Role != "user" {
		t.Errorf("partial history not preserved: %+v", res.Messages)
	}
}

func TestRunCoercesTextualToolCallParameters(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lines.txt"), []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw := `<tool_calls><tool_invoke name="read"><parameter name="path">lines.txt</parameter><parameter name="offset">2</parameter><parameter name="limit">1</parameter></tool_invoke></tool_calls>`
	first := normalizeBoundaryResponse(t, &llm.Response{
		Content: []llm.ContentBlock{{Type: "text", Text: raw}},
	})
	fc := &fakeClient{responses: []*llm.Response{
		first,
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
	}, "read lines")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done", res.Text, err)
	}
	if len(fc.reqs) < 2 {
		t.Fatalf("requests = %d, want >=2", len(fc.reqs))
	}
	msgs := fc.reqs[1].Messages
	blocks, ok := msgs[1].Content.([]llm.ContentBlock)
	if !ok || len(blocks) != 1 {
		t.Fatalf("assistant blocks = %+v", msgs[1].Content)
	}
	var args map[string]any
	if err := json.Unmarshal(blocks[0].Input, &args); err != nil {
		t.Fatalf("decode coerced input: %v (%s)", err, blocks[0].Input)
	}
	if args["offset"] != float64(2) || args["limit"] != float64(1) {
		t.Errorf("coerced args = %#v, want numeric offset/limit", args)
	}
	results, ok := msgs[2].Content.([]llm.ContentBlock)
	if !ok || len(results) != 1 || results[0].IsError || !strings.Contains(results[0].Content, "two") {
		t.Errorf("read tool result = %+v, want line two", msgs[2].Content)
	}
}

func TestRunTextualToolCallCoercionErrorIsExplicit(t *testing.T) {
	dir := t.TempDir()
	first := normalizeBoundaryResponse(t, &llm.Response{
		Content: []llm.ContentBlock{{Type: "text", Text: `<tool_calls><tool_invoke name="read"><parameter name="path">x.txt</parameter><parameter name="offset">bad</parameter></tool_invoke></tool_calls>`}},
	})
	fc := &fakeClient{responses: []*llm.Response{first}}
	_, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
	}, "read x")
	if err == nil || !strings.Contains(err.Error(), "expected integer") || !strings.Contains(err.Error(), "not executed") {
		t.Fatalf("err = %v, want explicit coercion error", err)
	}
	if len(fc.reqs) != 1 {
		t.Errorf("provider requests = %d, want 1", len(fc.reqs))
	}
}

func TestRunTextualToolCallRespectsPermissions(t *testing.T) {
	dir := t.TempDir()
	first := normalizeBoundaryResponse(t, &llm.Response{
		Content: []llm.ContentBlock{{Type: "text", Text: `<tool_calls><tool_invoke name="write"><parameter name="path">denied.txt</parameter><parameter name="content">x</parameter></tool_invoke></tool_calls>`}},
	})
	fc := &fakeClient{responses: []*llm.Response{
		first,
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionChat, Client: fc,
	}, "write file")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done", res.Text, err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "denied.txt")); !os.IsNotExist(statErr) {
		t.Errorf("textual tool call bypassed permissions: stat err=%v", statErr)
	}
	msgs := fc.reqs[1].Messages
	results, ok := msgs[2].Content.([]llm.ContentBlock)
	if !ok || len(results) != 1 || !results[0].IsError {
		t.Errorf("tool result = %+v, want permission error result", msgs[2].Content)
	}
}

// EOF: "text_tool_calls_test.go"
