// File: "http_timeout_test.go"

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// requestID returns the JSON-RPC id of a POSTed request.
func requestID(body []byte) string {
	var req struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(body, &req)
	return string(req.ID)
}

// TestHTTPClientSSELongerThanTimeout is the TD-009 regression for BUG 0046
// class: a long text/event-stream response must not be cut by a total client
// timeout; the client bounds the header phase and uses an idle timeout only.
func TestHTTPClientSSELongerThanTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		flusher, _ := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		// Heartbeats keep the stream alive (gap < idle budget) for longer than
		// the client budget (150ms), then the result arrives.
		for i := 0; i < 8; i++ {
			select {
			case <-time.After(50 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
			_, _ = fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
		_, _ = fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":{\"tools\":[{\"name\":\"slow-tool\"}]}}\n\n", requestID(body))
	}))
	defer srv.Close()
	c, err := startHTTPWithTimeout(Server{URL: srv.URL}, 150*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	tools, err := c.ListTools(context.Background())
	if err != nil {
		t.Fatalf("long SSE ListTools: %v (total timeout must not cut a live stream)", err)
	}
	if len(tools) != 1 || tools[0].Name != "slow-tool" {
		t.Fatalf("tools = %+v, want slow-tool", tools)
	}
}

// TestHTTPClientSSEIdleTimeout checks that a stalled stream fails fast with an
// explicit idle timeout error instead of hanging.
func TestHTTPClientSSEIdleTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, _ := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	c, err := startHTTPWithTimeout(Server{URL: srv.URL}, 120*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	start := time.Now()
	_, err = c.ListTools(context.Background())
	if err == nil || !strings.Contains(err.Error(), "stream idle timeout") {
		t.Fatalf("stalled SSE error = %v, want stream idle timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("stalled SSE took %s, want fast fail", elapsed)
	}
}

// TestHTTPClientJSONResponseTimeout checks the total budget for regular JSON
// responses (the body read is bounded by the transport budget).
func TestHTTPClientJSONResponseTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	c, err := startHTTPWithTimeout(Server{URL: srv.URL}, 120*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	start := time.Now()
	_, err = c.ListTools(context.Background())
	if err == nil || !strings.Contains(err.Error(), "response timeout") {
		t.Fatalf("slow JSON body error = %v, want response timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("slow JSON body took %s, want bounded by client budget", elapsed)
	}
}

// TestHTTPClientHeaderTimeout checks that a server that never sends response
// headers fails within the header budget (ResponseHeaderTimeout).
func TestHTTPClientHeaderTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	c, err := startHTTPWithTimeout(Server{URL: srv.URL}, 120*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	start := time.Now()
	_, err = c.ListTools(context.Background())
	if err == nil {
		t.Fatal("header timeout error = nil, want timeout")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("header timeout took %s, want bounded by header budget", elapsed)
	}
}

// EOF: "http_timeout_test.go"
