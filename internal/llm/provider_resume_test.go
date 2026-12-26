// File: "provider_resume_test.go"

package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

func TestProviderResumeRetryAfterStartsAtErrorFrame(t *testing.T) {
	for _, tc := range []struct {
		name, api, frame string
		longCandidate    bool
	}{
		{"OpenAI", APIOpenAICompletions, `{"error":{"type":"overloaded_error","message":"busy"}}`, true},
		{"Google", APIGoogleGenerative, `{"error":{"code":503,"status":"UNAVAILABLE","message":"busy"}}`, true},
		{"Anthropic", APIAnthropicMessages, `{"type":"error","error":{"type":"overloaded_error","message":"busy"}}`, true},
		{"Ollama", APIOllama, `{"error":"busy"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const frameDelay = 5 * time.Second
				headersAt := time.Now()
				hc := &http.Client{Transport: resumeTransport(func(req *http.Request) (*http.Response, error) {
					_ = req.Body.Close()
					body, writer := io.Pipe()
					go func() {
						defer func() { _ = writer.Close() }()
						if tc.api == APIOllama {
							_, _ = io.WriteString(writer, "\n")
						} else {
							_, _ = io.WriteString(writer, ": heartbeat\n\n")
						}
						time.Sleep(frameDelay)
						if tc.api == APIOllama {
							_, _ = fmt.Fprintln(writer, tc.frame)
						} else {
							_, _ = fmt.Fprintf(writer, "data: %s\n\n", tc.frame)
						}
					}()
					return &http.Response{StatusCode: http.StatusOK, Body: body, Header: http.Header{
						"Content-Type": {streamTestContentType(tc.api)}, "Retry-After": {"3"},
					}}, nil
				})}
				client, err := NewClient(ProviderSpec{API: tc.api, APIKey: "test", HTTPClient: hc}, "test")
				if err != nil {
					t.Fatal(err)
				}
				_, err = NewProviderCall(client).Call(t.Context(), Request{Model: "test"}, nil, true)
				observed := headersAt.Add(frameDelay)
				if hints := retryHints(err); hints == nil || !hints.receivedAt.Equal(observed) {
					t.Fatalf("retry hints = %+v, want timestamp %v at error frame (err=%v)", hints, observed, err)
				}
				// Passing the error to a later phase must not restart the wait.
				time.Sleep(time.Second)
				at, blocked := serverRetryAt(err, time.Now())
				if want := observed.Add(3 * time.Second); blocked || !at.Equal(want) {
					t.Fatalf("not-before = %v, blocked = %v, want %v after delayed error frame (err=%v)", at, blocked, want, err)
				}
				if longAt, candidate := ProviderResumeCandidate(err, time.Now()); candidate != tc.longCandidate || candidate && !longAt.Equal(at) {
					t.Fatalf("long not-before = %v, eligible = %v, want eligible = %v (err=%v)", longAt, candidate, tc.longCandidate, err)
				}
			})
		})
	}
}

func TestProviderResumeOpenAIProofAndShortRetry(t *testing.T) {
	for _, tt := range []struct {
		name, prefix string
		calls        int
		resume       bool
	}{
		{"early overload", "", 2, true},
		{"native fragment", `{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{"}}]}}]}`, 2, false},
		{"buffered text", `{"choices":[{"delta":{"content":"<tool_call>"}}]}`, 2, false},
		{"usage", `{"usage":{"prompt_tokens":5}}`, 2, false},
		{"unknown", `not-json`, 2, false},
		{"delivered text", `{"choices":[{"delta":{"content":"visible"}}]}`, 1, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			requests := make(chan struct{}, 3)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests <- struct{}{}
				w.Header().Set("Content-Type", "text/event-stream")
				if tt.prefix != "" {
					_, _ = fmt.Fprintf(w, "data: %s\n\n", tt.prefix)
				}
				_, _ = io.WriteString(w, "data: {\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"}}\n\n")
			}))
			defer server.Close()
			rc := NewRetryClient(&OpenAIClient{BaseURL: server.URL})
			rc.MaxRetries, rc.BaseDelay = 1, time.Nanosecond
			resp, err := rc.MessagesStream(context.Background(), Request{Model: "test"}, nil)
			_, allowed := ProviderResumeCandidate(err, time.Now())
			if err == nil || allowed != tt.resume || len(requests) != tt.calls {
				t.Fatalf("error=%v allowed=%v calls=%d", err, allowed, len(requests))
			}
			if tt.name == "usage" && (resp == nil || len(resp.Usage) == 0) {
				t.Fatal("partial usage lost")
			}
		})
	}
}

func TestProviderResumeLatestServerHint(t *testing.T) {
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name    string
		hdr     http.Header
		wait    time.Duration
		blocked bool
	}{
		{"conflict", http.Header{"Retry-After": {"30"}, "Retry-After-Ms": {"1500"}, "X-Ratelimit-Reset-Requests": {"40s"}}, 40 * time.Second, false},
		{"zero", http.Header{"Retry-After": {"0"}}, 0, false},
		{"past", http.Header{"Retry-After": {now.Add(-time.Minute).Format(http.TimeFormat)}}, 0, false},
		{"date", http.Header{"Retry-After": {now.Add(time.Minute).Format(http.TimeFormat)}}, time.Minute, false},
		{"malformed", http.Header{"Retry-After": {"999999999999999999999x", "5"}}, 5 * time.Second, false},
		{"overflow", http.Header{"Retry-After": {"999999999999999999999"}}, 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			he := &HTTPError{StatusCode: 503}
			parseLimitHeaders(he, tt.hdr, now)
			at, blocked := serverRetryAt(he, now.Add(time.Second))
			if blocked != tt.blocked || !blocked && !at.Equal(now.Add(tt.wait)) {
				t.Fatalf("at=%v blocked=%v", at, blocked)
			}
		})
	}
}

func TestProviderResumeAllAdaptersEarlyStatusAndPartial(t *testing.T) {
	for _, api := range SupportedAPIs() {
		t.Run(api, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if calls.Add(1) == 1 {
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Content-Type", streamTestContentType(api))
				data := ""
				switch api {
				case APIAnthropicMessages:
					data = "data: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"tool_use\",\"id\":\"tool\"}}\n\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"}}\n\n"
				case APIOpenAICompletions:
					data = "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0}]}}]}\n\ndata: {\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"}}\n\n"
				case APIGoogleGenerative:
					data = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"functionCall\":{\"name\":\"tool\"}}]}}]}\n\ndata: {\"error\":{\"status\":\"UNAVAILABLE\",\"message\":\"busy\"}}\n\n"
				case APIOllama:
					data = "{\"message\":{\"tool_calls\":[{\"function\":{\"name\":\"tool\"}}]}}\n{\"error\":\"busy\"}\n"
				}
				_, _ = io.WriteString(w, data)
			}))
			defer srv.Close()
			inner, err := NewClient(ProviderSpec{API: api, BaseURL: srv.URL, APIKey: "test"}, "test")
			if err != nil {
				t.Fatal(err)
			}
			req := Request{Model: "test", Messages: []Message{{Role: "user", Content: "hello"}}}
			call := NewProviderCall(inner)
			_, err = call.Call(context.Background(), req, nil, true)
			if _, ok := ProviderResumeCandidate(err, time.Now()); !ok {
				t.Fatalf("early error not admitted: %v", err)
			}
			partial, err := call.Call(context.Background(), req, nil, true)
			if _, ok := ProviderResumeCandidate(err, time.Now()); ok || !OutputStarted(partial, err) || len(partial.Content) != 0 {
				t.Fatalf("partial tool call allowed or executable: %+v, %v", partial, err)
			}
		})
	}
}

func TestProviderResumeClassificationConflicts(t *testing.T) {
	for _, tt := range []struct {
		err     error
		allowed bool
	}{
		{&HTTPError{StatusCode: 503}, true},
		{&HTTPError{StatusCode: 503, Body: strings.Repeat("-", 1024) + " context length"}, false},
		{&HTTPError{StatusCode: 503, Body: "authentication failed"}, false},
		{&HTTPError{StatusCode: 429}, false},
		{&HTTPError{StatusCode: 402}, false},
		{&streamError{Type: "overloaded_error", Message: "rate limit"}, false},
		{&streamError{Type: "unavailable", Message: "invalid API key"}, false},
		{&streamError{Type: "unknown", Message: "busy"}, false},
		{&TimeoutError{Op: "stream response header", Err: context.DeadlineExceeded}, true},
		{&TimeoutError{Op: "stream idle", Err: context.DeadlineExceeded}, false},
		{context.DeadlineExceeded, false},
		{context.Canceled, false},
		{errors.New("unknown"), false},
		{syscall.ECONNREFUSED, true},
	} {
		if _, ok := ProviderResumeCandidate(beforeOutput(tt.err), time.Now()); ok != tt.allowed {
			t.Fatalf("classification of %v = %v", tt.err, ok)
		}
	}
	if _, ok := ProviderResumeCandidate(&HTTPError{StatusCode: 503}, time.Now()); ok {
		t.Fatal("missing positive evidence allowed")
	}
}

type resumeHeaderClient struct{ budgets []time.Duration }

func (c *resumeHeaderClient) Messages(context.Context, Request) (*Response, error) {
	return nil, errors.New("unexpected non-streaming call")
}

func (c *resumeHeaderClient) MessagesStream(ctx context.Context, _ Request, _ DeltaHandler) (*Response, error) {
	budget := headerTimeoutOverride(ctx)
	if budget == 0 {
		budget = time.Second
	}
	c.budgets = append(c.budgets, budget)
	return nil, beforeOutput(&TimeoutError{Op: "stream response header", Budget: budget, Err: context.DeadlineExceeded})
}

func TestProviderResumeHeaderBudgetCarriesAcrossPhases(t *testing.T) {
	inner := new(resumeHeaderClient)
	rc := NewRetryClient(inner)
	rc.MaxRetries, rc.BaseDelay, rc.HeaderMaxTimeout = 1, time.Nanosecond, 3*time.Second
	call := NewProviderCall(rc)
	_, err := call.Call(context.Background(), Request{}, nil, false)
	if _, ok := ProviderResumeCandidate(err, time.Now()); !ok {
		t.Fatalf("short phase error=%v", err)
	}
	for range 2 {
		if _, err := call.Call(context.Background(), Request{}, nil, true); err == nil {
			t.Fatal("missing attempt error")
		}
	}
	if want := []time.Duration{time.Second, 2 * time.Second, 3 * time.Second, 3 * time.Second}; !slices.Equal(inner.budgets, want) {
		t.Fatalf("attempt header budgets=%v, want %v", inner.budgets, want)
	}
}

func TestProviderResumeHTTPBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(*http.Request) (*http.Response, error)
	}{
		{"partial response headers", func(req *http.Request) (*http.Response, error) {
			httptrace.ContextClientTrace(req.Context()).GotFirstResponseByte()
			return nil, io.ErrUnexpectedEOF
		}},
		{"redirect", func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": {"/second"}}, Body: http.NoBody, Request: req}, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			inner := &AnthropicClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: &http.Client{Transport: resumeTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				return tc.run(r)
			})}}
			rc := NewRetryClient(inner)
			rc.MaxRetries, rc.BaseDelay = 1, time.Nanosecond
			_, err := NewProviderCall(rc).Call(t.Context(), Request{Model: "test"}, nil, tc.name == "redirect")
			wantCalls := 2 // A response-header read failure still uses the legacy short retry.
			if tc.name == "redirect" {
				wantCalls = 1
			}
			if _, ok := ProviderResumeCandidate(err, time.Now()); err == nil || ok || calls != wantCalls {
				t.Fatalf("error=%v candidate=%v calls=%d, want %d without long recovery", err, ok, calls, wantCalls)
			}
		})
	}
}

type resumeTransport func(*http.Request) (*http.Response, error)

func (fn resumeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestProviderResumeAnthropicMixedErrorRetainsUsage(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"},\"usage\":{\"input_tokens\":5}}\n\n")
	}))
	defer srv.Close()
	rc := NewRetryClient(&AnthropicClient{BaseURL: srv.URL, APIKey: "test"})
	rc.MaxRetries, rc.BaseDelay = 1, time.Nanosecond
	resp, err := rc.MessagesStream(t.Context(), Request{Model: "test"}, nil)
	if _, ok := ProviderResumeCandidate(err, time.Now()); err == nil || ok || calls.Load() != 2 || resp == nil || resp.Usage["input_tokens"] != float64(5) {
		t.Fatalf("resp=%+v err=%v candidate=%v calls=%d", resp, err, ok, calls.Load())
	}
}

func TestProviderResumeConnectBudgetWithWallDeadline(t *testing.T) {
	base := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > time.Second {
			t.Errorf("dial did not receive the shorter connect deadline: %v, %v", deadline, ok)
		}
		return nil, syscall.ECONNREFUSED
	}}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rt := streamTransport(base, time.Second, time.Second).(*http.Transport)
	if _, err := rt.DialContext(ctx, "tcp", "localhost:1"); !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("dial = %v", err)
	}
}

func TestProviderResumePreservesBodyFallbackScope(t *testing.T) {
	now := time.Now()
	h := http.Header{"Retry-After": {"2"}}
	resp := &http.Response{StatusCode: http.StatusTooManyRequests, Header: h}
	body := "rate limit; retry in 50 minutes"
	for _, err := range []error{httpErrorAt(resp, []byte(body), now), newStreamError(h, now, "rate_limit_error", body)} {
		if at, blocked := serverRetryAt(err, now); blocked || !at.Equal(now.Add(2*time.Second)) {
			t.Fatalf("body overrode header: at=%v blocked=%v", at, blocked)
		}
	}
	stream := newStreamError(nil, now, "overloaded_error", "busy; retry in 50 minutes")
	if at, allowed := ProviderResumeCandidate(beforeOutput(stream), now); !allowed || !at.IsZero() {
		t.Fatalf("non-usage stream acquired a body hint: at=%v allowed=%v", at, allowed)
	}
}

func TestProviderResumeHeaderTimeoutNeedsPositiveEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		wrote, header bool
	}{
		{"handshake", "net/http: TLS handshake timeout", false, false},
		{"write", "write timeout", false, false},
		{"unclassified after write", "read timeout", true, false},
		{"response header", "net/http: timeout awaiting response headers", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inner := &OpenAIClient{BaseURL: "https://localhost", HTTPClient: &http.Client{Transport: resumeTransport(func(r *http.Request) (*http.Response, error) {
				trace := httptrace.ContextClientTrace(r.Context())
				// A connection notification alone is not proof that TLS and the request write succeeded.
				if trace.GotConn != nil {
					trace.GotConn(httptrace.GotConnInfo{})
				}
				if trace.WroteRequest != nil {
					var writeErr error
					if !tc.wrote {
						writeErr = errors.New("write did not finish")
					}
					trace.WroteRequest(httptrace.WroteRequestInfo{Err: writeErr})
				}
				return nil, resumeNetTimeout(tc.message)
			})}}
			_, err := inner.MessagesStream(t.Context(), Request{Model: "test"}, nil)
			var timeout *TimeoutError
			_, candidate := ProviderResumeCandidate(err, time.Now())
			if err == nil || (errors.As(err, &timeout) && timeout.Op == "stream response header") != tc.header || candidate != tc.header {
				t.Fatalf("error=%v header=%+v candidate=%v, want header=%v", err, timeout, candidate, tc.header)
			}
		})
	}
}

func TestProviderResumeHeaderTimeoutOnHTTP2(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Errorf("protocol = %s, want HTTP/2", r.Proto)
		}
		<-r.Context().Done()
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	client := server.Client()
	client.Timeout = 100 * time.Millisecond
	inner := &OpenAIClient{BaseURL: server.URL, HTTPClient: client, ConnectTimeout: time.Second}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := inner.MessagesStream(ctx, Request{Model: "test"}, nil)
	var timeout *TimeoutError
	if _, candidate := ProviderResumeCandidate(err, time.Now()); !errors.As(err, &timeout) || timeout.Op != "stream response header" || !candidate {
		t.Fatalf("error=%v timeout=%+v candidate=%v", err, timeout, candidate)
	}
}

type resumeNetTimeout string

func (e resumeNetTimeout) Error() string   { return string(e) }
func (e resumeNetTimeout) Timeout() bool   { return true }
func (e resumeNetTimeout) Temporary() bool { return true }

func TestProviderResumeJSONErrorFallback(t *testing.T) {
	for _, tc := range []struct {
		name, api, failure, output, usage, usageKey string
	}{
		{"openai", APIOpenAICompletions, `"error":{"type":"overloaded_error","message":"busy"}`, `"choices":[{}, {"message":{"content":"partial"}}]`, `"usage":{"prompt_tokens":5}`, "prompt_tokens"},
		{"google", APIGoogleGenerative, `"error":{"status":"UNAVAILABLE","code":503,"message":"busy"}`, `"candidates":[{"content":{"parts":[{"functionCall":{"name":"probe"}}]}}]`, `"usageMetadata":{"promptTokenCount":5}`, "promptTokenCount"},
	} {
		for _, part := range []struct {
			name, field string
		}{{"error only", ""}, {"output", tc.output}, {"usage", tc.usage}, {"output and usage", tc.output + "," + tc.usage}} {
			t.Run(tc.name+"/"+part.name, func(t *testing.T) {
				calls := 0
				httpClient := &http.Client{Transport: resumeTransport(func(*http.Request) (*http.Response, error) {
					calls++
					body := tc.failure
					if part.field != "" {
						body += "," + part.field
					}
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}, "Retry-After-Ms": {"10"}}, Body: io.NopCloser(strings.NewReader("{" + body + "}"))}, nil
				})}
				var inner MessagesClient = &OpenAIClient{BaseURL: "http://localhost", HTTPClient: httpClient}
				if tc.api == APIGoogleGenerative {
					inner = &GoogleClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: httpClient}
				}
				rc := NewRetryClient(inner)
				rc.MaxRetries, rc.BaseDelay = 1, time.Nanosecond
				resp, err := rc.MessagesStream(t.Context(), Request{Model: "test"}, nil)
				var providerErr *streamError
				at, candidate := ProviderResumeCandidate(err, time.Now())
				barrier := part.field != ""
				// This matrix has no delivered content: its evidence applies only to long recovery.
				wantCalls := 2
				if !errors.As(err, &providerErr) || providerErr.Message != "busy" || candidate == barrier || OutputStarted(resp, err) != barrier || calls != wantCalls || candidate && at.IsZero() {
					t.Fatalf("response=%+v error=%v candidate=%v not-before=%v calls=%d", resp, err, candidate, at, calls)
				}
				if strings.Contains(part.field, tc.usage) && (resp == nil || resp.Usage[tc.usageKey] != float64(5)) {
					t.Fatalf("partial usage was lost: %+v", resp)
				}
				if resp != nil && slices.ContainsFunc(resp.Content, func(b ContentBlock) bool { return b.Type == "tool_use" }) {
					t.Fatalf("errored response contains tool call: %+v", resp.Content)
				}
			})
		}
	}
}

func TestProviderResumeOversizedHTTPDiagnostics(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		calls := 0
		inner := &OpenAIClient{BaseURL: "http://localhost", HTTPClient: &http.Client{Transport: resumeTransport(func(*http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", maxErrorResponseBody+1)))}, nil
		})}}
		rc := NewRetryClient(inner)
		rc.MaxRetries, rc.BaseDelay = 1, time.Nanosecond
		resp, err := rc.MessagesStream(t.Context(), Request{Model: "test"}, nil)
		var providerErr *HTTPError
		if _, candidate := ProviderResumeCandidate(err, time.Now()); candidate || OutputStarted(resp, err) || !errors.As(err, &providerErr) || providerErr.StatusCode != status || calls != 2 {
			t.Fatalf("status=%d error=%v candidate=%v emitted=%v calls=%d", status, err, candidate, OutputStarted(resp, err), calls)
		}
	}
}

func TestProviderResumeOpenAISSEQuotaCodeVeto(t *testing.T) {
	inner := &OpenAIClient{BaseURL: "http://localhost", HTTPClient: &http.Client{Transport: resumeTransport(func(*http.Request) (*http.Response, error) {
		body := "data: {\"error\":{\"type\":\"overloaded_error\",\"code\":\"insufficient_quota\",\"message\":\"busy\"}}\n\n"
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	_, err := inner.MessagesStream(t.Context(), Request{Model: "test"}, nil)
	if _, candidate := ProviderResumeCandidate(err, time.Now()); candidate || !IsUsageLimit(err) {
		t.Fatalf("quota code did not veto overload: error=%v candidate=%v", err, candidate)
	}
}

func TestProviderResumeStructuredStatusVeto(t *testing.T) {
	for _, tc := range []struct {
		name, envelope string
		google, usage  bool
	}{
		{"openai numeric rate limit", `{"type":"overloaded_error","code":429,"message":"busy"}`, false, true},
		{"openai string billing status", `{"type":"overloaded_error","code":"402","message":"busy"}`, false, true},
		{"openai numeric invalid request", `{"type":"overloaded_error","code":400,"message":"busy"}`, false, false},
		{"google unauthorized", `{"status":"UNAVAILABLE","code":401,"message":"busy"}`, true, false},
		{"google forbidden", `{"status":"UNAVAILABLE","code":403,"message":"rate limit"}`, true, false},
		{"google not found", `{"status":"UNAVAILABLE","code":404,"message":"busy"}`, true, false},
		{"google rate limit", `{"status":"UNAVAILABLE","code":429,"message":"busy"}`, true, true},
	} {
		for _, wire := range []string{"json", "sse", "http-503"} {
			t.Run(tc.name+"/"+wire, func(t *testing.T) {
				body := `{"error":` + tc.envelope + `}`
				status, contentType := http.StatusOK, "application/json"
				switch wire {
				case "sse":
					body, contentType = "data: "+body+"\n\n", "text/event-stream"
				case "http-503":
					status = http.StatusServiceUnavailable
				}
				hc := &http.Client{Transport: resumeTransport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}
				var client StreamingClient = &OpenAIClient{BaseURL: "http://localhost", HTTPClient: hc}
				if tc.google {
					client = &GoogleClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: hc}
				}
				resp, err := client.MessagesStream(t.Context(), Request{Model: "test"}, nil)
				_, candidate := ProviderResumeCandidate(err, time.Now())
				if err == nil || candidate || OutputStarted(resp, err) || IsUsageLimit(err) != tc.usage || !tc.usage && Retryable(err) {
					t.Fatalf("response=%+v err=%v long=%v short=%v usage=%v", resp, err, candidate, Retryable(err), IsUsageLimit(err))
				}
			})
		}
	}
}

func TestProviderResumeReasonClosedClassification(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"network refused", beforeOutput(syscall.ECONNREFUSED), "network"},
		{"network dns timeout", beforeOutput(&net.DNSError{Err: "i/o timeout", IsTimeout: true}), "network"},
		{"network reset", beforeOutput(syscall.ECONNRESET), "network"},
		{"header timeout", beforeOutput(&TimeoutError{Op: "stream response header", Budget: time.Second, Err: context.DeadlineExceeded}), "header_timeout"},
		{"bad gateway", beforeOutput(&HTTPError{StatusCode: http.StatusBadGateway}), "provider_unavailable"},
		{"service unavailable", beforeOutput(&HTTPError{StatusCode: http.StatusServiceUnavailable}), "provider_unavailable"},
		{"gateway timeout", beforeOutput(&HTTPError{StatusCode: http.StatusGatewayTimeout}), "provider_unavailable"},
		{"stream overloaded", beforeOutput(&streamError{Type: "overloaded_error"}), "provider_unavailable"},
		{"stream code unavailable", beforeOutput(&streamError{Code: "unavailable"}), "provider_unavailable"},
		{"missing evidence", syscall.ECONNREFUSED, ""},
		{"after output", afterOutput(syscall.ECONNREFUSED), ""},
		{"context deadline", beforeOutput(context.DeadlineExceeded), ""},
		{"canceled", beforeOutput(context.Canceled), ""},
		{"unknown", beforeOutput(errors.New("unknown")), ""},
		{"terminal", beforeOutput(&HTTPError{StatusCode: http.StatusBadRequest}), ""},
		{"usage limit", beforeOutput(&HTTPError{StatusCode: http.StatusTooManyRequests}), ""},
		{"overflow conflict", beforeOutput(&HTTPError{StatusCode: http.StatusServiceUnavailable, Body: "context length exceeded"}), ""},
		{"permanent conflict", beforeOutput(&HTTPError{StatusCode: http.StatusServiceUnavailable, Body: "authentication failed"}), ""},
		{"idle timeout", beforeOutput(&TimeoutError{Op: "stream idle"}), ""},
		{"stream unknown", beforeOutput(&streamError{Type: "unknown"}), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, candidate := ProviderResumeCandidate(tc.err, time.Now())
			got := ProviderResumeReason(tc.err)
			if got != tc.want || candidate != (tc.want != "") {
				t.Fatalf("reason=%q candidate=%t, want reason=%q candidate=%t (err=%v)", got, candidate, tc.want, tc.want != "", tc.err)
			}
		})
	}
}

// EOF: "provider_resume_test.go"
