// File: "proxy_test.go"

package proxy

import (
	"crypto/tls"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseValidAndDefaults(t *testing.T) {
	cases := []struct {
		raw      string
		scheme   string
		host     string
		port     int
		username string
		password string
		address  string
		redacted string
	}{
		{"http://proxy.example", "http", "proxy.example", 3128, "", "", "proxy.example:3128", "http://proxy.example:3128"},
		{"HTTP://user:pass@proxy.example:8080", "http", "proxy.example", 8080, "user", "pass", "proxy.example:8080", "http://proxy.example:8080"},
		{"http://user%3A1:p%40ss@127.0.0.1:3128", "http", "127.0.0.1", 3128, "user:1", "p@ss", "127.0.0.1:3128", "http://127.0.0.1:3128"},
		{"socks5://proxy.example", "socks5", "proxy.example", 1080, "", "", "proxy.example:1080", "socks5://proxy.example:1080"},
		{"SOCKS5://user:pass@[2001:db8::1]:1081", "socks5", "2001:db8::1", 1081, "user", "pass", "[2001:db8::1]:1081", "socks5://[2001:db8::1]:1081"},
		{"http://[::1]", "http", "::1", 3128, "", "", "[::1]:3128", "http://[::1]:3128"},
	}
	for _, tc := range cases {
		got, err := Parse(tc.raw)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.raw, err)
		}
		if got.Scheme != tc.scheme || got.Host != tc.host || got.Port != tc.port ||
			got.Username != tc.username || got.Password != tc.password {
			t.Errorf("Parse(%q) = %+v", tc.raw, got)
		}
		if got.Address() != tc.address {
			t.Errorf("Address(%q) = %q, want %q", tc.raw, got.Address(), tc.address)
		}
		if got.Redacted() != tc.redacted || Redact(tc.raw) != tc.redacted {
			t.Errorf("Redact(%q) = %q / %q, want %q", tc.raw, got.Redacted(), Redact(tc.raw), tc.redacted)
		}
		if got.HasAuth() != (tc.username != "") {
			t.Errorf("HasAuth(%q) = %v", tc.raw, got.HasAuth())
		}
		u := got.URL()
		if u == nil || u.Scheme != tc.scheme || u.Host != tc.address {
			t.Errorf("URL(%q) = %v", tc.raw, u)
		}
		if tc.username == "" {
			if u.User != nil {
				t.Errorf("anonymous URL(%q) has userinfo %v", tc.raw, u.User)
			}
		} else if u.User == nil || u.User.Username() != tc.username {
			t.Errorf("URL(%q) userinfo = %v", tc.raw, u.User)
		}
	}
	if Redact("") != "" {
		t.Errorf("Redact(empty) = %q, want empty", Redact(""))
	}
}

func TestParseRejectsInvalidFailClosedWithoutSecrets(t *testing.T) {
	password := "SuperSecretProxyPass-987"
	raws := []string{
		"",
		"   ",
		"http://",
		"http://:3128",
		"https://user:" + password + "@proxy.example:443",
		"socks4://user:" + password + "@proxy.example:1080",
		"socks5h://user:" + password + "@proxy.example:1080",
		"proxy.example:3128",
		"http://user:" + password + "@proxy.example/path",
		"http://user:" + password + "@proxy.example/",
		"http://user:" + password + "@proxy.example?x=1",
		"http://user:" + password + "@proxy.example?",
		"http://user:" + password + "@proxy.example#frag",
		"http://user:" + password + "@proxy.example#",
		"http://user@" + password + "@proxy.example",
		"http://user@proxy.example",
		"http://:" + password + "@proxy.example",
		"http://user:@proxy.example",
		"http://@proxy.example",
		"http://proxy.example:",
		"http://proxy.example:0",
		"http://proxy.example:65536",
		"http://proxy.example:abc",
		"http://proxy.example:+80",
		"http://proxy.example: 80",
		"http://user:" + password + "@",
		"http://[::1",
		"http://proxy example:3128",
		" socks5://user:" + password + "@proxy.example",
		"socks5://" + strings.Repeat("u", 256) + ":" + password + "@proxy.example",
		"socks5://user:" + strings.Repeat(password, 30) + "@proxy.example",
	}
	for _, raw := range raws {
		cfg, err := Parse(raw)
		if err == nil {
			t.Errorf("Parse(%q) unexpectedly succeeded: %+v", raw, cfg)
			continue
		}
		msg := err.Error()
		if password != "" && strings.Contains(msg, password) {
			t.Errorf("Parse(%q) error leaks password: %v", raw, err)
		}
		if len(raw) > 10 && strings.TrimSpace(raw) != "" && strings.Contains(msg, raw) {
			t.Errorf("Parse(%q) error leaks raw URL: %v", raw, err)
		}
		red := Redact(raw)
		if password != "" && strings.Contains(red, password) {
			t.Errorf("Redact(%q) leaks password: %q", raw, red)
		}
		if strings.Contains(red, "proxy.example") && strings.Contains(raw, "proxy.example") && strings.Contains(raw, "/path") {
			t.Errorf("Redact(%q) returned raw URL: %q", raw, red)
		}
	}
	// Redact of an invalid URL never returns the input.
	bad := "https://user:" + password + "@proxy.example"
	if got := Redact(bad); got != "<invalid proxy>" || strings.Contains(got, password) {
		t.Errorf("Redact(invalid) = %q", got)
	}
	// Boundary credentials and ports are accepted.
	if c, err := Parse("socks5://" + strings.Repeat("u", 255) + ":" + strings.Repeat("p", 255) + "@proxy.example:1"); err != nil || !c.HasAuth() {
		t.Errorf("Parse 255-byte credentials: %+v err=%v", c, err)
	}
	if c, err := Parse("http://proxy.example:65535"); err != nil || c.Port != 65535 {
		t.Errorf("Parse port 65535: %+v err=%v", c, err)
	}
}

func TestHTTPProxyPlainAndConnectAuthAndAnonymous(t *testing.T) {
	dest := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("secure-ok"))
	}))
	defer dest.Close()

	const password = "http-proxy-secret-123"
	var gotAuth []string
	var connectAuth []string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			connectAuth = append(connectAuth, r.Header.Get("Proxy-Authorization"))
			handleConnect(t, w, r)
			return
		}
		gotAuth = append(gotAuth, r.Header.Get("Proxy-Authorization"))
		if r.URL.Host != "target.invalid" && !strings.Contains(r.Host, "target.invalid") {
			t.Errorf("plain proxy request host = %q URL=%v", r.Host, r.URL)
		}
		_, _ = w.Write([]byte("plain-ok"))
	}))
	defer proxySrv.Close()
	proxyAddr := strings.TrimPrefix(proxySrv.URL, "http://")

	// Authenticated HTTP proxy: plain request gets Basic header; CONNECT too.
	tr, err := NewTransport("http://user:" + password + "@" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Proxy == nil || tr.TLSClientConfig != nil && tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatalf("http transport proxy/TLS not configured safely: %+v", tr)
	}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	resp, err := client.Get("http://target.invalid/plain")
	if err != nil {
		t.Fatalf("plain HTTP via proxy: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "plain-ok" {
		t.Fatalf("plain body = %q", body)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:"+password))
	if len(gotAuth) != 1 || gotAuth[0] != wantAuth {
		t.Fatalf("plain Proxy-Authorization = %v, want %q", gotAuth, wantAuth)
	}
	tr.TLSClientConfig = dest.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	resp, err = client.Get(dest.URL + "/secure")
	if err != nil {
		t.Fatalf("HTTPS CONNECT via proxy: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "secure-ok" {
		t.Fatalf("secure body = %q", body)
	}
	if len(connectAuth) != 1 || connectAuth[0] != wantAuth {
		t.Fatalf("CONNECT Proxy-Authorization = %v, want %q", connectAuth, wantAuth)
	}

	// Anonymous proxy: no Proxy-Authorization header on plain or CONNECT.
	gotAuth = nil
	connectAuth = nil
	anon, err := NewTransport("http://" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	anonClient := &http.Client{Transport: anon, Timeout: 5 * time.Second}
	resp, err = anonClient.Get("http://target.invalid/plain")
	if err != nil {
		t.Fatalf("anonymous plain proxy: %v", err)
	}
	resp.Body.Close()
	anon.TLSClientConfig = dest.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	resp, err = anonClient.Get(dest.URL + "/secure")
	if err != nil {
		t.Fatalf("anonymous CONNECT proxy: %v", err)
	}
	resp.Body.Close()
	if len(gotAuth) != 1 || gotAuth[0] != "" || len(connectAuth) != 1 || connectAuth[0] != "" {
		t.Fatalf("anonymous proxy sent auth: plain=%v connect=%v", gotAuth, connectAuth)
	}
	if _, err := NewTransport("https://user:" + password + "@" + proxyAddr); err == nil {
		t.Fatalf("unsupported proxy scheme accepted")
	}
}

func handleConnect(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	hj, ok := w.(http.Hijacker)
	if !ok {
		t.Errorf("proxy ResponseWriter does not support hijacking")
		http.Error(w, "no hijack", http.StatusInternalServerError)
		return
	}
	upstream, err := net.DialTimeout("tcp", r.Host, 2*time.Second)
	if err != nil {
		http.Error(w, "dial failed", http.StatusBadGateway)
		return
	}
	conn, buf, err := hj.Hijack()
	if err != nil {
		upstream.Close()
		return
	}
	_, _ = buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
	_ = buf.Flush()
	go func() {
		_, _ = io.Copy(upstream, conn)
		_ = upstream.Close()
	}()
	_, _ = io.Copy(conn, upstream)
	_ = conn.Close()
}

func TestHTTPProxyPercentEncodedCredentialsTransport(t *testing.T) {
	const password = "p@ss:encoded"
	var mu sync.Mutex
	var gotAuth []string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = append(gotAuth, r.Header.Get("Proxy-Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte("ok"))
	}))
	defer proxySrv.Close()
	addr := strings.TrimPrefix(proxySrv.URL, "http://")
	tr, err := NewTransport("http://user%3A1:p%40ss%3Aencoded@" + addr)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	resp, err := client.Get("http://target.invalid/encoded")
	if err != nil {
		t.Fatalf("HTTP proxy with encoded credentials: %v", err)
	}
	resp.Body.Close()
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:1:"+password))
	mu.Lock()
	defer mu.Unlock()
	if len(gotAuth) != 1 || gotAuth[0] != want {
		t.Fatalf("Proxy-Authorization = %v, want %q", gotAuth, want)
	}
}

func TestNewTransportPreservesTLSVerification(t *testing.T) {
	tr, err := NewTransport("http://127.0.0.1:3128")
	if err != nil {
		t.Fatal(err)
	}
	if tr.TLSClientConfig != nil && tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatalf("HTTP proxy transport disabled TLS verification")
	}
	tr2, err := NewTransport("socks5://127.0.0.1:1080")
	if err != nil {
		t.Fatal(err)
	}
	if tr2.TLSClientConfig != nil && tr2.TLSClientConfig.InsecureSkipVerify {
		t.Fatalf("SOCKS5 transport disabled TLS verification")
	}
	if tr2.Proxy != nil {
		t.Fatalf("SOCKS5 transport kept environment Proxy")
	}
}

// TestTransportCloneKeepsSettings verifies the default transport clone keeps
// dial/timeout/TLS settings for both proxy schemes.
func TestTransportCloneKeepsSettings(t *testing.T) {
	base := http.DefaultTransport.(*http.Transport)
	for _, raw := range []string{"http://127.0.0.1:3128", "socks5://127.0.0.1:1080"} {
		tr, err := NewTransport(raw)
		if err != nil {
			t.Fatalf("NewTransport(%q): %v", raw, err)
		}
		if tr.DialContext == nil || tr.TLSHandshakeTimeout != base.TLSHandshakeTimeout {
			t.Fatalf("%s: default transport settings not cloned", raw)
		}
		if tr.TLSClientConfig != nil {
			var _ *tls.Config = tr.TLSClientConfig
			if tr.TLSClientConfig.InsecureSkipVerify {
				t.Fatalf("%s: InsecureSkipVerify set", raw)
			}
		}
	}
}

// EOF: "proxy_test.go"
