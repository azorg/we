package proxy // import "github.com/azorg/we/pkg/proxy"

Package proxy implements parsing, validation and transport construction for HTTP
and SOCKS5 LLM proxies using only the Go standard library.

The package supports proxy URLs of the form http://[user:password@]host[:port]
(default port 3128) and socks5://[user:password@]host[:port] (default port
1080). Anonymous proxies omit the userinfo component. Parsing is fail-closed and
error messages never contain a proxy password or the full raw URL.

The SOCKS5 client protocol adaptation in socks5.go is derived
from the public cnet/pkg/proxy/socks5 package at revision
ff43d2bd5d908f3ab5ea8395f32a034b3363a2ee, adapted to the local coding standard
with no external dependencies.

CONSTANTS

const (
	// HTTPDefaultPort is the default TCP port for http:// proxy URLs.
	HTTPDefaultPort = 3128

	// SOCKS5DefaultPort is the default TCP port for socks5:// proxy URLs.
	SOCKS5DefaultPort = 1080
)

FUNCTIONS

func NewTransport(raw string) (*http.Transport, error)
    NewTransport constructs an HTTP transport configured for the proxy in raw.
    For http:// proxies it clones http.DefaultTransport and sets Proxy
    so Go handles absolute HTTP requests, CONNECT tunnels and Basic
    Proxy-Authorization from userinfo. For socks5:// proxies it clones
    http.DefaultTransport, clears the environment-derived Proxy, and routes
    dials through a SOCKS5 client. TLS verification and the default transport
    timeouts/keepalives are retained.

func Redact(raw string) string
    Redact returns the proxy URL without credentials, or a safe placeholder for
    invalid input. It never returns a password or the raw input.


TYPES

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
    Config is a parsed and validated proxy endpoint.

func Parse(raw string) (Config, error)
    Parse validates raw as an http:// or socks5:// proxy URL and returns
    its parsed components. It accepts either anonymous proxies or complete
    username/password credentials (both non-empty) and rejects paths, queries,
    fragments, unsupported schemes, partial credentials and invalid ports.
    Errors never include a password or the raw URL.

func (c Config) Address() string
    Address returns the proxy host and port as host:port (IPv6 bracketed).

func (c Config) HasAuth() bool
    HasAuth reports whether the proxy has username/password credentials.

func (c Config) Redacted() string
    Redacted returns scheme://host:port without credentials.

func (c Config) URL() *url.URL
    URL returns the proxy URL including userinfo when credentials are set.

