// File: "eval_test.go"

package mcpbrowser

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	for _, u := range []string{"https://example.com/", "http://example.com/a?b=1", "about:blank", "data:text/html,hi", "file:///tmp/a.html"} {
		if _, err := normalizeURL(u); err != nil {
			t.Errorf("normalizeURL(%q) = %v", u, err)
		}
	}
	for _, u := range []string{"", "javascript:alert(1)", "chrome://settings", "https://", "file://"} {
		if _, err := normalizeURL(u); err == nil {
			t.Errorf("normalizeURL(%q) unexpectedly succeeded", u)
		}
	}
}

func TestFormatEvalValue(t *testing.T) {
	if got := formatEvalValue(json.RawMessage(`"hello"`)); got != "hello" {
		t.Errorf("string = %q", got)
	}
	if got := formatEvalValue(json.RawMessage(`{"a":1}`)); got != `{"a":1}` {
		t.Errorf("object = %q", got)
	}
	if got := formatEvalValue(nil); got != "null" {
		t.Errorf("nil = %q", got)
	}
}

func TestEvalEnvelopeRoundTrip(t *testing.T) {
	raw, err := EvalEnvelope(`{"ok":true,"value":{"title":"Example","n":2}}`)
	if err != nil || string(raw) != `{"title":"Example","n":2}` {
		t.Fatalf("value = %s err=%v", raw, err)
	}
	if _, err := EvalEnvelope(`{"ok":false,"error":"boom: 1"}`); err == nil || !strings.Contains(err.Error(), "boom: 1") {
		t.Fatalf("error envelope = %v", err)
	}
	if _, err := EvalEnvelope(`not json`); err == nil {
		t.Fatal("invalid envelope unexpectedly succeeded")
	}
}

func TestEvalScriptWrapsExpression(t *testing.T) {
	script := EvalScript("1+1")
	if !strings.Contains(script, "const __v = await (1+1)") || !strings.Contains(script, "JSON.stringify({ok:true") {
		t.Fatalf("script = %q", script)
	}
}

// EOF: "eval_test.go"
