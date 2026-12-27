// File: "html_interchange_test.go"

package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

// semanticJSON converts JSON-compatible data into a comparable tree.
func semanticJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func TestHTMLRoundTripPreservesSession(t *testing.T) {
	sess := &Session{
		Header: Header{
			Type: "header", Version: sessionVersion, ID: "html-roundtrip", Cwd: "/tmp/ws",
			Model: "p/m", Name: "Round <trip>", Created: "2026-12-26T10:00:00Z", Updated: "2026-12-26T10:05:00Z",
		},
		Messages: []llm.Message{
			{Role: "user", Content: "plain </pre><script>alert(1)</script> & \"quotes\""},
			{Role: "assistant", Content: []llm.ContentBlock{
				{Type: "thinking", Thinking: "think\nline", Signature: "sig-1"},
				{Type: "text", Text: "hello <world>"},
				{Type: "tool_use", ID: "call_1", Name: "read", Input: json.RawMessage(`{"path":"a.go","offset":1,"nested":{"x":[1,true,null,"a&b"]}}`)},
			}},
			{Role: "user", Content: []llm.ContentBlock{
				{Type: "tool_result", ToolUseID: "call_1", Content: "file\ncontent <tag>", IsError: true},
			}},
			{Role: "assistant", Content: nil},
			{Role: "assistant", Content: []llm.ContentBlock{}},
		},
		Custom: []CustomEntry{
			{Type: "custom", CustomType: "web-tools-state", Data: json.RawMessage(`{"enabled":true}`)},
			{Type: "custom", CustomType: "label", Data: json.RawMessage(`{"index":2,"label":"task"}`), Index: 2},
			{Type: "custom", CustomType: "ext-state:todo", Data: json.RawMessage(`{"todos":[{"done":false,"text":"x"}]}`), Index: 3, Deleted: true},
		},
	}
	var out strings.Builder
	if err := ExportHTML(sess, &out); err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	doc := out.String()
	if !strings.Contains(doc, `<pre id="we-session-data" hidden>`) {
		t.Fatalf("HTML missing hidden payload element")
	}
	if strings.Contains(doc, "<script") {
		t.Fatalf("HTML contains an unescaped script tag")
	}
	got, err := ParseHTML([]byte(doc))
	if err != nil {
		t.Fatalf("ParseHTML: %v", err)
	}
	if !reflect.DeepEqual(semanticJSON(t, sess), semanticJSON(t, got)) {
		t.Fatalf("round-trip mismatch:\nwant %+v\ngot  %+v", sess, got)
	}
}

func TestHTMLExportOmitsImageDataAndImportFailsClosed(t *testing.T) {
	sess := &Session{
		Header: Header{Type: "header", Version: sessionVersion, ID: "html-images", Cwd: "/tmp"},
		Messages: []llm.Message{{
			Role: "user",
			Content: []llm.ContentBlock{
				{Type: "text", Text: "see image"},
				{Type: "image", MediaType: "image/png", Data: "UE5HREFUQQ=="},
			},
		}},
	}
	var out strings.Builder
	if err := ExportHTML(sess, &out); err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	doc := out.String()
	if strings.Contains(doc, "UE5HREFUQQ==") {
		t.Fatalf("HTML embedded image base64 data")
	}
	if !strings.Contains(doc, `"images-omitted":true`) {
		t.Fatalf("HTML payload did not mark omitted images: %s", doc)
	}
	if _, err := ParseHTML([]byte(doc)); err == nil || !strings.Contains(err.Error(), "omits image data") {
		t.Fatalf("ParseHTML image error = %v, want omission error", err)
	}

	// A tampered payload that drops images_omitted but leaves an image without data fails closed.
	payload := `{"format":"we-session","version":1,"header":{"type":"header","version":1,"id":"x"},"messages":[{"role":"user","content":[{"type":"image","media_type":"image/png"}]}]}`
	htmlDoc := `<pre id="we-session-data" hidden>` + payload + `</pre>`
	if _, err := ParseHTML([]byte(htmlDoc)); err == nil || !strings.Contains(err.Error(), "image block has no data") {
		t.Fatalf("ParseHTML data-less image error = %v", err)
	}
}

func TestParseHTMLTolerantOfResavedMarkup(t *testing.T) {
	sess := &Session{
		Header:   Header{Type: "header", Version: sessionVersion, ID: "resaved", Cwd: "/tmp"},
		Messages: []llm.Message{{Role: "user", Content: "hello & <world>"}},
	}
	var out strings.Builder
	if err := ExportHTML(sess, &out); err != nil {
		t.Fatal(err)
	}
	doc := out.String()
	doc = strings.Replace(doc, `<pre id="we-session-data" hidden>`, "<PRE class=\"x\" id='we-session-data' hidden>", 1)
	idx := strings.LastIndex(doc, "</pre>")
	if idx < 0 {
		t.Fatal("missing payload closing tag")
	}
	doc = doc[:idx] + "\n  </PRE  >\n" + doc[idx+len("</pre>"):]
	got, err := ParseHTML([]byte(doc))
	if err != nil {
		t.Fatalf("ParseHTML resaved: %v", err)
	}
	if !reflect.DeepEqual(semanticJSON(t, sess), semanticJSON(t, got)) {
		t.Fatalf("resaved round-trip mismatch: want %+v got %+v", sess, got)
	}
}

func TestParseHTMLErrors(t *testing.T) {
	validPayload := `{"format":"we-session","version":1,"header":{"type":"header","version":1,"id":"s1","cwd":"/tmp"},"messages":[]}`
	wrap := func(payload string) string {
		return `<pre id="we-session-data" hidden>` + payload + `</pre>`
	}
	cases := []struct {
		name string
		data string
		want string
	}{
		{name: "empty file", data: "", want: "empty HTML file"},
		{name: "missing payload", data: "<html><body>no payload</body></html>", want: "payload not found"},
		{name: "multiple payloads", data: wrap(validPayload) + wrap(validPayload), want: "multiple HTML"},
		{name: "unclosed payload", data: `<pre id="we-session-data" hidden>` + validPayload, want: "not closed"},
		{name: "empty payload", data: `<pre id="we-session-data" hidden> </pre>`, want: "empty HTML session payload"},
		{name: "invalid JSON", data: wrap(`{`), want: "decode HTML payload"},
		{name: "trailing JSON", data: wrap(validPayload + ` {}`), want: "trailing JSON data"},
		{name: "wrong format", data: wrap(`{"format":"other","version":1,"header":{"type":"header","version":1}}`), want: "payload format"},
		{name: "unsupported version", data: wrap(`{"format":"we-session","version":2,"header":{"type":"header","version":1}}`), want: "unsupported HTML payload version"},
		{name: "unknown top field", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"extra":1}`), want: "decode HTML payload"},
		{name: "invalid header type", data: wrap(`{"format":"we-session","version":1,"header":{"type":"other","version":1}}`), want: "invalid HTML payload header"},
		{name: "unsupported header version", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":9}}`), want: "unsupported HTML header version"},
		{name: "unknown header field", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1,"extra":1}}`), want: "decode HTML payload"},
		{name: "images omitted flag", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"images_omitted":true}`), want: "omits image data"},
		{name: "unknown message field", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"messages":[{"role":"user","content":"hi","extra":1}]}`), want: "decode HTML message"},
		{name: "missing role", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"messages":[{"content":"hi"}]}`), want: "missing role"},
		{name: "invalid block", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"messages":[{"role":"user","content":[42]}]}`), want: "decode HTML message"},
		{name: "unknown block field", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"messages":[{"role":"user","content":[{"type":"text","text":"x","extra":1}]}]}`), want: "decode HTML message"},
		{name: "missing block type", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"messages":[{"role":"user","content":[{"text":"x"}]}]}`), want: "missing type"},
		{name: "invalid content value", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"messages":[{"role":"user","content":tru}]}`), want: "decode HTML payload"},
		{name: "missing customType", data: wrap(`{"format":"we-session","version":1,"header":{"type":"header","version":1},"custom":[{"type":"custom","data":1}]}`), want: "missing custom-type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseHTML([]byte(tc.data))
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ParseHTML = %+v, %v; want nil and error containing %q", got, err, tc.want)
			}
		})
	}
	if _, err := parseHTMLWithLimit([]byte(wrap(validPayload)), 10); err == nil || !strings.Contains(err.Error(), "exceeds 10 bytes") {
		t.Fatalf("limit error = %v, want size limit", err)
	}
}

func TestFileStoreImportFormatHTMLAndAutoDetect(t *testing.T) {
	ctx := context.Background()
	src := NewFileStore(t.TempDir())
	sess := &Session{
		Header: Header{ID: "fmt-html", Cwd: "/ws", Model: "m1", Name: "Format"},
		Messages: []llm.Message{
			{Role: "user", Content: "hi"},
			{Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: "hello"}}},
		},
	}
	if err := sess.SetWebToolsEnabled(true); err != nil {
		t.Fatal(err)
	}
	if err := src.Save(ctx, sess); err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(t.TempDir(), "session.html")
	writeHTMLExportFile(t, sess, htmlPath)
	// Unknown extension with HTML content is auto-detected by content sniffing.
	oddPath := filepath.Join(t.TempDir(), "session.data")
	if err := os.WriteFile(oddPath, []byte(mustReadFile(t, htmlPath)), 0o600); err != nil {
		t.Fatal(err)
	}

	dst := NewFileStore(t.TempDir())
	imported, err := dst.Import(ctx, htmlPath, false)
	if err != nil || imported.Header.ID != "fmt-html" || len(imported.Messages) != 2 || !imported.WebToolsEnabled() {
		t.Fatalf("Import HTML = %+v, %v", imported, err)
	}
	loaded, err := dst.LoadFile(ctx, htmlPath)
	if err != nil {
		t.Fatalf("LoadFile HTML: %v", err)
	}
	// Save refreshes Header.Updated during import; compare the rest semantically.
	imported.Header.Updated = loaded.Header.Updated
	if !reflect.DeepEqual(semanticJSON(t, imported), semanticJSON(t, loaded)) {
		t.Fatalf("LoadFile HTML = %+v, want %+v", loaded, imported)
	}
	// Existing ID gets a new one unless overwrite is requested.
	again, err := dst.Import(ctx, oddPath, false)
	if err != nil || again.Header.ID == "fmt-html" {
		t.Fatalf("Import duplicate ID = %+v, %v", again, err)
	}
	over, err := dst.ImportFormat(ctx, htmlPath, "html", true)
	if err != nil || over.Header.ID != "fmt-html" {
		t.Fatalf("ImportFormat overwrite = %+v, %v", over, err)
	}
	if _, err := dst.ImportFormat(ctx, htmlPath, "yaml", true); err == nil || !strings.Contains(err.Error(), "unknown import format") {
		t.Fatalf("unknown format error = %v", err)
	}
	if _, err := dst.ImportFormat(ctx, htmlPath, "jsonl", true); err == nil {
		t.Fatal("JSONL forced on an HTML file should fail")
	}
	if _, err := dst.ImportFormat(ctx, htmlPath, "auto", true); err != nil {
		t.Fatalf("auto format error = %v", err)
	}
	if _, err := NewFileStore(t.TempDir()).LoadFile(ctx, filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("LoadFile missing path should fail")
	}
}

func TestFileStoreImportHTMLRejectsSymlink(t *testing.T) {
	switch runtime.GOOS {
	case "windows", "plan9", "js", "wasip1":
		t.Skip("platform lacks symlink semantics")
	}
	ctx := context.Background()
	dir := t.TempDir()
	realPath := filepath.Join(dir, "real.html")
	sess := &Session{Header: Header{ID: "sym", Cwd: "/ws"}, Messages: []llm.Message{{Role: "user", Content: "hi"}}}
	var doc strings.Builder
	if err := ExportHTML(sess, &doc); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(realPath, []byte(doc.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, "link.html")
	if err := os.Symlink(realPath, linkPath); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := NewFileStore(t.TempDir()).ImportFormat(ctx, linkPath, "html", true); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink import error = %v", err)
	}
}

// writeHTMLExportFile writes a session HTML export to path for tests.
func writeHTMLExportFile(t *testing.T, sess *Session, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := ExportHTML(sess, f); err != nil {
		t.Fatal(err)
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// EOF: "html_interchange_test.go"
