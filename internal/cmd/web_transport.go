// File: "web_transport.go"

package cmd

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/proxy"
)

// webTransportFromConfig builds the HTTP transport for built-in web tools from
// the global http-proxy setting. An empty proxy keeps http.DefaultTransport
// (HTTP(S)_PROXY/NO_PROXY environment behavior).
func webTransportFromConfig(cfg config.Config) (http.RoundTripper, error) {
	raw := strings.TrimSpace(cfg.HTTPProxy)
	if raw == "" {
		return nil, nil
	}
	tr, err := proxy.NewTransport(raw)
	if err != nil {
		return nil, fmt.Errorf("web: invalid proxy: %w", err)
	}
	return tr, nil
}

// withWebTransport attaches the configured web transport to ctx for tool calls.
func withWebTransport(ctx context.Context, cfg config.Config) (context.Context, error) {
	tr, err := webTransportFromConfig(cfg)
	if err != nil {
		return ctx, err
	}
	if tr == nil {
		return ctx, nil
	}
	return tools.WithWebTransport(ctx, tr), nil
}

// EOF: "web_transport.go"
