// File: "client.go"

package llm

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/azorg/we/pkg/proxy"
	"github.com/azorg/we/version"
)

// MessagesClient is the provider-neutral messages client contract.
type MessagesClient interface {
	// Messages performs one Messages API request.
	Messages(ctx context.Context, req Request) (*Response, error)
}

// ProviderSpec configures one provider client created by NewClient.
type ProviderSpec struct {
	// API is the API identifier (canonical or alias).
	API string

	// BaseURL overrides the API base URL; empty uses the API default.
	BaseURL string

	// APIKey is the provider credential (may be empty for local providers).
	APIKey string

	// Headers are extra HTTP headers sent with each request.
	Headers map[string]string

	// SessionID is the optional provider session/routing identifier.
	SessionID string

	// HTTPClient overrides the default HTTP client (tests/timeouts).
	HTTPClient *http.Client

	// Timeout overrides the default 90s HTTP timeout when HTTPClient is nil.
	// It bounds the total exchange for non-streaming requests and the
	// response-header/idle budget for streaming requests.
	Timeout time.Duration

	// ConnectTimeout bounds TCP/TLS connection setup for streaming requests
	// (zero uses Timeout or the default 90s budget).
	ConnectTimeout time.Duration

	// IdleTimeout bounds silence between streaming events (zero uses Timeout
	// or the default 90s budget).
	IdleTimeout time.Duration

	// Proxy is the effective HTTP/SOCKS5 proxy URL (http:// or socks5://) from
	// configuration; empty uses environment proxy behavior via DefaultTransport.
	Proxy string

	// TLSInsecure disables TLS certificate verification for this provider
	// client (explicit opt-in from models.yaml tls-insecure, REQ-CFG-021);
	// false keeps the default certificate verification.
	TLSInsecure bool
}

// NewClient creates a provider adapter for spec and model.
func newRawClient(spec ProviderSpec, model string) (MessagesClient, error) {
	if strings.TrimSpace(model) == "" {
		return nil, ErrMissingModel
	}
	api, ok := NormalizeAPI(spec.API)
	if !ok {
		return nil, fmt.Errorf("llm: unsupported api %q", spec.API)
	}
	base := strings.TrimSpace(spec.BaseURL)
	if base == "" {
		base = DefaultBaseURL(api)
	}
	headers := cloneHeaders(spec.Headers)
	userAgent := "we/" + version.BuildInfo()
	switch api {
	case APIAnthropicMessages:
		session := spec.SessionID
		if session == "" {
			session = newSessionID()
		}
		return &AnthropicClient{
			BaseURL:        base,
			APIKey:         spec.APIKey,
			Model:          model,
			SessionID:      session,
			UserAgent:      userAgent,
			HTTPClient:     spec.HTTPClient,
			ConnectTimeout: spec.ConnectTimeout,
			IdleTimeout:    spec.IdleTimeout,
			Headers:        headers,
		}, nil
	case APIOpenAICompletions:
		return &OpenAIClient{
			BaseURL:        base,
			APIKey:         spec.APIKey,
			Model:          model,
			UserAgent:      userAgent,
			HTTPClient:     spec.HTTPClient,
			ConnectTimeout: spec.ConnectTimeout,
			IdleTimeout:    spec.IdleTimeout,
			Headers:        headers,
		}, nil
	case APIGoogleGenerative:
		return &GoogleClient{
			BaseURL:        base,
			APIKey:         spec.APIKey,
			Model:          model,
			UserAgent:      userAgent,
			HTTPClient:     spec.HTTPClient,
			ConnectTimeout: spec.ConnectTimeout,
			IdleTimeout:    spec.IdleTimeout,
			Headers:        headers,
		}, nil
	case APIOllama:
		return &OllamaClient{
			BaseURL:        base,
			APIKey:         spec.APIKey,
			Model:          model,
			UserAgent:      userAgent,
			HTTPClient:     spec.HTTPClient,
			ConnectTimeout: spec.ConnectTimeout,
			IdleTimeout:    spec.IdleTimeout,
			Headers:        headers,
		}, nil
	default:
		return nil, fmt.Errorf("llm: unsupported api %q", spec.API)
	}
}

func cloneHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func defaultHTTPClient(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	// DefaultTransport (used when Transport is nil) honours HTTP(S)_PROXY,
	// NO_PROXY and system TLS settings. Redirects are bounded and cross-host
	// redirects are refused so credentials/custom headers never leak to a
	// foreign domain (REQ-SEC-024). Offline mode blocks non-loopback hosts.
	return &http.Client{
		Timeout:       DefaultHTTPTimeout,
		Transport:     offlineTransport{base: http.DefaultTransport},
		CheckRedirect: safeRedirectPolicy,
	}
}

type offlineTransport struct {
	base http.RoundTripper
}

func (t offlineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if offlineModeEnabled() && !isLoopbackHost(req.URL.Hostname()) {
		return nil, fmt.Errorf("llm: offline mode blocks network request to %s", req.URL.Host)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

func offlineModeEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_OFFLINE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isLoopbackHost(host string) bool {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func safeRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("llm: too many redirects")
	}
	if len(via) == 0 {
		return nil
	}
	orig := via[0].URL
	if !strings.EqualFold(orig.Scheme, req.URL.Scheme) || !strings.EqualFold(orig.Host, req.URL.Host) {
		return fmt.Errorf("llm: cross-host redirect refused (%s -> %s)", orig.Host, req.URL.Host)
	}
	return nil
}

func applyHeaders(req *http.Request, headers map[string]string) {
	for k, v := range headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}
}

// ErrEmptyResponse is returned when a provider response has no usable output.
var ErrEmptyResponse = errors.New("llm: empty provider response")

// NewClient constructs the provider client and wraps it with the bounded
// transient-retry policy (429/502/503/504 and network errors before output).
func NewClient(spec ProviderSpec, model string) (MessagesClient, error) {
	if spec.HTTPClient == nil && (spec.Timeout > 0 || strings.TrimSpace(spec.Proxy) != "" || spec.TLSInsecure) {
		timeout := spec.Timeout
		if timeout <= 0 {
			timeout = DefaultHTTPTimeout
		}
		var base = http.DefaultTransport
		if raw := strings.TrimSpace(spec.Proxy); raw != "" {
			transport, err := proxy.NewTransport(raw)
			if err != nil {
				return nil, fmt.Errorf("llm: invalid proxy: %w", err)
			}
			base = transport
		}
		if spec.TLSInsecure {
			base = insecureTLSTransport(base)
			warnTLSInsecure(spec.BaseURL)
		}
		spec.HTTPClient = &http.Client{
			Timeout:       timeout,
			Transport:     offlineTransport{base: base},
			CheckRedirect: safeRedirectPolicy,
		}
	}
	inner, err := newRawClient(spec, model)
	if err != nil {
		return nil, err
	}
	return NewRetryClient(inner), nil
}

// insecureTLSTransport clones the transport and disables TLS certificate
// verification for the explicit tls-insecure opt-in (REQ-CFG-021). Timeouts,
// proxy settings and the redirect policy of the caller are preserved.
func insecureTLSTransport(rt http.RoundTripper) http.RoundTripper {
	tr, ok := rt.(*http.Transport)
	if !ok || tr == nil {
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok || base == nil {
			base = &http.Transport{}
		}
		tr = base
	}
	clone := tr.Clone()
	cfg := &tls.Config{}
	if clone.TLSClientConfig != nil {
		cfg = clone.TLSClientConfig.Clone()
	}
	// #nosec G402 -- explicit tls-insecure user opt-in (REQ-CFG-021) logs a warning
	cfg.InsecureSkipVerify = true
	clone.TLSClientConfig = cfg
	return clone
}

// tlsInsecureWarned records endpoints that already produced the tls-insecure
// warning so the log is written once per endpoint per process.
var tlsInsecureWarned sync.Map

// warnTLSInsecure logs one warning per endpoint when TLS verification is
// disabled by the explicit tls-insecure opt-in (REQ-CFG-021).
func warnTLSInsecure(baseURL string) {
	key := strings.TrimSpace(baseURL)
	if _, loaded := tlsInsecureWarned.LoadOrStore(key, true); loaded {
		return
	}
	slog.Warn("llm: TLS certificate verification disabled (tls-insecure)", "base_url", key)
}

// EOF: "client.go"
