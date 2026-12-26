// File: "tls_insecure_test.go"

package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newSelfSignedProvider(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-tls","model":"m1","choices":[{"message":{"role":"assistant","content":"tls-ok"},"finish_reason":"stop"}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLLMTransportTLSInsecure(t *testing.T) {
	srv := newSelfSignedProvider(t)
	req := Request{Model: "m1", MaxTokens: 10, Messages: []Message{{Role: "user", Content: "hi"}}}

	// Default: certificate verification stays enabled and the self-signed
	// server is rejected.
	c, err := NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: srv.URL, APIKey: "k", Timeout: 5 * time.Second,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Messages(context.Background(), req); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("self-signed server without tls-insecure: err=%v want certificate error", err)
	}

	// Explicit opt-in: the same request succeeds.
	c, err = NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: srv.URL, APIKey: "k", Timeout: 5 * time.Second,
		TLSInsecure: true,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Messages(context.Background(), req)
	if err != nil {
		t.Fatalf("self-signed server with tls-insecure: %v", err)
	}
	if resp.Text() != "tls-ok" {
		t.Fatalf("response text = %q want tls-ok", resp.Text())
	}

	// A caller-supplied HTTP client is never mutated by tls-insecure.
	custom := &http.Client{Timeout: 5 * time.Second}
	if _, err := NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: srv.URL, APIKey: "k", HTTPClient: custom, TLSInsecure: true,
	}, "m1"); err != nil {
		t.Fatal(err)
	}
	if custom.Transport != nil {
		t.Errorf("custom HTTP client transport mutated: %#v", custom.Transport)
	}
}

func TestInsecureTLSTransportPreservesTransportSettings(t *testing.T) {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatal("default transport is not *http.Transport")
	}
	orig := base.Clone()
	orig.Proxy = http.ProxyFromEnvironment
	orig.TLSClientConfig = nil
	got, ok := insecureTLSTransport(orig).(*http.Transport)
	if !ok {
		t.Fatalf("insecureTLSTransport returned %T", insecureTLSTransport(orig))
	}
	if got.TLSClientConfig == nil || !got.TLSClientConfig.InsecureSkipVerify {
		t.Fatalf("TLSClientConfig.InsecureSkipVerify not set: %+v", got.TLSClientConfig)
	}
	if got.Proxy == nil {
		t.Errorf("proxy function lost")
	}
	if got.ResponseHeaderTimeout != orig.ResponseHeaderTimeout || got.TLSHandshakeTimeout != orig.TLSHandshakeTimeout {
		t.Errorf("timeouts changed: %+v", got)
	}
	if orig.TLSClientConfig != nil && orig.TLSClientConfig.InsecureSkipVerify {
		t.Errorf("source transport mutated")
	}
	// The source transport keeps verification enabled.
	if orig.TLSClientConfig != nil && orig.TLSClientConfig.InsecureSkipVerify {
		t.Errorf("original transport disabled verification")
	}
}

// EOF: "tls_insecure_test.go"
