// File: "html_test.go"

package session

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestExportHTMLEscapesTranscript(t *testing.T) {
	sess := &Session{
		Header: Header{ID: "example", Name: "Review <draft>", Cwd: "a&b"},
		Messages: []llm.Message{
			{Role: "user", Content: "<script>alert(1)</script>"},
			{Role: "assistant", Content: []llm.ContentBlock{
				{Type: "text", Text: "Review & verify"},
				{Type: "thinking", Thinking: "check <input>"},
				{Type: "tool_use", Name: "read", Input: json.RawMessage(`{"path":"a&b"}`)},
				{Type: "image", MediaType: "image/png", Data: "IMAGE_PAYLOAD"},
				{Type: "extension"},
			}},
			{Role: "tool<result>", Content: []llm.ContentBlock{
				{Type: "tool_result", IsError: true, Content: "missing <file>"},
			}},
			{Role: "assistant", Content: map[string]string{"detail": "<fallback>"}},
			{Role: "user", Content: nil},
		},
	}
	if err := sess.SetRunOutcome(map[string]any{
		"reason": "failed", "error": "bad <input>", "steps": 2, "tool_calls": 1, "retries": 0,
	}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := ExportHTML(sess, &out); err != nil {
		t.Fatal(err)
	}
	doc := out.String()
	for _, want := range []string{
		"<title>we session: Review &lt;draft&gt;</title>",
		"<div>cwd: a&amp;b</div>",
		"<div>outcome: failed (steps=2, tool_calls=1, retries=0): bad &lt;input&gt;</div>",
		`<div class="msg user"><div class="role">user</div><pre>&lt;script&gt;alert(1)&lt;/script&gt;</pre>`,
		`<div class="msg assistant"><div class="role">assistant</div><pre>Review &amp; verify`,
		"[thinking]\ncheck &lt;input&gt;",
		"[tool_use read] {&#34;path&#34;:&#34;a&amp;b&#34;}",
		"[image image/png]",
		"{&#34;type&#34;:&#34;extension&#34;}",
		"<div class=\"msg tool\"><div class=\"role\">tool&lt;result&gt;</div><pre>[tool_result error]\nmissing &lt;file&gt;</pre>",
		`<pre>{&#34;detail&#34;:&#34;\u003cfallback\u003e&#34;}</pre>`,
		`<div class="msg user"><div class="role">user</div><pre></pre>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	for _, forbidden := range []string{"<script", "IMAGE_PAYLOAD"} {
		if strings.Contains(doc, forbidden) {
			t.Errorf("HTML contains %q", forbidden)
		}
	}
}

func TestExportHTMLTitleFallback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header Header
		title  string
	}{
		{name: "session ID", header: Header{Name: " \t", ID: "A&B"}, title: "A&amp;B"},
		{name: "no ID", title: "we session"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sess := &Session{Header: tc.header}
			if err := sess.SetRunOutcome("not an outcome object"); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := ExportHTML(sess, &out); err != nil {
				t.Fatal(err)
			}
			if doc := out.String(); !strings.Contains(doc, "<title>we session: "+tc.title+"</title>") || strings.Contains(doc, "<div>outcome:") {
				t.Errorf("unexpected HTML for title %q: %s", tc.title, doc)
			}
		})
	}
}

func TestExportHTMLRejectsNilSessionAndPropagatesWriteError(t *testing.T) {
	var out strings.Builder
	if err := ExportHTML(nil, &out); err == nil || out.Len() != 0 {
		t.Errorf("ExportHTML(nil) wrote %q, err=%v; want error and no output", out.String(), err)
	}
	want := errors.New("transcript writer failed")
	if err := ExportHTML(&Session{}, failingHTMLWriter{err: want}); !errors.Is(err, want) {
		t.Errorf("ExportHTML error = %v, want %v", err, want)
	}
}

type failingHTMLWriter struct{ err error }

func (w failingHTMLWriter) Write([]byte) (int, error) { return 0, w.err }

// EOF: "html_test.go"
