// File: "web_test.go"

package tools

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBuiltinsIncludeOptionalWebTools(t *testing.T) {
	all := NewBuiltins()
	for _, name := range []string{WebSearchToolName, WebFetchToolName} {
		if _, ok := all.Get(name); !ok {
			t.Errorf("NewBuiltins missing %s", name)
		}
	}
	def := NewDefaultBuiltins()
	for _, name := range []string{WebSearchToolName, WebFetchToolName} {
		if _, ok := def.Get(name); ok {
			t.Errorf("NewDefaultBuiltins must not include optional %s", name)
		}
	}
	if _, ok := def.Get("read"); !ok {
		t.Errorf("NewDefaultBuiltins missing read")
	}
}

func TestWebFetchToPrivateAddressRefusedByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><head><title>Local</title></head><body><p>hello local</p></body></html>"))
	}))
	defer srv.Close()
	reg := NewBuiltins()
	ctx := context.Background()
	res, err := reg.Execute(ctx, t.TempDir(), WebFetchToolName, json.RawMessage(`{"url":"`+srv.URL+`"}`))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "private address") {
		t.Fatalf("default private fetch = %+v, want private refusal", res)
	}
	// Explicit per-call opt-in allows a local test server.
	allowCtx := WithWebAllowPrivate(ctx, true)
	res, err = reg.Execute(allowCtx, t.TempDir(), WebFetchToolName, json.RawMessage(`{"url":"`+srv.URL+`"}`))
	if err != nil {
		t.Fatalf("execute allow private: %v", err)
	}
	if res.IsError || !strings.Contains(res.Output, "Title: Local") || !strings.Contains(res.Output, "hello local") {
		t.Fatalf("allowed local fetch = %+v", res)
	}
}

func TestWebFetchRejectsSchemeBinaryAndCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.4"))
	}))
	defer srv.Close()
	reg := NewBuiltins()
	ctx := WithWebAllowPrivate(context.Background(), true)
	for _, raw := range []string{
		`{"url":"file:///etc/passwd"}`,
		`{"url":"ftp://example.com/file"}`,
		`{"url":"http://user:secret@example.com/"}`,
	} {
		res, err := reg.Execute(ctx, t.TempDir(), WebFetchToolName, json.RawMessage(raw))
		if err != nil {
			t.Fatalf("execute %s: %v", raw, err)
		}
		if !res.IsError {
			t.Errorf("expected error for %s: %+v", raw, res)
		}
		if strings.Contains(res.Output, "secret") {
			t.Errorf("credentials leaked in error: %q", res.Output)
		}
	}
	// Private opt-in should not bypass scheme/content checks.
	res, _ := reg.Execute(ctx, t.TempDir(), WebFetchToolName, json.RawMessage(`{"url":"`+srv.URL+`"}`))
	if !res.IsError || !strings.Contains(res.Output, "unsupported content-type") {
		t.Fatalf("binary fetch = %+v, want unsupported content-type", res)
	}
}

func TestWebFetchTruncatesAndExtractsText(t *testing.T) {
	long := strings.Repeat("word ", 2000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><head><title>Doc &amp; Title</title><script>bad()</script></head><body><p>" + long + "</p></body></html>"))
	}))
	defer srv.Close()
	reg := NewBuiltins()
	ctx := WithWebAllowPrivate(context.Background(), true)
	raw, _ := json.Marshal(map[string]any{"url": srv.URL, "max_chars": 500})
	res, err := reg.Execute(ctx, t.TempDir(), WebFetchToolName, raw)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.IsError || !strings.Contains(res.Output, "Title: Doc & Title") || !strings.Contains(res.Output, "(truncated)") {
		t.Fatalf("truncated fetch = %+v", res)
	}
	if strings.Contains(res.Output, "bad()") {
		t.Errorf("script content not stripped: %q", res.Output)
	}
}

func TestWebFetchOfflineAndTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		_, _ = w.Write([]byte("late"))
	}))
	defer srv.Close()
	reg := NewBuiltins()
	t.Run("offline", func(t *testing.T) {
		t.Setenv("WE_OFFLINE", "1")
		res, _ := reg.Execute(context.Background(), t.TempDir(), WebFetchToolName, json.RawMessage(`{"url":"https://example.com/"}`))
		if !res.IsError || !strings.Contains(strings.ToLower(res.Output), "offline") {
			t.Fatalf("offline fetch = %+v", res)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		t.Setenv("WE_OFFLINE", "")
		t.Setenv("WE_WEB_TIMEOUT_MS", "50")
		res, _ := reg.Execute(WithWebAllowPrivate(context.Background(), true), t.TempDir(), WebFetchToolName, json.RawMessage(`{"url":"`+srv.URL+`"}`))
		if !res.IsError || !strings.Contains(strings.ToLower(res.Output), "timeout") {
			t.Fatalf("timeout fetch = %+v", res)
		}
	})
}

func TestWebSearchSearXNGAndLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("format") != "json" || r.URL.Query().Get("q") != "golang" {
			t.Errorf("unexpected SearXNG request: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[
			{"title":"Go","url":"https://go.dev/","content":"The Go programming language"},
			{"title":"Docs","url":"https://go.dev/doc/","content":"Go documentation"},
			{"title":"Extra","url":"https://example.org/","content":"extra"}
		]}`))
	}))
	defer srv.Close()
	t.Setenv("WE_WEB_SEARXNG_URL", srv.URL)
	reg := NewBuiltins()
	raw, _ := json.Marshal(map[string]any{"query": "golang", "max_results": 2})
	res, err := reg.Execute(context.Background(), t.TempDir(), WebSearchToolName, raw)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.IsError || !strings.Contains(res.Output, "Search (searxng) for: golang") ||
		!strings.Contains(res.Output, "1. Go") || !strings.Contains(res.Output, "https://go.dev/doc/") {
		t.Fatalf("searxng search = %+v", res)
	}
	if strings.Contains(res.Output, "Extra") {
		t.Errorf("max_results not enforced: %q", res.Output)
	}
}

func TestParseDuckDuckGoHTML(t *testing.T) {
	body := `<html><body>
<a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgo.dev%2F">Go &amp; Home</a>
<a class="result__snippet" href="#">The Go language</a>
<a class="result__a" href="https://example.com/x">Example</a>
</body></html>`
	hits := parseDuckDuckGoHTML(body, 5)
	if len(hits) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[0].Title != "Go & Home" || hits[0].URL != "https://go.dev/" || hits[0].Snippet != "The Go language" {
		t.Errorf("first hit = %+v", hits[0])
	}
	if hits[1].URL != "https://example.com/x" {
		t.Errorf("second hit = %+v", hits[1])
	}
	if got := parseDuckDuckGoHTML(body, 1); len(got) != 1 {
		t.Errorf("limit hits = %+v", got)
	}
}

func TestPrivateWebIPRanges(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "172.16.1.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "fc00::1", "fe80::1"} {
		if !isPrivateWebIP(parseIPForTest(raw)) {
			t.Errorf("%s should be private", raw)
		}
	}
	for _, raw := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		if isPrivateWebIP(parseIPForTest(raw)) {
			t.Errorf("%s should be public", raw)
		}
	}
}

func parseIPForTest(raw string) net.IP {
	return net.ParseIP(raw)
}

// EOF: "web_test.go"
