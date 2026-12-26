// File: "provider_resume_test.go"

package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/redact"
)

func TestProviderResumeSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := ProviderResumePolicy{Delay: time.Minute, MaxDelay: 5 * time.Minute}
		w := new(providerResumeWindow)
		start := time.Now()
		var next time.Duration
		for i, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 5 * time.Minute, 5 * time.Minute} {
			next = p.nextDelay(next)
			if next != want {
				t.Fatalf("delay %d = %v, want %v", i, next, want)
			}
		}
		ctx := WithHeadlessProviderResume(context.Background())
		var events []Event
		emit := func(ev Event) { events = append(events, ev) }
		allowed, err := w.wait(ctx, start, start.Add(7*time.Minute), time.Minute, 1, emit, nil)
		if err != nil || !allowed || time.Since(start) != 7*time.Minute || len(events) != 2 || events[0].DelayMs != 420000 || events[1].Type != EventRetryReady {
			t.Fatalf("schedule got allowed=%v err=%v events=%+v elapsed=%v", allowed, err, events, time.Since(start))
		}
		// Another logical request cannot get a fresh window or land on the boundary.
		allowed, err = w.wait(ctx, time.Now(), start.Add(15*time.Minute), time.Minute, 1, emit, nil)
		if err != nil || allowed || len(events) != 2 {
			t.Fatalf("boundary allowed=%v err=%v events=%+v", allowed, err, events)
		}
	})
}

func TestProviderResumeCancellationWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		w := new(providerResumeWindow)
		attempts := 0
		allowed, err := w.wait(ctx, time.Now(), time.Time{}, time.Second, 1, func(ev Event) {
			if ev.Type == EventRetryReady {
				cancel()
			}
		}, func() error { attempts++; return nil })
		if allowed || !errors.Is(err, context.Canceled) || attempts != 1 {
			t.Fatalf("allowed=%v err=%v checks=%d", allowed, err, attempts)
		}
	})
}

type recoveryTransport func(*http.Request) (*http.Response, error)

func (fn recoveryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestProviderResumePreparedRequestIsNotReplayed(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		var requests []string
		var times []time.Duration
		start := time.Now()
		rt := recoveryTransport(func(r *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			requests = append(requests, string(body))
			times = append(times, time.Since(start))
			code := http.StatusServiceUnavailable
			payload := "busy"
			if len(requests) == 4 {
				code = http.StatusOK
				payload = "{\"role\":\"assistant\",\"content\":[{\"type\":\"text\",\"text\":\"success\"}]}"
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
		})
		client := llm.NewRetryClient(&llm.AnthropicClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: &http.Client{Transport: rt}})
		client.MaxRetries, client.BaseDelay = 1, time.Second
		prepares := 0
		terminal := map[string]int{}
		var phase []string
		res, err := Run(WithHeadlessProviderResume(context.Background()), Options{
			WorkDir: dir, Model: "mock", Client: client, ProviderResume: ProviderResumePolicy{Delay: time.Minute, MaxDelay: 5 * time.Minute},
			Hooks: Hooks{PrepareRequest: func(_ context.Context, _ *llm.Request) error { prepares++; return nil }},
			OnEvent: func(ev Event) {
				if ev.Type == EventRetry {
					phase = append(phase, ev.RetryPhase)
				}
			},
			ExtensionEvent: func(name string, _ map[string]any) {
				if name == "agent_end" || name == "agent_settled" {
					terminal[name]++
				}
			},
		}, "hello")
		if err != nil || res.Text != "success" {
			t.Fatalf("result=%q error=%v", res.Text, err)
		}
		if prepares != 1 || len(requests) != 4 || len(res.Messages) != 2 || terminal["agent_end"] != 1 || terminal["agent_settled"] != 1 {
			t.Fatalf("prepares=%d calls=%d messages=%d terminal=%v", prepares, len(requests), len(res.Messages), terminal)
		}
		for _, request := range requests[1:] {
			if request != requests[0] {
				t.Fatal("prepared request changed across attempts")
			}
		}
		if want := []time.Duration{0, time.Second, 61 * time.Second, 181 * time.Second}; !slices.Equal(times, want) {
			t.Fatalf("attempt times=%v want=%v", times, want)
		}
		if want := []string{"", ProviderResumePhase, ProviderResumePhase}; !slices.Equal(phase, want) || res.Outcome.Retries != 3 {
			t.Fatalf("retry events=%v outcome=%+v", phase, res.Outcome)
		}
	})
}

func TestProviderResumeHeadlessAdmissionDoesNotCancelCall(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		rt := recoveryTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("busy")), Header: make(http.Header)}, nil
			}
			// The synthetic deadline falls during this request, before any output.
			time.Sleep(3 * time.Minute)
			if err := r.Context().Err(); err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{\"choices\":[{\"message\":{\"content\":\"late success\"}}]}")), Header: make(http.Header)}, nil
		})
		client := llm.NewRetryClient(&llm.OpenAIClient{BaseURL: "http://localhost", HTTPClient: &http.Client{Transport: rt}})
		client.MaxRetries = 0
		start := time.Now()
		res, err := Run(WithHeadlessProviderResume(context.Background()), Options{WorkDir: dir, Model: "mock", Client: client,
			ProviderResume: ProviderResumePolicy{Delay: 14 * time.Minute, MaxDelay: 14 * time.Minute},
		}, "hello")
		if err != nil || res.Text != "late success" || calls != 2 || time.Since(start) != 17*time.Minute {
			t.Fatalf("response=%q err=%v calls=%d elapsed=%v", res.Text, err, calls, time.Since(start))
		}
	})
}

func TestProviderResumeDoesNotReplayEarlierTool(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		var bodies []string
		rt := recoveryTransport(func(r *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			bodies = append(bodies, string(body))
			code, payload := 200, "{\"content\":[{\"type\":\"text\",\"text\":\"done\"}],\"usage\":{\"input_tokens\":2}}"
			switch len(bodies) {
			case 1:
				payload = "{\"stop_reason\":\"tool_use\",\"content\":[{\"type\":\"tool_use\",\"id\":\"call1\",\"name\":\"probe\",\"input\":{}}],\"usage\":{\"input_tokens\":3}}"
			case 2:
				code, payload = 503, "busy"
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
		})
		client := llm.NewRetryClient(&llm.AnthropicClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: &http.Client{Transport: rt}})
		client.MaxRetries = 0
		count := 0
		reg := tools.NewRegistry()
		reg.Register(tools.Tool{Name: "probe", Handler: func(context.Context, string, json.RawMessage, tools.Policy) (tools.Result, error) {
			count++
			return tools.Result{Output: "probe result"}, nil
		}})
		res, err := Run(context.Background(), Options{WorkDir: dir, Model: "mock", Mode: PermissionFullAccess, Client: client, Registry: reg,
			ProviderResume: ProviderResumePolicy{Delay: time.Minute, MaxDelay: time.Minute},
		}, "hello")
		if err != nil || res.Text != "done" || count != 1 || len(bodies) != 3 || bodies[1] != bodies[2] || res.Usage.InputTokens != 5 || res.Outcome.ToolCalls != 1 {
			t.Fatalf("result=%q error=%v executed=%d attempts=%d usage=%+v outcome=%+v", res.Text, err, count, len(bodies), res.Usage, res.Outcome)
		}
	})
}

func TestProviderResumeWallDeadlineWinsReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(WithHeadlessProviderResume(t.Context()), 2*time.Second)
		defer cancel()
		window := new(providerResumeWindow)
		start := time.Now()
		var events []EventType
		ready, err := window.wait(ctx, start, time.Time{}, time.Second, 1, func(ev Event) {
			events = append(events, ev.Type)
			if ev.Type == EventRetryReady {
				time.Sleep(time.Second)
			}
		}, nil)
		if ready || !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(events, []EventType{EventRetry, EventRetryReady}) || !window.deadline.IsZero() {
			t.Fatalf("ready=%v err=%v events=%v synthetic deadline=%v", ready, err, events, window.deadline)
		}
	})
}

func TestProviderResumeHeadlessWindowSurvivesNewPreparedRequest(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var times []time.Duration
		rt := recoveryTransport(func(_ *http.Request) (*http.Response, error) {
			times = append(times, time.Since(start))
			code, payload := http.StatusServiceUnavailable, "busy"
			if len(times) == 2 {
				code = http.StatusOK
				payload = `{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"call1","name":"probe","input":{}}]}`
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
		})
		client := llm.NewRetryClient(&llm.AnthropicClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: &http.Client{Transport: rt}})
		client.MaxRetries = 0
		reg := tools.NewRegistry()
		reg.Register(tools.Tool{Name: "probe", Handler: func(context.Context, string, json.RawMessage, tools.Policy) (tools.Result, error) {
			return tools.Result{Output: "probe"}, nil
		}})
		res, err := Run(WithHeadlessProviderResume(context.Background()), Options{WorkDir: dir, Model: "mock", Mode: PermissionFullAccess, Client: client, Registry: reg,
			ProviderResume: ProviderResumePolicy{Delay: 8 * time.Minute, MaxDelay: 8 * time.Minute},
		}, "hello")
		var providerErr *llm.HTTPError
		if !errors.As(err, &providerErr) || providerErr.StatusCode != http.StatusServiceUnavailable || res.Outcome.Retries != 1 || !slices.Equal(times, []time.Duration{0, 8 * time.Minute, 8 * time.Minute}) {
			t.Fatalf("times=%v outcome=%+v err=%v", times, res.Outcome, err)
		}
	})
}

func TestProviderResumeOverflowDoesNotBypassServerNotBefore(t *testing.T) {
	for _, hint := range []string{"", "3600", "999999999999999999999"} {
		for _, disable := range []bool{false, true} {
			dir := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				calls, compactions, waits := 0, 0, 0
				rt := recoveryTransport(func(_ *http.Request) (*http.Response, error) {
					calls++
					if calls == 1 {
						return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader("maximum context length exceeded; rate limit")), Header: http.Header{"Retry-After": {hint}}}, nil
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"recovered"}}]}`))}, nil
				})
				history := make([]llm.Message, 0, 8)
				for range 8 {
					history = append(history, llm.Message{Role: "user", Content: strings.Repeat("old context ", 20)})
				}
				policy := ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second}
				if disable {
					policy = ProviderResumePolicy{}
				}
				res, err := Run(context.Background(), Options{
					WorkDir: dir, Model: "mock", Mode: PermissionChat, History: history,
					Client:            &llm.OpenAIClient{BaseURL: "http://localhost", HTTPClient: &http.Client{Transport: rt}},
					CompactionEnabled: true, ContextWindow: 100000, CompactionKeepRecentTokens: 10,
					ProviderResume: policy, AutoContinueAtUsageLimit: true,
					OnEvent: func(ev Event) {
						switch ev.Type {
						case EventCompact:
							compactions++
						case EventRetry:
							waits++
						}
					},
				}, "hello")
				if hint == "" {
					if err != nil || res.Text != "recovered" || calls != 2 || compactions != 1 {
						t.Fatalf("disable=%v calls=%d compactions=%d result=%q err=%v", disable, calls, compactions, res.Text, err)
					}
				} else if !llm.IsContextOverflow(err) || calls != 1 || compactions != 0 || waits != 0 || time.Since(start) != 0 {
					t.Fatalf("hint=%q disable=%v calls=%d compactions=%d waits=%d elapsed=%v err=%v", hint, disable, calls, compactions, waits, time.Since(start), err)
				}
			})
		}
	}
}

func TestProviderResumeOversized429PreservesUsageOptIn(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var times []time.Duration
		rt := recoveryTransport(func(_ *http.Request) (*http.Response, error) {
			times = append(times, time.Since(start))
			if len(times) == 1 {
				return &http.Response{StatusCode: http.StatusTooManyRequests, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 1<<20))), Header: http.Header{"Retry-After": {"60"}}}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"recovered"}}]}`))}, nil
		})
		client := llm.NewRetryClient(&llm.OpenAIClient{BaseURL: "http://localhost", HTTPClient: &http.Client{Transport: rt}})
		res, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "mock", Client: client, AutoContinueAtUsageLimit: true,
		}, "hello")
		if err != nil || res.Text != "recovered" || !slices.Equal(times, []time.Duration{0, time.Minute}) || res.Outcome.Retries != 1 {
			t.Fatalf("calls=%v result=%q retries=%d error=%v", times, res.Text, res.Outcome.Retries, err)
		}
	})
}

func TestProviderResumeRetrySessionBudget(t *testing.T) {
	for _, phase := range []struct {
		name, kind, message string
		short               int
		usageWait, compact  bool
	}{
		{"short", "overloaded_error", "busy", 1, false, false},
		{"usage-limit", "rate_limit_error", "rate limit", 0, true, false},
		{"overflow", "invalid_request_error", "context length exceeded", 0, false, true},
	} {
		for _, limit := range []struct {
			name, want string
			tokens     int
			cost       float64
		}{
			{"tokens", "session token limit exceeded", 4, 0},
			{"cost", "session cost limit exceeded", 0, 4},
			{"at-limit", "", 5, 5},
		} {
			t.Run(phase.name+"/"+limit.name, func(t *testing.T) {
				dir := t.TempDir()
				synctest.Test(t, func(t *testing.T) {
					failure := `data: {"error":{"type":"` + phase.kind + `","message":"` + phase.message + `"},"usage":{"prompt_tokens":5}}` + "\n\n"
					const success = `{"choices":[{"message":{"content":"recovered"}}]}`
					calls := 0
					start := time.Now()
					client := llm.NewRetryClient(&llm.OpenAIClient{HTTPClient: &http.Client{Transport: recoveryTransport(func(*http.Request) (*http.Response, error) {
						calls++
						body, mime := success, "application/json"
						if calls == 1 {
							body, mime = failure, "text/event-stream"
						}
						statusHeaders := http.Header{"Content-Type": {mime}}
						if phase.usageWait {
							statusHeaders.Set("Retry-After", "1")
						}
						return &http.Response{StatusCode: http.StatusOK, Header: statusHeaders, Body: io.NopCloser(strings.NewReader(body))}, nil
					})}})
					client.MaxRetries, client.BaseDelay = phase.short, time.Second
					var history []llm.Message
					for range 8 {
						history = append(history, llm.Message{Role: "user", Content: strings.Repeat("old context ", 20)})
					}
					usageEvents := 0
					res, err := Run(t.Context(), Options{
						WorkDir: dir, Model: "mock", Mode: PermissionChat, History: history, Client: client,
						CompactionEnabled: phase.compact, ContextWindow: 100000, CompactionKeepRecentTokens: 10,
						AutoContinueAtUsageLimit: phase.usageWait, Pricing: Pricing{InputCost: 1_000_000},
						SessionMaxTokens: limit.tokens, SessionMaxCost: limit.cost,
						OnEvent: func(ev Event) {
							if ev.Type == EventUsage {
								usageEvents++
							}
						},
					}, "hello")
					wantBytes, wantUsageEvents := len(failure), 1
					if limit.want == "" {
						if err != nil || calls != 2 || res.Text != "recovered" {
							t.Fatalf("calls=%d result=%q error=%v", calls, res.Text, err)
						}
						wantBytes += len(success)
						wantUsageEvents++
					} else if err == nil || !strings.Contains(err.Error(), limit.want) || calls != 1 || res.Outcome.Reason != FinishSessionLimit || res.Outcome.Retries != 0 || res.Outcome.Compactions != 0 || time.Since(start) != 0 {
						t.Fatalf("calls=%d outcome=%+v elapsed=%v error=%v", calls, res.Outcome, time.Since(start), err)
					}
					if res.Usage.TotalTokens != 5 || !res.Usage.CostKnown || res.Usage.Cost != 5 || res.Usage.ResponseBytes != wantBytes || usageEvents != wantUsageEvents {
						t.Fatalf("usage=%+v events=%d, want 5 tokens, cost 5, %d bytes and %d events", res.Usage, usageEvents, wantBytes, wantUsageEvents)
					}
				})
			})
		}
	}
}

func TestProviderResumeWireOnlyFailures(t *testing.T) {
	for _, tc := range []struct {
		name, failure string
		status, short int
		long          bool
	}{
		{"http-short", "busy", 503, 1, false},
		{"sse-short", "data: {\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"}}\n\n", 200, 1, false},
		{"sse-long", "data: {\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"}}\n\n", 200, 0, true},
		{"http-terminal", "denied", 403, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				const success = `{"choices":[{"message":{"content":"recovered"}}],"usage":{"prompt_tokens":2}}`
				calls := 0
				client := llm.NewRetryClient(&llm.OpenAIClient{HTTPClient: &http.Client{Transport: recoveryTransport(func(*http.Request) (*http.Response, error) {
					calls++
					status, body, mime := 200, success, "application/json"
					if calls == 1 {
						status, body, mime = tc.status, tc.failure, "text/event-stream"
					}
					return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {mime}}, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}})
				client.MaxRetries, client.BaseDelay = tc.short, time.Second
				var policy ProviderResumePolicy
				if tc.long {
					policy = ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second}
				}
				var bytes []int
				res, err := Run(t.Context(), Options{WorkDir: dir, Model: "mock", Client: client, ProviderResume: policy, OnEvent: func(ev Event) {
					if ev.Type == EventUsage {
						bytes = append(bytes, ev.Usage.ResponseBytes)
					}
				}}, "hello")
				want := []int{len(tc.failure)}
				if tc.status == 403 {
					if err == nil || calls != 1 || res.Usage.TotalTokens != 0 {
						t.Fatalf("calls=%d usage=%+v error=%v", calls, res.Usage, err)
					}
				} else {
					if err != nil || calls != 2 || res.Text != "recovered" || res.Usage.TotalTokens != 2 {
						t.Fatalf("calls=%d result=%q usage=%+v error=%v", calls, res.Text, res.Usage, err)
					}
					want = append(want, len(tc.failure)+len(success))
				}
				if !slices.Equal(bytes, want) || res.Usage.ResponseBytes != want[len(want)-1] {
					t.Fatalf("byte totals=%v, result=%d, want %v", bytes, res.Usage.ResponseBytes, want)
				}
			})
		})
	}
}

func TestProviderResumeLegacyBarrierCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, failure string
		short                 int
		usageWait, long       bool
		wantText              string
		wantCalls             int
		failAgain             bool
	}{
		{"disable/short/usage only", "", `{"error":{"type":"overloaded_error","message":"busy"},"usage":{"prompt_tokens":5}}`, 1, false, false, "recovered", 2, false},
		{"disable/usage-limit/usage only", "", `{"error":{"type":"rate_limit_error","message":"rate limit"},"usage":{"prompt_tokens":5}}`, 0, true, false, "recovered", 2, false},
		{"disable/usage-limit/buffered tool", `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"partial","function":{"name":"probe","arguments":"{"}}]}}]}`, `{"error":{"type":"rate_limit_error","message":"rate limit"},"usage":{"prompt_tokens":5}}`, 0, true, false, "recovered", 2, false},
		{"disable/short/emitted text", `{"choices":[{"delta":{"content":"already shown"}}]}`, `{"error":{"type":"overloaded_error","message":"busy"},"usage":{"prompt_tokens":5}}`, 1, false, false, "already shown", 1, false},
		{"disable/usage-limit/emitted text", `{"choices":[{"delta":{"content":"already shown"}}]}`, `{"error":{"type":"rate_limit_error","message":"rate limit"},"usage":{"prompt_tokens":5}}`, 0, true, false, "already shown", 1, false},
		{"enable/long/usage only", "", `{"error":{"type":"overloaded_error","message":"busy"},"usage":{"prompt_tokens":5}}`, 0, false, true, "", 1, false},
		{"enable/long/buffered tool", `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"partial","function":{"name":"probe","arguments":"{"}}]}}]}`, `{"error":{"type":"overloaded_error","message":"busy"},"usage":{"prompt_tokens":5}}`, 0, false, true, "", 1, false},
		{"enable/long/after short retry", "", `{"error":{"type":"overloaded_error","message":"busy"},"usage":{"prompt_tokens":5}}`, 1, false, true, "", 2, true},
		{"enable/long/after usage-limit wait", "", `{"error":{"type":"rate_limit_error","message":"rate limit"},"usage":{"prompt_tokens":5}}`, 0, true, true, "", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				calls, toolCalls := 0, 0
				wantBytes := 0
				var accounted []int
				var phases []string
				rt := recoveryTransport(func(_ *http.Request) (*http.Response, error) {
					calls++
					payload := `{"choices":[{"delta":{"content":"recovered"}}],"usage":{"prompt_tokens":2}}`
					if calls == 1 {
						payload = tc.failure
						if tc.prefix != "" {
							payload = tc.prefix + "\n\ndata: " + payload
						}
					} else if tc.failAgain {
						payload = `{"error":{"type":"overloaded_error","message":"busy again"}}`
					}
					body := "data: " + payload + "\n\n"
					wantBytes += len(body)
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}, "Retry-After": {"1"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				client := llm.NewRetryClient(&llm.OpenAIClient{HTTPClient: &http.Client{Transport: rt}})
				client.MaxRetries, client.BaseDelay = tc.short, time.Second
				policy := ProviderResumePolicy{} // provider-auto-resume.disable: true
				if tc.long {
					policy = ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second}
				}
				reg := tools.NewRegistry()
				reg.Register(tools.Tool{Name: "probe", Handler: func(context.Context, string, json.RawMessage, tools.Policy) (tools.Result, error) {
					toolCalls++
					return tools.Result{}, nil
				}})
				res, err := Run(WithHeadlessProviderResume(t.Context()), Options{WorkDir: dir, Model: "mock", Client: client, Mode: PermissionFullAccess, Registry: reg,
					ProviderResume: policy, AutoContinueAtUsageLimit: tc.usageWait, Pricing: Pricing{InputCost: 1_000_000},
					OnEvent: func(ev Event) {
						switch ev.Type {
						case EventUsage:
							accounted = append(accounted, ev.Usage.InputTokens)
						case EventRetry:
							phases = append(phases, ev.RetryPhase)
						}
					},
				}, "hello")
				if calls != tc.wantCalls || (err == nil) != (tc.wantCalls == 2 && !tc.failAgain) || res.Text != tc.wantText || toolCalls != 0 {
					t.Fatalf("calls=%d want=%d text=%q want=%q tool calls=%d error=%v", calls, tc.wantCalls, res.Text, tc.wantText, toolCalls, err)
				}
				wantUsage := []int{5}
				var wantPhases []string
				if tc.wantCalls == 2 {
					wantPhases = []string{""}
					wantUsage = append(wantUsage, 5)
					if !tc.failAgain {
						wantUsage[1] = 7
					}
				}
				wantTokens := wantUsage[len(wantUsage)-1]
				if !slices.Equal(accounted, wantUsage) || res.Usage.InputTokens != wantTokens || res.Usage.Cost != float64(wantTokens) || res.Usage.ResponseBytes != wantBytes || !slices.Equal(phases, wantPhases) {
					t.Fatalf("usage events=%v want=%v total=%+v want bytes=%d retry phases=%v want=%v", accounted, wantUsage, res.Usage, wantBytes, phases, wantPhases)
				}
			})
		})
	}
}

func TestProviderResumeJSONFallbackAccountsPartialUsageOnce(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		calls, usageEvents := 0, 0
		rt := recoveryTransport(func(_ *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"type":"overloaded_error","message":"busy"},"usage":{"prompt_tokens":5}}`))}, nil
		})
		client := llm.NewRetryClient(&llm.OpenAIClient{BaseURL: "http://localhost", HTTPClient: &http.Client{Transport: rt}})
		client.MaxRetries = 0 // Isolate the long phase; legacy short retries may discard usage-only responses.
		res, err := Run(WithHeadlessProviderResume(context.Background()), Options{
			WorkDir: dir, Model: "mock", Client: client,
			ProviderResume: ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second},
			OnEvent: func(ev Event) {
				if ev.Type == EventUsage {
					usageEvents++
				}
			},
		}, "hello")
		if err == nil || calls != 1 || res.Usage.InputTokens != 5 || usageEvents != 1 || res.Outcome.Retries != 0 {
			t.Fatalf("calls=%d usage=%+v usage events=%d retries=%d error=%v", calls, res.Usage, usageEvents, res.Outcome.Retries, err)
		}
	})
}

func TestProviderResumeMixedHTTP200KeepsPartial(t *testing.T) {
	for _, tc := range []struct {
		name, payload, prior string
		google               bool
	}{
		{"openai", `{"error":{"type":"overloaded_error","message":"busy"},"choices":[{"message":{"content":"partial","tool_calls":[{"id":"tc","function":{"name":"probe","arguments":"{}"}}]},"delta":{"content":"partial","tool_calls":[{"id":"tc","function":{"name":"probe","arguments":"{}"}}]}}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`, `{"choices":[{"delta":{"content":"prior "}}]}`, false},
		{"google", `{"error":{"code":503,"status":"UNAVAILABLE","message":"busy"},"candidates":[{"content":{"parts":[{"text":"part"},{"text":"ial"},{"functionCall":{"name":"probe","args":{}}}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2}}`, `{"candidates":[{"content":{"parts":[{"text":"prior "}]}}]}`, true},
	} {
		for _, sse := range []bool{false, true} {
			name := tc.name + "/json"
			if sse {
				name = tc.name + "/sse"
			}
			t.Run(name, func(t *testing.T) {
				calls := 0
				body, mime, want := tc.payload, "application/json", "partial"
				if sse {
					body, mime, want = "data: "+tc.prior+"\n\ndata: "+body+"\n\n", "text/event-stream", "prior partial"
				}
				hc := &http.Client{Transport: recoveryTransport(func(*http.Request) (*http.Response, error) {
					calls++
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {mime}}, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}
				var inner llm.MessagesClient = &llm.OpenAIClient{BaseURL: "http://localhost", HTTPClient: hc}
				if tc.google {
					inner = &llm.GoogleClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: hc}
				}
				var text string
				var retries, usageEvents, toolStarts int
				res, err := Run(t.Context(), Options{
					Client: llm.NewRetryClient(inner), WorkDir: t.TempDir(), Model: "test",
					ProviderResume: ProviderResumePolicy{Delay: time.Nanosecond},
					OnEvent: func(ev Event) {
						switch ev.Type {
						case EventTextDelta:
							text += ev.Delta
						case EventUsage:
							usageEvents++
						case EventRetry:
							retries++
						case EventToolStart:
							toolStarts++
						}
					},
				}, "hello")
				if err == nil || !strings.Contains(err.Error(), "busy") || res.Text != want || text != want || calls != 1 || retries != 0 || toolStarts != 0 || usageEvents != 1 || res.Usage.InputTokens != 5 || res.Usage.OutputTokens != 2 || res.Usage.ResponseBytes != len(body) || len(res.Messages) != 2 {
					t.Fatalf("result=%+v text=%q err=%v calls=%d retries=%d toolStarts=%d usageEvents=%d", res, text, err, calls, retries, toolStarts, usageEvents)
				}
				blocks, _ := res.Messages[1].Content.([]llm.ContentBlock)
				if len(blocks) != 1 || blocks[0].Type != "text" || blocks[0].Text != want {
					t.Fatalf("partial history = %+v", res.Messages[1])
				}
			})
		}
	}
}

func TestProviderResumeUsageLimitSatisfiedHint(t *testing.T) {
	for _, tc := range []struct {
		name, hint string
		want       time.Duration
	}{
		{"zero", "0", 0},
		{"past", "Thu, 01 Jan 1970 00:00:00 GMT", 0},
		{"absent", "", llm.DefaultUsageLimitWait},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				calls := 0
				hc := &http.Client{Transport: recoveryTransport(func(*http.Request) (*http.Response, error) {
					calls++
					if calls == 1 {
						h := make(http.Header)
						if tc.hint != "" {
							h.Set("Retry-After", tc.hint)
						}
						return &http.Response{StatusCode: http.StatusTooManyRequests, Header: h, Body: io.NopCloser(strings.NewReader("busy"))}, nil
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"content":[{"type":"text","text":"ok"}]}`))}, nil
				})}
				client := llm.NewRetryClient(&llm.AnthropicClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: hc})
				client.MaxRetries = 0
				var waits []int64
				res, err := Run(context.Background(), Options{
					Client: client, Model: "test", WorkDir: dir, AutoContinueAtUsageLimit: true,
					OnEvent: func(ev Event) {
						if ev.Type == EventRetry {
							waits = append(waits, ev.DelayMs)
						}
					},
				}, "hello")
				if err != nil || calls != 2 || res.Text != "ok" || time.Since(start) != tc.want || !slices.Equal(waits, []int64{tc.want.Milliseconds()}) {
					t.Fatalf("text=%q err=%v calls=%d waits=%v elapsed=%v want=%v", res.Text, err, calls, waits, time.Since(start), tc.want)
				}
			})
		})
	}
}

func runProposalRecovery(t *testing.T, ctx context.Context, opts Options, reply func(call int) (int, string)) (Result, []time.Duration, []Event, error) {
	t.Helper()
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.WorkDir == "" {
		opts.WorkDir = t.TempDir()
	}
	if opts.Model == "" {
		opts.Model = "mock"
	}
	start := time.Now()
	var times []time.Duration
	calls := 0
	var events []Event
	client := llm.NewRetryClient(&llm.AnthropicClient{BaseURL: "http://localhost", APIKey: "test", HTTPClient: &http.Client{Transport: recoveryTransport(func(*http.Request) (*http.Response, error) {
		calls++
		times = append(times, time.Since(start))
		status, payload := reply(calls)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
	})}})
	client.MaxRetries = 0
	opts.Client = client
	onEvent := opts.OnEvent
	opts.OnEvent = func(ev Event) {
		events = append(events, ev)
		if onEvent != nil {
			onEvent(ev)
		}
	}
	res, err := Run(ctx, opts, "hello")
	return res, times, events, err
}

func proposalRetryEvents(events []Event) []Event {
	var retries []Event
	for _, ev := range events {
		if ev.Type == EventRetry || ev.Type == EventRetryReady {
			retries = append(retries, ev)
		}
	}
	return retries
}

func TestProviderResumeProposalGoOnlyAndAbstain(t *testing.T) {
	for _, tc := range []struct {
		name       string
		withSource bool
	}{
		{"go-only", false},
		{"abstain", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				sourceCalls := 0
				var inputs []RecoveryProposalInput
				var source RecoveryProposalSource
				if tc.withSource {
					source = func(context.Context) (RecoveryProposalSnapshot, error) {
						sourceCalls++
						return RecoveryProposalSnapshot{
							Current: func(context.Context) bool { return true },
							Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
								func(_ context.Context, in RecoveryProposalInput) (RecoveryProposalDecision, error) {
									inputs = append(inputs, in)
									return RecoveryProposalDecision{}, nil
								},
							},
						}, nil
					}
				}
				var retryDelays []int64
				res, times, events, err := runProposalRecovery(t, t.Context(), Options{
					ProviderResume:    ProviderResumePolicy{Delay: time.Minute, MaxDelay: time.Minute},
					RecoveryProposals: source,
					OnEvent: func(ev Event) {
						if ev.Type == EventRetry && ev.RetryPhase == ProviderResumePhase {
							retryDelays = append(retryDelays, ev.DelayMs)
						}
					},
				}, func(call int) (int, string) {
					if call == 1 {
						return http.StatusServiceUnavailable, "busy"
					}
					return http.StatusOK, `{"content":[{"type":"text","text":"ok"}]}`
				})
				wantInputs := []RecoveryProposalInput{{Reason: "provider_unavailable", Attempt: 1}}
				if err != nil || res.Text != "ok" || res.Outcome.Retries != 1 ||
					!slices.Equal(times, []time.Duration{0, time.Minute}) ||
					!slices.Equal(retryDelays, []int64{60_000}) || len(proposalRetryEvents(events)) != 2 {
					t.Fatalf("result=%q err=%v times=%v delays=%v events=%v", res.Text, err, times, retryDelays, events)
				}
				if tc.withSource {
					if sourceCalls != 1 || !slices.Equal(inputs, wantInputs) {
						t.Fatalf("source calls=%d inputs=%+v, want %+v", sourceCalls, inputs, wantInputs)
					}
				} else if sourceCalls != 0 || len(inputs) != 0 {
					t.Fatalf("nil source unexpectedly used: calls=%d inputs=%+v", sourceCalls, inputs)
				}
			})
		})
	}
}

func TestProviderResumeProposalDelayAndMaximum(t *testing.T) {
	for _, tc := range []struct {
		name      string
		policy    ProviderResumePolicy
		delays    []int64
		wantRetry time.Duration
	}{
		{"delay extends due", ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second}, []int64{5_000}, 5 * time.Second},
		{"max without sum", ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second}, []int64{2_000, 3_000}, 3 * time.Second},
		{"go delay wins", ProviderResumePolicy{Delay: 10 * time.Second, MaxDelay: 10 * time.Second}, []int64{2_000}, 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var order []int
				source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
					calls := make([]func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error), len(tc.delays))
					for i, delay := range tc.delays {
						i, delay := i, delay
						calls[i] = func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
							order = append(order, i+1)
							return RecoveryProposalDecision{Kind: "delay", DelayMS: delay}, nil
						}
					}
					return RecoveryProposalSnapshot{
						Current: func(context.Context) bool { return true },
						Calls:   calls,
					}, nil
				})
				var retryDelays []int64
				res, times, _, err := runProposalRecovery(t, t.Context(), Options{
					ProviderResume:    tc.policy,
					RecoveryProposals: source,
					OnEvent: func(ev Event) {
						if ev.Type == EventRetry && ev.RetryPhase == ProviderResumePhase {
							retryDelays = append(retryDelays, ev.DelayMs)
						}
					},
				}, func(call int) (int, string) {
					if call == 1 {
						return http.StatusServiceUnavailable, "busy"
					}
					return http.StatusOK, `{"content":[{"type":"text","text":"ok"}]}`
				})
				wantOrder := make([]int, len(tc.delays))
				for i := range wantOrder {
					wantOrder[i] = i + 1
				}
				if err != nil || res.Text != "ok" || !slices.Equal(times, []time.Duration{0, tc.wantRetry}) ||
					!slices.Equal(retryDelays, []int64{int64(tc.wantRetry / time.Millisecond)}) || !slices.Equal(order, wantOrder) {
					t.Fatalf("result=%q err=%v times=%v delays=%v order=%v, want retry=%v", res.Text, err, times, retryDelays, order, tc.wantRetry)
				}
			})
		})
	}
}

func TestProviderResumeProposalFailClosed(t *testing.T) {
	always503 := func(int) (int, string) { return http.StatusServiceUnavailable, "busy" }
	current := func(context.Context) bool { return true }
	for _, tc := range []struct {
		name   string
		source RecoveryProposalSource
	}{
		{
			name: "deny",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: current, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{Kind: "deny"}, nil
					},
				}}, nil
			},
		},
		{
			name: "source error",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{}, errors.New("private source failure")
			},
		},
		{
			name: "callback error",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: current, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{}, errors.New("private callback failure")
					},
				}}, nil
			},
		},
		{
			name: "unknown kind",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: current, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{Kind: "retry"}, nil
					},
				}}, nil
			},
		},
		{
			name: "nil current",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{}, nil
			},
		},
		{
			name: "too many callbacks",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				calls := make([]func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error), maxRecoveryProposalParticipants+1)
				for i := range calls {
					calls[i] = func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{}, nil
					}
				}
				return RecoveryProposalSnapshot{Current: current, Calls: calls}, nil
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				res, times, events, err := runProposalRecovery(t, t.Context(), Options{
					ProviderResume:    ProviderResumePolicy{Delay: time.Minute, MaxDelay: time.Minute},
					RecoveryProposals: tc.source,
				}, always503)
				var providerErr *llm.HTTPError
				if err == nil || !errors.As(err, &providerErr) || providerErr.StatusCode != http.StatusServiceUnavailable ||
					strings.Contains(err.Error(), "proposal") || strings.Contains(err.Error(), "private") ||
					!slices.Equal(times, []time.Duration{0}) || len(proposalRetryEvents(events)) != 0 ||
					time.Since(start) != 0 || res.Text != "" || res.Outcome.Retries != 0 {
					t.Fatalf("result=%q err=%v times=%v events=%v elapsed=%v", res.Text, err, times, events, time.Since(start))
				}
			})
		})
	}
}

func TestProviderResumeProposalStaleCurrentStopsBeforeSend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		staleAt := start.Add(5 * time.Second)
		source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
			return RecoveryProposalSnapshot{
				Current: func(context.Context) bool { return time.Now().Before(staleAt) },
				Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{Kind: "delay", DelayMS: 10_000}, nil
					},
				},
			}, nil
		})
		res, times, events, err := runProposalRecovery(t, t.Context(), Options{
			ProviderResume:    ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second},
			RecoveryProposals: source,
		}, func(int) (int, string) { return http.StatusServiceUnavailable, "busy" })
		var providerErr *llm.HTTPError
		retries := proposalRetryEvents(events)
		if !errors.As(err, &providerErr) || providerErr.StatusCode != http.StatusServiceUnavailable ||
			!slices.Equal(times, []time.Duration{0}) || time.Since(start) != 10*time.Second ||
			len(retries) != 2 || retries[0].Type != EventRetry || retries[0].DelayMs != 10_000 || retries[1].Type != EventRetryReady ||
			res.Text != "" || res.Outcome.Retries != 1 {
			t.Fatalf("result=%q err=%v times=%v retries=%+v elapsed=%v", res.Text, err, times, retries, time.Since(start))
		}
	})
}

func TestProviderResumeProposalAttemptsAndReason(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var inputs []RecoveryProposalInput
		source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
			return RecoveryProposalSnapshot{
				Current: func(context.Context) bool { return true },
				Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(_ context.Context, in RecoveryProposalInput) (RecoveryProposalDecision, error) {
						inputs = append(inputs, in)
						return RecoveryProposalDecision{}, nil
					},
				},
			}, nil
		})
		res, times, _, err := runProposalRecovery(t, t.Context(), Options{
			ProviderResume:    ProviderResumePolicy{Delay: time.Second, MaxDelay: 10 * time.Second},
			RecoveryProposals: source,
		}, func(call int) (int, string) {
			if call <= 2 {
				return http.StatusServiceUnavailable, "busy"
			}
			return http.StatusOK, `{"content":[{"type":"text","text":"ok"}]}`
		})
		wantInputs := []RecoveryProposalInput{
			{Reason: "provider_unavailable", Attempt: 1},
			{Reason: "provider_unavailable", Attempt: 2},
		}
		if err != nil || res.Text != "ok" || res.Outcome.Retries != 2 ||
			!slices.Equal(times, []time.Duration{0, time.Second, 3 * time.Second}) ||
			!slices.Equal(inputs, wantInputs) {
			t.Fatalf("result=%q err=%v times=%v inputs=%+v", res.Text, err, times, inputs)
		}
	})
}

func TestProviderResumeProposalCanceledContext(t *testing.T) {
	t.Run("during wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{
					Current: func(context.Context) bool { return true },
					Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
						func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
							return RecoveryProposalDecision{Kind: "delay", DelayMS: 5_000}, nil
						},
					},
				}, nil
			})
			start := time.Now()
			res, times, events, err := runProposalRecovery(t, ctx, Options{
				ProviderResume:    ProviderResumePolicy{Delay: time.Second, MaxDelay: time.Second},
				RecoveryProposals: source,
				OnEvent: func(ev Event) {
					if ev.Type == EventRetry && ev.RetryPhase == ProviderResumePhase {
						cancel()
					}
				},
			}, func(int) (int, string) { return http.StatusServiceUnavailable, "busy" })
			if !errors.Is(err, context.Canceled) || !slices.Equal(times, []time.Duration{0}) ||
				time.Since(start) != 0 || res.Text != "" || len(proposalRetryEvents(events)) != 2 {
				t.Fatalf("result=%q err=%v times=%v events=%v elapsed=%v", res.Text, err, times, events, time.Since(start))
			}
		})
	})
	t.Run("during source", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			sourceCalls := 0
			source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
				sourceCalls++
				cancel()
				return RecoveryProposalSnapshot{Current: func(context.Context) bool { return true }}, nil
			})
			start := time.Now()
			res, times, events, err := runProposalRecovery(t, ctx, Options{
				ProviderResume:    ProviderResumePolicy{Delay: time.Minute, MaxDelay: time.Minute},
				RecoveryProposals: source,
			}, func(int) (int, string) { return http.StatusServiceUnavailable, "busy" })
			if !errors.Is(err, context.Canceled) || !slices.Equal(times, []time.Duration{0}) ||
				sourceCalls != 1 || len(proposalRetryEvents(events)) != 0 || time.Since(start) != 0 || res.Text != "" {
				t.Fatalf("result=%q err=%v times=%v sourceCalls=%d events=%v elapsed=%v", res.Text, err, times, sourceCalls, events, time.Since(start))
			}
		})
	})
}

func TestProviderResumeProposalHeadlessDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sourceCalls := 0
		source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
			sourceCalls++
			return RecoveryProposalSnapshot{
				Current: func(context.Context) bool { return true },
				Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{}, nil
					},
				},
			}, nil
		})
		start := time.Now()
		res, times, events, err := runProposalRecovery(t, WithHeadlessProviderResume(context.Background()), Options{
			ProviderResume:    ProviderResumePolicy{Delay: 8 * time.Minute, MaxDelay: 12 * time.Minute},
			RecoveryProposals: source,
		}, func(int) (int, string) { return http.StatusServiceUnavailable, "busy" })
		var providerErr *llm.HTTPError
		if !errors.As(err, &providerErr) || providerErr.StatusCode != http.StatusServiceUnavailable ||
			!slices.Equal(times, []time.Duration{0, 8 * time.Minute}) || sourceCalls != 1 ||
			time.Since(start) != 8*time.Minute || res.Outcome.Retries != 1 ||
			len(proposalRetryEvents(events)) != 2 || res.Text != "" {
			t.Fatalf("result=%q err=%v times=%v sourceCalls=%d events=%v elapsed=%v retries=%d", res.Text, err, times, sourceCalls, events, time.Since(start), res.Outcome.Retries)
		}
	})
}

func TestProviderResumeProposalNotCalledAfterPreflightPolicyChange(t *testing.T) {
	engine := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	sourceCalls := 0
	source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
		sourceCalls++
		return RecoveryProposalSnapshot{Current: func(context.Context) bool { return true }}, nil
	})
	res, times, _, err := runProposalRecovery(t, t.Context(), Options{
		Redaction:         engine,
		ProviderResume:    ProviderResumePolicy{Delay: time.Minute, MaxDelay: time.Minute},
		RecoveryProposals: source,
	}, func(call int) (int, string) {
		if call == 1 {
			engine.SetPolicy(redact.PolicySend)
			return http.StatusServiceUnavailable, "busy"
		}
		return http.StatusOK, "{\"content\":[{\"type\":\"text\",\"text\":\"unexpected\"}]}"
	})
	if err == nil || sourceCalls != 0 || len(times) != 1 || res.Text != "" {
		t.Fatalf("result=%q err=%v sourceCalls=%d times=%v", res.Text, err, sourceCalls, times)
	}
}

// EOF: "provider_resume_test.go"
