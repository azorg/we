// File: "http_hardening_test.go"

package llm

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDefaultHTTPClientTimeoutAndSameHostRedirect(t *testing.T) {
	client := defaultHTTPClient(nil)
	if client.Timeout != 90*time.Second {
		t.Fatalf("default timeout = %v, want 90s", client.Timeout)
	}
	if client.CheckRedirect == nil {
		t.Fatalf("default client has no redirect policy")
	}
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		gotKey = r.Header.Get("x-api-key")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/redirect", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("x-api-key", "same-host-secret")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("same-host redirect failed: %v", err)
	}
	_ = resp.Body.Close()
	if gotKey != "same-host-secret" {
		t.Errorf("same-host redirect lost header: %q", gotKey)
	}
}

func TestDefaultHTTPClientRefusesCrossHostRedirect(t *testing.T) {
	crossCalls := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		crossCalls++
		if r.Header.Get("x-api-key") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("credentials leaked to foreign host: %v", r.Header)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	}))
	defer first.Close()
	client := defaultHTTPClient(nil)
	req, _ := http.NewRequest(http.MethodGet, first.URL, nil)
	req.Header.Set("x-api-key", "secret-key")
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatalf("cross-host redirect was allowed")
	}
	if !strings.Contains(err.Error(), "cross-host redirect refused") {
		t.Errorf("cross-host redirect error = %v", err)
	}
	if crossCalls != 0 {
		t.Errorf("foreign host received %d request(s)", crossCalls)
	}
}

func TestDefaultHTTPClientRedirectLimit(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/loop", http.StatusFound)
	}))
	defer srv.Close()
	client := defaultHTTPClient(nil)
	resp, err := client.Get(srv.URL + "/loop")
	if err == nil {
		_ = resp.Body.Close()
		t.Fatalf("redirect loop was not rejected")
	}
	if !strings.Contains(err.Error(), "too many redirects") {
		t.Errorf("redirect loop error = %v", err)
	}
}

func TestDefaultHTTPClientOfflineBlocksRemoteAllowsLoopback(t *testing.T) {
	t.Setenv("WE_OFFLINE", "1")
	client := defaultHTTPClient(nil)
	req, err := http.NewRequest(http.MethodGet, "http://example.invalid/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(req); err == nil || !strings.Contains(err.Error(), "offline mode blocks network request") {
		t.Fatalf("offline remote request error = %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("local"))
	}))
	defer srv.Close()
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("offline loopback request failed: %v", err)
	}
	_ = resp.Body.Close()
}

func TestProviderSpecTimeoutOverride(t *testing.T) {
	c, err := NewClient(ProviderSpec{API: APIOpenAICompletions, APIKey: "k", Timeout: 2 * time.Second}, "m")
	if err != nil {
		t.Fatal(err)
	}
	rc, ok := c.(*RetryClient)
	if !ok {
		t.Fatalf("client type = %T", c)
	}
	oc, ok := rc.Inner.(*OpenAIClient)
	if !ok || oc.HTTPClient == nil || oc.HTTPClient.Timeout != 2*time.Second {
		t.Fatalf("adapter client timeout not applied: %+v", rc.Inner)
	}
}

// EOF: "http_hardening_test.go"
