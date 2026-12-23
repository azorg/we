// File: "web_boundary_test.go"

package tools

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type webTestTransport func(*http.Request) (*http.Response, error)

func (f webTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSearXNGResponseHandling(t *testing.T) {
	t.Setenv("WE_OFFLINE", "")
	t.Setenv("WE_WEB_SEARXNG_URL", "https://search.example.org/")
	const query = "tea & cake"
	connErr := errors.New("test connection failed")
	for _, tc := range []struct {
		name         string
		status       int
		body         string
		transportErr error
		wantErr      string
		wantHits     []webSearchHit
	}{
		{name: "success", status: http.StatusOK, body: `{"results":[{"title":"  Tea & cake  ","url":"https://example.org/menu","content":"Fresh   today"},{"title":"Another","url":"https://example.org/other"}]}`, wantHits: []webSearchHit{{Title: "Tea & cake", URL: "https://example.org/menu", Snippet: "Fresh today"}}},
		{name: "unavailable", status: http.StatusServiceUnavailable, wantErr: "searxng: HTTP 503"},
		{name: "malformed JSON", status: http.StatusOK, body: `{"results":`, wantErr: "searxng: invalid JSON response"},
		{name: "connection failure", transportErr: connErr, wantErr: `Get "https://search.example.org/search?q=tea+%26+cake&format=json": test connection failed`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			ctx := WithWebTransport(context.Background(), webTestTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodGet || req.URL.String() != "https://search.example.org/search?q=tea+%26+cake&format=json" || req.Header.Get("User-Agent") != webUserAgent || req.Header.Get("Accept") != "*/*" {
					t.Errorf("unexpected search request: %s %s, headers %v", req.Method, req.URL, req.Header)
				}
				if tc.transportErr != nil {
					return nil, tc.transportErr
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			}))
			source, hits, err := webSearch(ctx, query, 1)
			if calls != 1 {
				t.Errorf("HTTP calls = %d, want 1", calls)
			}
			if tc.wantErr != "" {
				if source != "" || hits != nil || err == nil || err.Error() != tc.wantErr {
					t.Errorf("search = %q, %+v, %v; want empty result and %q", source, hits, err, tc.wantErr)
				}
				if tc.transportErr != nil && !errors.Is(err, tc.transportErr) {
					t.Errorf("no wrapped transport cause: %v", err)
				}
			} else if source != "searxng" || !reflect.DeepEqual(hits, tc.wantHits) || err != nil {
				t.Errorf("search = %q, %+v, %v; want searxng, %+v, nil", source, hits, err, tc.wantHits)
			}
		})
	}
}

// EOF: "web_boundary_test.go"
