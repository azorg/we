// File: "proxy_test.go"

package llm

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewClientInvalidProxySafeError(t *testing.T) {
	const pass = "LLMProxySecret-123"
	_, err := NewClient(ProviderSpec{
		API:    APIOpenAICompletions,
		APIKey: "k",
		Proxy:  "https://user:" + pass + "@proxy.example",
	}, "m1")
	if err == nil || !strings.Contains(err.Error(), "invalid proxy") || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid proxy error = %v", err)
	}
	if _, err := NewClient(ProviderSpec{
		API:   APIOpenAICompletions,
		Proxy: "http://user:" + pass + "@proxy.example/path",
	}, "m1"); err == nil || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid proxy path error = %v", err)
	}
}

func TestNewClientProxyTimeoutAndCustomClientPrecedence(t *testing.T) {
	c, err := NewClient(ProviderSpec{
		API: APIOpenAICompletions, APIKey: "k", Proxy: "http://127.0.0.1:3128",
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	oc := c.(*RetryClient).Inner.(*OpenAIClient)
	if oc.HTTPClient == nil || oc.HTTPClient.Timeout != DefaultHTTPTimeout {
		t.Fatalf("proxy client default timeout = %+v", oc.HTTPClient)
	}
	c, err = NewClient(ProviderSpec{
		API: APIOpenAICompletions, APIKey: "k", Proxy: "socks5://127.0.0.1:1080", Timeout: 2 * time.Second,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	oc = c.(*RetryClient).Inner.(*OpenAIClient)
	if oc.HTTPClient == nil || oc.HTTPClient.Timeout != 2*time.Second {
		t.Fatalf("proxy override timeout = %+v", oc.HTTPClient)
	}
	// Empty/whitespace proxy preserves direct adapter behavior (nil client means
	// defaultHTTPClient is used per request).
	c, err = NewClient(ProviderSpec{API: APIOpenAICompletions, APIKey: "k", Proxy: "   "}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	oc = c.(*RetryClient).Inner.(*OpenAIClient)
	if oc.HTTPClient != nil {
		t.Fatalf("whitespace proxy created a client: %+v", oc.HTTPClient)
	}
	// Custom HTTPClient takes precedence even if the proxy string is malformed.
	custom := &http.Client{Timeout: 3 * time.Second}
	const pass = "CustomSecret-456"
	c, err = NewClient(ProviderSpec{
		API: APIOpenAICompletions, APIKey: "k", HTTPClient: custom,
		Proxy: "https://user:" + pass + "@proxy.example",
	}, "m1")
	if err != nil {
		t.Fatalf("custom client with proxy rejected: %v", err)
	}
	oc = c.(*RetryClient).Inner.(*OpenAIClient)
	if oc.HTTPClient != custom {
		t.Fatalf("custom HTTPClient not preserved")
	}
}

func TestNewClientHTTPProxyRoutesAdapterWithAuthAndAnonymous(t *testing.T) {
	const pass = "AdapterHTTPSecret-789"
	var mu sync.Mutex
	var authHeaders []string
	var sawPath string
	proxySrv := &http.Server{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxySrv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		authHeaders = append(authHeaders, r.Header.Get("Proxy-Authorization"))
		sawPath = r.URL.Path
		mu.Unlock()
		if !strings.HasSuffix(r.Host, "target.invalid") && !strings.Contains(r.URL.String(), "target.invalid") {
			t.Errorf("proxy received unexpected target host=%q url=%q", r.Host, r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-proxy","model":"m1","choices":[{"message":{"role":"assistant","content":"via-proxy"},"finish_reason":"stop"}]}`))
	})
	go func() { _ = proxySrv.Serve(ln) }()
	defer func() { _ = proxySrv.Close() }()
	proxyAddr := ln.Addr().String()

	c, err := NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: "http://target.invalid/v1", APIKey: "k",
		Proxy: "http://user:" + pass + "@" + proxyAddr, Timeout: 5 * time.Second,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Messages(context.Background(), Request{Model: "m1", MaxTokens: 10, Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("adapter via HTTP proxy: %v", err)
	}
	if resp.Text() != "via-proxy" {
		t.Fatalf("response text = %q", resp.Text())
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:"+pass))
	mu.Lock()
	if len(authHeaders) != 1 || authHeaders[0] != wantAuth {
		t.Errorf("proxy auth headers = %v, want %q", authHeaders, wantAuth)
	}
	if sawPath != "/v1/chat/completions" {
		t.Errorf("proxy saw path = %q", sawPath)
	}
	mu.Unlock()

	mu.Lock()
	authHeaders = nil
	mu.Unlock()
	c, err = NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: "http://target.invalid/v1", APIKey: "k",
		Proxy: "http://" + proxyAddr, Timeout: 5 * time.Second,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	resp, err = c.Messages(context.Background(), Request{Model: "m1", MaxTokens: 10, Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("anonymous adapter via HTTP proxy: %v", err)
	}
	if resp.Text() != "via-proxy" {
		t.Fatalf("anonymous response = %q", resp.Text())
	}
	mu.Lock()
	if len(authHeaders) != 1 || authHeaders[0] != "" {
		t.Errorf("anonymous proxy auth headers = %v", authHeaders)
	}
	mu.Unlock()
}

func TestNewClientOfflineBlocksBeforeProxy(t *testing.T) {
	t.Setenv("WE_OFFLINE", "1")
	var calls int
	var mu sync.Mutex
	proxySrv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = proxySrv.Serve(ln) }()
	defer func() { _ = proxySrv.Close() }()
	c, err := NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: "http://remote-target.invalid/v1", APIKey: "k",
		Proxy: "http://" + ln.Addr().String(), Timeout: 2 * time.Second,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Messages(context.Background(), Request{Model: "m1", MaxTokens: 10, Messages: []Message{{Role: "user", Content: "hi"}}})
	if err == nil || !strings.Contains(err.Error(), "offline mode blocks network request") {
		t.Fatalf("offline request error = %v", err)
	}
	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 0 {
		t.Fatalf("proxy received %d request(s) in offline mode", got)
	}
}

func TestNewClientOfflineBlocksBeforeSOCKS5Proxy(t *testing.T) {
	t.Setenv("WE_OFFLINE", "1")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	accepted := make(chan struct{}, 1)
	go func() {
		if conn, err := ln.Accept(); err == nil {
			accepted <- struct{}{}
			_ = conn.Close()
		}
	}()
	c, err := NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: "http://remote-socks-target.invalid/v1", APIKey: "k",
		Proxy: "socks5://user:offline-secret@" + ln.Addr().String(), Timeout: 2 * time.Second,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Messages(context.Background(), Request{Model: "m1", MaxTokens: 10, Messages: []Message{{Role: "user", Content: "hi"}}})
	if err == nil || !strings.Contains(err.Error(), "offline mode blocks network request") {
		t.Fatalf("offline SOCKS5 request error = %v", err)
	}
	if strings.Contains(err.Error(), "offline-secret") {
		t.Fatalf("offline SOCKS5 error leaked password: %v", err)
	}
	select {
	case <-accepted:
		t.Fatalf("SOCKS5 proxy received a connection in offline mode")
	default:
	}
}

func TestNewClientSOCKS5ProxyRoutesAdapter(t *testing.T) {
	const pass = "AdapterSocksSecret-321"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	var mu sync.Mutex
	var gotUser, gotPass, gotHost string
	var gotPort int
	var gotATYP byte
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				h := make([]byte, 2)
				if _, err := io.ReadFull(c, h); err != nil || h[0] != 5 {
					return
				}
				methods := make([]byte, int(h[1]))
				if _, err := io.ReadFull(c, methods); err != nil {
					return
				}
				useAuth := false
				for _, m := range methods {
					if m == 2 {
						useAuth = true
						break
					}
				}
				sel := byte(0)
				if useAuth {
					sel = 2
				}
				_, _ = c.Write([]byte{5, sel})
				if useAuth {
					v := make([]byte, 2)
					if _, err := io.ReadFull(c, v); err != nil {
						return
					}
					user := make([]byte, int(v[1]))
					if _, err := io.ReadFull(c, user); err != nil {
						return
					}
					pl := make([]byte, 1)
					if _, err := io.ReadFull(c, pl); err != nil {
						return
					}
					pw := make([]byte, int(pl[0]))
					if _, err := io.ReadFull(c, pw); err != nil {
						return
					}
					mu.Lock()
					gotUser, gotPass = string(user), string(pw)
					mu.Unlock()
					status := byte(0)
					if string(user) != "alice" || string(pw) != pass {
						status = 1
					}
					_, _ = c.Write([]byte{1, status})
					if status != 0 {
						return
					}
				}
				hdr := make([]byte, 4)
				if _, err := io.ReadFull(c, hdr); err != nil || hdr[0] != 5 || hdr[1] != 1 {
					return
				}
				var host string
				switch hdr[3] {
				case 1:
					a := make([]byte, 4)
					_, _ = io.ReadFull(c, a)
					host = net.IP(a).String()
				case 3:
					l := make([]byte, 1)
					_, _ = io.ReadFull(c, l)
					a := make([]byte, int(l[0]))
					_, _ = io.ReadFull(c, a)
					host = string(a)
				default:
					return
				}
				pb := make([]byte, 2)
				_, _ = io.ReadFull(c, pb)
				port := int(binary.BigEndian.Uint16(pb))
				mu.Lock()
				gotHost, gotPort, gotATYP = host, port, hdr[3]
				mu.Unlock()
				_, _ = c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				_, _ = io.Copy(io.Discard, req.Body)
				body := `{"id":"chatcmpl-socks","model":"m1","choices":[{"message":{"role":"assistant","content":"via-socks"},"finish_reason":"stop"}]}`
				resp := "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " +
					itoa(len(body)) + "\r\nConnection: close\r\n\r\n" + body
				_, _ = c.Write([]byte(resp))
			}(conn)
		}
	}()
	c, err := NewClient(ProviderSpec{
		API: APIOpenAICompletions, BaseURL: "http://socks-target.invalid/v1", APIKey: "k",
		Proxy: "socks5://alice:" + pass + "@" + ln.Addr().String(), Timeout: 5 * time.Second,
	}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Messages(context.Background(), Request{Model: "m1", MaxTokens: 10, Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("adapter via SOCKS5: %v", err)
	}
	if resp.Text() != "via-socks" {
		t.Fatalf("SOCKS5 response = %q", resp.Text())
	}
	mu.Lock()
	defer mu.Unlock()
	if gotUser != "alice" || gotPass != pass {
		t.Errorf("SOCKS5 auth = %q/%q", gotUser, gotPass)
	}
	if gotATYP != 3 || gotHost != "socks-target.invalid" || gotPort != 80 {
		t.Errorf("SOCKS5 CONNECT target atyp=%d host=%q port=%d", gotATYP, gotHost, gotPort)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// EOF: "proxy_test.go"
