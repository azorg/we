// File: "proxy.go"

package proxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// HTTPDefaultPort is the default TCP port for http:// proxy URLs.
	HTTPDefaultPort = 3128

	// SOCKS5DefaultPort is the default TCP port for socks5:// proxy URLs.
	SOCKS5DefaultPort = 1080
)

// Config is a parsed and validated proxy endpoint.
type Config struct {
	// Scheme is the normalized lowercase proxy scheme: http or socks5.
	Scheme string

	// Host is the proxy host name or IP address without IPv6 brackets.
	Host string

	// Port is the effective TCP port (default 3128 for HTTP, 1080 for SOCKS5).
	Port int

	// Username is the decoded proxy login name; empty for an anonymous proxy.
	Username string

	// Password is the decoded proxy password; empty for an anonymous proxy.
	Password string
}

// Parse validates raw as an http:// or socks5:// proxy URL and returns its
// parsed components. It accepts either anonymous proxies or complete
// username/password credentials (both non-empty) and rejects paths, queries,
// fragments, unsupported schemes, partial credentials and invalid ports.
// Errors never include a password or the raw URL.
func Parse(raw string) (Config, error) {
	if strings.TrimSpace(raw) == "" {
		return Config{}, errors.New("proxy: proxy URL is required")
	}
	if raw != strings.TrimSpace(raw) {
		return Config{}, errors.New("proxy: proxy URL must not contain leading or trailing whitespace")
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return Config{}, errors.New("proxy: proxy URL must not contain whitespace")
	}
	if idx := strings.Index(raw, "://"); idx >= 0 && strings.ContainsAny(raw[idx+3:], "?#") {
		return Config{}, errors.New("proxy: proxy URL must not contain a path, query or fragment")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Config{}, errors.New("proxy: invalid proxy URL (want http://[user:password@]host[:port] or socks5://[user:password@]host[:port])")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "socks5" {
		return Config{}, errors.New("proxy: unsupported proxy scheme (allowed: http, socks5)")
	}
	if u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || u.Path != "" {
		return Config{}, errors.New("proxy: proxy URL must not contain a path, query or fragment")
	}
	if u.Host == "" || u.Hostname() == "" {
		return Config{}, errors.New("proxy: proxy host is required")
	}
	if strings.ContainsAny(u.Host, "?#") || strings.HasSuffix(u.Host, ":") || strings.HasSuffix(u.Host, "@") {
		return Config{}, errors.New("proxy: invalid proxy host or port")
	}
	host := u.Hostname()
	if host == "" || strings.ContainsAny(host, " \t\r\n/@") {
		return Config{}, errors.New("proxy: invalid proxy host")
	}
	port := HTTPDefaultPort
	if scheme == "socks5" {
		port = SOCKS5DefaultPort
	}
	if portStr := u.Port(); portStr != "" {
		for _, r := range portStr {
			if r < '0' || r > '9' {
				return Config{}, errors.New("proxy: invalid proxy port (want 1..65535)")
			}
		}
		n, perr := strconv.Atoi(portStr)
		if perr != nil || n < 1 || n > 65535 {
			return Config{}, errors.New("proxy: invalid proxy port (want 1..65535)")
		}
		port = n
	}
	cfg := Config{Scheme: scheme, Host: host, Port: port}
	if u.User != nil {
		username := u.User.Username()
		password, hasPassword := u.User.Password()
		if username == "" || !hasPassword || password == "" {
			return Config{}, errors.New("proxy: proxy credentials require non-empty username and password")
		}
		if scheme == "socks5" && (len(username) > 255 || len(password) > 255) {
			return Config{}, errors.New("proxy: SOCKS5 username and password must be at most 255 bytes")
		}
		cfg.Username = username
		cfg.Password = password
	}
	return cfg, nil
}

// Address returns the proxy host and port as host:port (IPv6 bracketed).
func (c Config) Address() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// HasAuth reports whether the proxy has username/password credentials.
func (c Config) HasAuth() bool {
	return c.Username != "" && c.Password != ""
}

// URL returns the proxy URL including userinfo when credentials are set.
func (c Config) URL() *url.URL {
	u := &url.URL{Scheme: c.Scheme, Host: c.Address()}
	if c.HasAuth() {
		u.User = url.UserPassword(c.Username, c.Password)
	}
	return u
}

// Redact returns the proxy URL without credentials, or a safe placeholder for
// invalid input. It never returns a password or the raw input.
func Redact(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	cfg, err := Parse(raw)
	if err != nil {
		return "<invalid proxy>"
	}
	return cfg.Redacted()
}

// Redacted returns scheme://host:port without credentials.
func (c Config) Redacted() string {
	if c.Scheme == "" || c.Host == "" {
		return ""
	}
	return c.Scheme + "://" + c.Address()
}

// NewTransport constructs an HTTP transport configured for the proxy in raw.
// For http:// proxies it clones http.DefaultTransport and sets Proxy so Go
// handles absolute HTTP requests, CONNECT tunnels and Basic Proxy-Authorization
// from userinfo. For socks5:// proxies it clones http.DefaultTransport, clears
// the environment-derived Proxy, and routes dials through a SOCKS5 client.
// TLS verification and the default transport timeouts/keepalives are retained.
func NewTransport(raw string) (*http.Transport, error) {
	cfg, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	if ok && base != nil {
		base = base.Clone()
	} else {
		base = &http.Transport{}
	}
	if cfg.Scheme == "http" {
		base.Proxy = http.ProxyURL(cfg.URL())
		return base, nil
	}
	dial := base.DialContext
	if dial == nil {
		dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
		dial = dialer.DialContext
	}
	base.Proxy = nil
	base.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return cfg.dialSOCKS5(ctx, dial, addr)
	}
	return base, nil
}

// EOF: "proxy.go"
