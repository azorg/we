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

func TestParseTextualToolCallEnvelope(t *testing.T) {
	text := "\n\n<tool_calls>\n" +
		`<tool_invoke name="write">` + "\n" +
		`<parameter name="path">out.txt</parameter>` + "\n" +
		`<parameter name="content">hello &amp; &lt;world&gt; &quot;x&quot; &apos;y&apos;</parameter>` + "\n" +
		"</tool_invoke>\n" +
		`<tool_invoke name="bash"><parameter name="command">echo ok</parameter></tool_invoke>` + "\n" +
		"</tool_calls>\n"
	calls, detected, err := parseTextualToolCallEnvelope(text)
	if err != nil || !detected {
		t.Fatalf("parse = %v detected=%v err=%v", calls, detected, err)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %+v, want 2", calls)
	}
	if calls[0].Name != "write" || calls[0].Params["path"] != "out.txt" ||
		calls[0].Params["content"] != `hello & <world> "x" 'y'` {
		t.Errorf("first call = %+v", calls[0])
	}
	if calls[1].Name != "bash" || calls[1].Params["command"] != "echo ok" {
		t.Errorf("second call = %+v", calls[1])
	}
}

func TestParseTextualToolCallEnvelopeBoundaries(t *testing.T) {
	notEnvelopes := []string{
		"The markup <tool_calls><tool_invoke name=\"bash\"></tool_invoke></tool_calls> is an example.",
		"```xml\n<tool_calls></tool_calls>\n```",
		"ordinary final answer",
	}
	for _, text := range notEnvelopes {
		calls, detected, err := parseTextualToolCallEnvelope(text)
		if detected || err != nil || len(calls) != 0 {
			t.Errorf("ordinary text %q parsed: calls=%v detected=%v err=%v", text, calls, detected, err)
		}
	}

	malformed := []string{
		`<tool_calls><tool_invoke name="bash"><parameter name="command">x</parameter></tool_invoke>`,
		`<tool_calls></tool_calls>`,
		`<tool_calls><tool_invoke><parameter name="x">1</parameter></tool_invoke></tool_calls>`,
		`<tool_calls><tool_invoke name="bash"><parameter name="command">x</parameter></tool_invoke></tool_calls> trailing`,
		`<tool_calls><tool_invoke name="bash"><parameter name="command">x</tool_invoke></tool_calls>`,
		`<tool_calls><tool_invoke name="bash"><parameter name="command">a</parameter><parameter name="command">b</parameter></tool_invoke></tool_calls>`,
		`<function_call name="bash"></function_call>`,
	}
	for _, text := range malformed {
		_, detected, err := parseTextualToolCallEnvelope(text)
		if !detected || err == nil {
			t.Errorf("malformed text %q: detected=%v err=%v, want detected error", text, detected, err)
		}
	}
}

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
	fc := &fakeClient{responses: []*llm.Response{
		{
			Content:    []llm.ContentBlock{{Type: "text", Text: envelope}},
			StopReason: "end_turn",
			Usage:      map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
		},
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
		if strings.Contains(string(b.Input), "<parameter") || strings.Contains(b.ID, "tool_calls") {
			t.Errorf("textual envelope leaked into tool_use block: %+v", b)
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
		t.Errorf("turn_end events = %d, want 2 (empty normalized tool turn + final answer)", turnEnds)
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

func TestParseDSMLTextualToolCallEnvelope(t *testing.T) {
	text := "\n\n<｜DSML｜ calls>\n" +
		`<｜DSML｜ invoke name="write">` + "\n" +
		`<｜DSML｜ parameter name="path" string="true">out.txt</｜DSML｜ parameter>` + "\n" +
		`<｜DSML｜ parameter name="content" string="true">a < b & c</｜DSML｜ parameter>` + "\n" +
		"</｜DSML｜ invoke>\n" +
		`<｜DSML｜ invoke name="bash"><｜DSML｜ parameter name="command" string="true">echo ok</｜DSML｜ parameter></｜DSML｜ invoke>` + "\n" +
		`<｜DSML｜ invoke name="write"><｜DSML｜ parameter name="path" string="true">empty.txt</｜DSML｜ parameter><｜DSML｜ parameter name="content" string="true"/></｜DSML｜ invoke>` + "\n" +
		"</｜DSML｜ calls>\n"
	calls, detected, err := parseTextualToolCallEnvelope(text)
	if err != nil || !detected {
		t.Fatalf("parse = %v detected=%v err=%v", calls, detected, err)
	}
	if len(calls) != 3 {
		t.Fatalf("calls = %+v, want 3", calls)
	}
	if calls[0].Name != "write" || calls[0].Params["path"] != "out.txt" || calls[0].Params["content"] != "a < b & c" {
		t.Errorf("first call = %+v", calls[0])
	}
	if calls[1].Name != "bash" || calls[1].Params["command"] != "echo ok" {
		t.Errorf("second call = %+v", calls[1])
	}
	if calls[2].Name != "write" || calls[2].Params["content"] != "" {
		t.Errorf("self-closing parameter call = %+v", calls[2])
	}

	ascii := "\n<|DSML| calls>\n<|DSML| invoke name=\"bash\">\n" +
		"<|DSML| parameter name=\"command\" string=\"true\">pwd</|DSML| parameter>\n" +
		"</|DSML| invoke>\n</|DSML| calls>"
	calls, detected, err = parseTextualToolCallEnvelope(ascii)
	if err != nil || !detected || len(calls) != 1 || calls[0].Name != "bash" || calls[0].Params["command"] != "pwd" {
		t.Fatalf("ASCII DSML parse = %+v detected=%v err=%v", calls, detected, err)
	}
}

func TestParseDSMLTextualToolCallEnvelopeBoundaries(t *testing.T) {
	notEnvelopes := []string{
		`The markup <｜DSML｜ calls><｜DSML｜ invoke name="bash"></｜DSML｜ invoke></｜DSML｜ calls> is an example.`,
		"```xml\n<｜DSML｜ calls></｜DSML｜ calls>\n```",
		"ordinary final answer",
	}
	for _, text := range notEnvelopes {
		calls, detected, err := parseTextualToolCallEnvelope(text)
		if detected || err != nil || len(calls) != 0 {
			t.Errorf("ordinary text %q parsed: calls=%v detected=%v err=%v", text, calls, detected, err)
		}
	}
	malformed := []string{
		`<｜DSML｜ calls><｜DSML｜ invoke name="bash"><｜DSML｜ parameter name="command">x</｜DSML｜ parameter></｜DSML｜ invoke>`,
		`<｜DSML｜ calls></｜DSML｜ calls>`,
		`<｜DSML｜ calls><｜DSML｜ invoke><｜DSML｜ parameter name="x">1</｜DSML｜ parameter></｜DSML｜ invoke></｜DSML｜ calls>`,
		`<｜DSML｜ calls><｜DSML｜ invoke name="bash"><｜DSML｜ parameter name="command">x</｜DSML｜ parameter></｜DSML｜ invoke></｜DSML｜ calls> trailing`,
		`<｜DSML｜ calls><｜DSML｜ invoke name="bash"><｜DSML｜ parameter name="command">x</｜DSML｜ invoke></｜DSML｜ calls>`,
		`<｜DSML｜ calls><｜DSML｜ invoke name="bash"><｜DSML｜ parameter name="command">a</｜DSML｜ parameter><｜DSML｜ parameter name="command">b</｜DSML｜ parameter></｜DSML｜ invoke></｜DSML｜ calls>`,
		`<｜DSML｜ calls><｜DSML｜ invoke name="bash"><｜DSML｜ parameter name="command">x</｜DSML｜ parameter>`,
	}
	for _, text := range malformed {
		_, detected, err := parseTextualToolCallEnvelope(text)
		if !detected || err == nil {
			t.Errorf("malformed DSML %q: detected=%v err=%v, want detected error", text, detected, err)
		}
	}
}

func TestRunRecoversDSMLTextualToolCalls(t *testing.T) {
	dir := t.TempDir()
	envelope := "\n\n<｜DSML｜ calls>\n" +
		`<｜DSML｜ invoke name="write">` + "\n" +
		`<｜DSML｜ parameter name="path" string="true">a.txt</｜DSML｜ parameter>` + "\n" +
		`<｜DSML｜ parameter name="content" string="true">hello & <world></｜DSML｜ parameter>` + "\n" +
		"</｜DSML｜ invoke>\n" +
		`<｜DSML｜ invoke name="write"><｜DSML｜ parameter name="path" string="true">b.txt</｜DSML｜ parameter><｜DSML｜ parameter name="content" string="true">second</｜DSML｜ parameter></｜DSML｜ invoke>` + "\n" +
		"</｜DSML｜ calls>\n"
	fc := &fakeClient{responses: []*llm.Response{
		{
			Content:    []llm.ContentBlock{{Type: "text", Text: envelope}},
			StopReason: "end_turn",
			Usage:      map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
		},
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
		if strings.Contains(string(b.Input), "DSML") || strings.Contains(b.ID, "DSML") {
			t.Errorf("DSML envelope leaked into tool_use block: %+v", b)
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
		Content:    []llm.ContentBlock{{Type: "text", Text: `<｜DSML｜ calls><｜DSML｜ invoke name="write"><｜DSML｜ parameter name="path">out.txt</｜DSML｜ parameter><｜DSML｜ parameter name="content">x</｜DSML｜ parameter></｜DSML｜ invoke>`}},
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

// EOF: "text_tool_calls_test.go"
