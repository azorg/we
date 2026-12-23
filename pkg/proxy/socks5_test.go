// File: "socks5_test.go"

package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type socksOptions struct {
	username   string
	password   string
	selectFn   func(methods []byte) byte
	authStatus byte
	replyCode  byte
	badVersion byte
	domainMap  map[string]string
	echo       bool
	noReply    bool
	replyTrunc bool
}

type socksTracker struct {
	mu         sync.Mutex
	methods    []byte
	selected   byte
	authSeen   bool
	authUser   string
	authPass   string
	atyp       byte
	targetHost string
	targetPort int
	closed     int
	greeted    chan struct{}
	closeCh    chan struct{}
	closeOnce  sync.Once
}

func (tr *socksTracker) markClosed() {
	tr.closeOnce.Do(func() {
		tr.mu.Lock()
		tr.closed++
		tr.mu.Unlock()
		if tr.closeCh != nil {
			close(tr.closeCh)
		}
	})
}

func startMockSocks(t *testing.T, opts socksOptions) (string, *socksTracker) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock socks: %v", err)
	}
	tr := &socksTracker{greeted: make(chan struct{}), closeCh: make(chan struct{})}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveMockSocks(conn, opts, tr)
		}
	}()
	return ln.Addr().String(), tr
}

func serveMockSocks(conn net.Conn, opts socksOptions, tr *socksTracker) {
	defer func() { _ = conn.Close() }()
	defer tr.markClosed()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return
	}
	if header[0] != 5 || header[1] == 0 {
		return
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	tr.mu.Lock()
	tr.methods = append([]byte(nil), methods...)
	tr.mu.Unlock()
	if tr.greeted != nil {
		select {
		case <-tr.greeted:
		default:
			close(tr.greeted)
		}
	}
	if opts.noReply {
		buf := make([]byte, 1)
		_, _ = conn.Read(buf)
		return
	}
	selected := byte(0x00)
	if opts.selectFn != nil {
		selected = opts.selectFn(methods)
	} else if opts.username != "" || opts.password != "" || opts.authStatus != 0 {
		selected = 0xFF
		for _, m := range methods {
			if m == 0x02 {
				selected = 0x02
				break
			}
		}
	}
	tr.mu.Lock()
	tr.selected = selected
	tr.mu.Unlock()
	if _, err := conn.Write([]byte{5, selected}); err != nil {
		return
	}
	if selected == 0x02 {
		// RFC 1929 username/password sub-negotiation.
		ver := make([]byte, 2)
		if _, err := io.ReadFull(conn, ver); err != nil {
			return
		}
		ulen := int(ver[1])
		user := make([]byte, ulen)
		if _, err := io.ReadFull(conn, user); err != nil {
			return
		}
		plenBuf := make([]byte, 1)
		if _, err := io.ReadFull(conn, plenBuf); err != nil {
			return
		}
		pass := make([]byte, int(plenBuf[0]))
		if _, err := io.ReadFull(conn, pass); err != nil {
			return
		}
		tr.mu.Lock()
		tr.authSeen = true
		tr.authUser = string(user)
		tr.authPass = string(pass)
		tr.mu.Unlock()
		if ver[0] != 1 {
			return
		}
		status := opts.authStatus
		if status == 0 && (opts.username != "" || opts.password != "") &&
			(string(user) != opts.username || string(pass) != opts.password) {
			status = 1
		}
		if _, err := conn.Write([]byte{1, status}); err != nil {
			return
		}
		if status != 0 {
			return
		}
	}
	if selected != 0x00 && selected != 0x02 {
		return
	}
	reqHeader := make([]byte, 4)
	if _, err := io.ReadFull(conn, reqHeader); err != nil {
		return
	}
	if reqHeader[0] != 5 {
		return
	}
	if reqHeader[2] != 0 {
		return
	}
	var host string
	var port uint16
	switch reqHeader[3] {
	case 0x01:
		addr := make([]byte, 4)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return
		}
		host = net.IP(addr).String()
	case 0x04:
		addr := make([]byte, 16)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return
		}
		host = net.IP(addr).String()
	case 0x03:
		lenBuf := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenBuf); err != nil {
			return
		}
		addr := make([]byte, int(lenBuf[0]))
		if _, err := io.ReadFull(conn, addr); err != nil {
			return
		}
		host = string(addr)
	default:
		return
	}
	portBuf := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBuf); err != nil {
		return
	}
	port = binary.BigEndian.Uint16(portBuf)
	tr.mu.Lock()
	tr.atyp = reqHeader[3]
	tr.targetHost = host
	tr.targetPort = int(port)
	tr.mu.Unlock()
	if opts.badVersion != 0 {
		_, _ = conn.Write([]byte{opts.badVersion, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	if opts.replyCode != 0 {
		_, _ = conn.Write([]byte{5, opts.replyCode, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	if opts.replyTrunc {
		_, _ = conn.Write([]byte{5, 0, 0, 1, 0, 0})
		return
	}
	if opts.echo {
		if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
			return
		}
		buf := make([]byte, 4096)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				if _, werr := conn.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	targetIP, targetPort := host, int(port)
	if mapped, ok := opts.domainMap[host]; ok {
		targetIP = mapped
	}
	upstream, err := net.DialTimeout("tcp", net.JoinHostPort(targetIP, strconv.Itoa(targetPort)), 2*time.Second)
	if err != nil {
		_, _ = conn.Write([]byte{5, 0x05, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer func() { _ = upstream.Close() }()
	if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	_ = conn.SetDeadline(time.Time{})
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(upstream, conn)
		if tc, ok := upstream.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		close(done)
	}()
	_, _ = io.Copy(conn, upstream)
	<-done
}

func socksProxyURL(user, pass, addr string) string {
	if user == "" && pass == "" {
		return "socks5://" + addr
	}
	return "socks5://" + user + ":" + pass + "@" + addr
}

func TestSocks5ConnectRequestEncoding(t *testing.T) {
	req, err := socks5ConnectRequest("127.0.0.1:8080")
	if err != nil {
		t.Fatal(err)
	}
	want4 := []byte{5, 1, 0, 1, 127, 0, 0, 1, 0x1f, 0x90}
	if !bytes.Equal(req, want4) {
		t.Errorf("IPv4 request = %v, want %v", req, want4)
	}
	req, err = socks5ConnectRequest("[2001:db8::1]:443")
	if err != nil {
		t.Fatal(err)
	}
	if len(req) != 4+16+2 || req[3] != 0x04 || req[len(req)-2] != 0x01 || req[len(req)-1] != 0xbb {
		t.Errorf("IPv6 request = %v", req)
	}
	wantHost := net.ParseIP("2001:db8::1").To16()
	if !bytes.Equal(req[4:20], wantHost) {
		t.Errorf("IPv6 request addr = %v, want %v", req[4:20], wantHost)
	}
	req, err = socks5ConnectRequest("example.test:443")
	if err != nil {
		t.Fatal(err)
	}
	wantDomain := append([]byte{5, 1, 0, 3, 12}, []byte("example.test")...)
	wantDomain = append(wantDomain, 0x01, 0xbb)
	if !bytes.Equal(req, wantDomain) {
		t.Errorf("domain request = %v, want %v", req, wantDomain)
	}
	for _, bad := range []string{"", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:abc", strings.Repeat("a", 256) + ":80"} {
		if _, err := socks5ConnectRequest(bad); err == nil {
			t.Errorf("socks5ConnectRequest(%q) unexpectedly succeeded", bad)
		}
	}
}

func TestSocks5NoAuthDomainResolutionAndHTTPRequest(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "proxy-target.test:80" && !strings.HasPrefix(r.Host, "proxy-target.test:") {
			t.Errorf("target Host = %q", r.Host)
		}
		_, _ = w.Write([]byte("via-socks5-ok"))
	}))
	defer target.Close()
	_, portStr, _ := net.SplitHostPort(strings.TrimPrefix(target.URL, "http://"))
	proxyAddr, tr := startMockSocks(t, socksOptions{
		domainMap: map[string]string{"proxy-target.test": "127.0.0.1"},
	})
	transport, err := NewTransport("socks5://" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err := client.Get("http://proxy-target.test:" + portStr + "/hello")
	if err != nil {
		t.Fatalf("HTTP via SOCKS5: %v; tracker=%+v", err, tr)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "via-socks5-ok" {
		t.Fatalf("body = %q", body)
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if tr.selected != 0x00 || tr.authSeen {
		t.Errorf("selection=%d authSeen=%v", tr.selected, tr.authSeen)
	}
	if len(tr.methods) != 1 || tr.methods[0] != 0x00 {
		t.Errorf("anonymous offered methods = %v, want [0]", tr.methods)
	}
	if tr.atyp != 0x03 || tr.targetHost != "proxy-target.test" || tr.targetPort != mustAtoi(portStr) {
		t.Errorf("CONNECT target atyp=%d host=%q port=%d", tr.atyp, tr.targetHost, tr.targetPort)
	}
}

func TestSocks5AuthenticationAndMethodSelection(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer target.Close()
	_, portStr, _ := net.SplitHostPort(strings.TrimPrefix(target.URL, "http://"))
	targetURL := "http://127.0.0.1:" + portStr + "/"

	// Username/password selected by the server.
	const pass = "socks5-secret-pass-456"
	proxyAddr, tr := startMockSocks(t, socksOptions{username: "alice", password: pass})
	transport, err := NewTransport(socksProxyURL("alice", pass, proxyAddr))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err := client.Get(targetURL)
	if err != nil {
		t.Fatalf("authenticated SOCKS5 HTTP: %v", err)
	}
	_ = resp.Body.Close()
	tr.mu.Lock()
	if len(tr.methods) != 2 || tr.methods[0] != 0x00 || tr.methods[1] != 0x02 {
		t.Errorf("auth offered methods = %v, want [0 2]", tr.methods)
	}
	if tr.selected != 0x02 || !tr.authSeen || tr.authUser != "alice" || tr.authPass != pass {
		t.Errorf("auth capture selected=%d seen=%v user=%q pass=%q", tr.selected, tr.authSeen, tr.authUser, tr.authPass)
	}
	if tr.atyp != 0x01 || tr.targetHost != "127.0.0.1" {
		t.Errorf("IPv4 target atyp=%d host=%q", tr.atyp, tr.targetHost)
	}
	tr.mu.Unlock()

	// Credentials configured but server selects no-auth: no auth request sent.
	proxyAddr, tr = startMockSocks(t, socksOptions{selectFn: func([]byte) byte { return 0x00 }})
	transport, err = NewTransport(socksProxyURL("alice", pass, proxyAddr))
	if err != nil {
		t.Fatal(err)
	}
	client = &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err = client.Get(targetURL)
	if err != nil {
		t.Fatalf("server-select-noauth HTTP: %v", err)
	}
	_ = resp.Body.Close()
	tr.mu.Lock()
	if tr.selected != 0x00 || tr.authSeen || len(tr.methods) != 2 {
		t.Errorf("noauth fallback methods=%v selected=%d authSeen=%v", tr.methods, tr.selected, tr.authSeen)
	}
	tr.mu.Unlock()

	// Authentication rejected: clear error without password, connection closed.
	proxyAddr, tr = startMockSocks(t, socksOptions{username: "alice", password: pass, authStatus: 1})
	transport, err = NewTransport(socksProxyURL("alice", pass, proxyAddr))
	if err != nil {
		t.Fatal(err)
	}
	client = &http.Client{Transport: transport, Timeout: 5 * time.Second}
	_, err = client.Get(targetURL)
	if err == nil || !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("auth rejection err = %v", err)
	}
	if strings.Contains(err.Error(), pass) {
		t.Fatalf("auth rejection leaked password: %v", err)
	}
	waitClosed(t, tr)

	// Anonymous client rejected when server requires username/password.
	proxyAddr, tr = startMockSocks(t, socksOptions{selectFn: func([]byte) byte { return 0x02 }})
	transport, err = NewTransport("socks5://" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	client = &http.Client{Transport: transport, Timeout: 5 * time.Second}
	_, err = client.Get(targetURL)
	if err == nil || !strings.Contains(err.Error(), "requires username/password") {
		t.Fatalf("anonymous auth-required err = %v", err)
	}
	tr.mu.Lock()
	if tr.authSeen || len(tr.methods) != 1 || tr.methods[0] != 0x00 {
		t.Errorf("anonymous rejected sent unexpected handshake methods=%v authSeen=%v", tr.methods, tr.authSeen)
	}
	tr.mu.Unlock()
	waitClosed(t, tr)

	// No acceptable methods / unsupported selection.
	for _, tc := range []struct {
		name string
		sel  byte
		want string
	}{
		{"no acceptable", 0xFF, "rejected all offered authentication methods"},
		{"unsupported", 0x01, "unsupported authentication method"},
	} {
		proxyAddr, tr = startMockSocks(t, socksOptions{selectFn: func([]byte) byte { return tc.sel }})
		transport, err = NewTransport(socksProxyURL("alice", pass, proxyAddr))
		if err != nil {
			t.Fatal(err)
		}
		client = &http.Client{Transport: transport, Timeout: 5 * time.Second}
		_, err = client.Get(targetURL)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s err = %v, want %q", tc.name, err, tc.want)
		}
		if strings.Contains(err.Error(), pass) {
			t.Errorf("%s leaked password: %v", tc.name, err)
		}
		waitClosed(t, tr)
	}
}

func TestSocks5ReplyErrorsAndMalformedCloseConnection(t *testing.T) {
	const pass = "reply-secret-789"
	proxyAddr, tr := startMockSocks(t, socksOptions{replyCode: 0x05})
	transport, err := NewTransport(socksProxyURL("user", pass, proxyAddr))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	_, err = client.Get("http://127.0.0.1:1/")
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("reply error = %v", err)
	}
	if strings.Contains(err.Error(), pass) {
		t.Fatalf("reply error leaked password: %v", err)
	}
	waitClosed(t, tr)

	proxyAddr, tr = startMockSocks(t, socksOptions{badVersion: 4})
	transport, err = NewTransport("socks5://" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	_, err = (&http.Client{Transport: transport, Timeout: 5 * time.Second}).Get("http://127.0.0.1:1/")
	if err == nil || !strings.Contains(err.Error(), "invalid reply version") {
		t.Fatalf("bad version err = %v", err)
	}
	waitClosed(t, tr)

	proxyAddr, tr = startMockSocks(t, socksOptions{replyTrunc: true})
	transport, err = NewTransport("socks5://" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	_, err = (&http.Client{Transport: transport, Timeout: 5 * time.Second}).Get("http://127.0.0.1:1/")
	if err == nil || !strings.Contains(err.Error(), "SOCKS5 read reply") {
		t.Fatalf("truncated reply err = %v", err)
	}
	waitClosed(t, tr)

	// Unsupported reply address type.
	if err := socks5ReadReply(bytes.NewReader([]byte{5, 0, 0, 0x09, 0, 0})); err == nil || !strings.Contains(err.Error(), "unsupported address type") {
		t.Fatalf("unsupported ATYP err = %v", err)
	}
	// Domain reply with empty name.
	if err := socks5ReadReply(bytes.NewReader([]byte{5, 0, 0, 3, 0, 0, 0})); err == nil || !strings.Contains(err.Error(), "empty domain") {
		t.Fatalf("empty domain reply err = %v", err)
	}
}

func TestSocks5ContextDeadlineClearedForLongLivedStream(t *testing.T) {
	proxyAddr, _ := startMockSocks(t, socksOptions{echo: true})
	transport, err := NewTransport(socksProxyURL("user", "stream-secret-111", proxyAddr))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	conn, err := transport.DialContext(ctx, "tcp", "127.0.0.1:9")
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	defer func() { _ = conn.Close() }()
	// Wait until after the context deadline; a handshake deadline left behind
	// would make the following Read/Write fail with i/o timeout.
	time.Sleep(160 * time.Millisecond)
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write after handshake deadline: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read after handshake deadline: %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q", buf)
	}
}

func TestSocks5ContextCancellationDuringHandshakeAndClose(t *testing.T) {
	const pass = "cancel-secret-222"
	for _, tc := range []struct {
		name   string
		ctxFn  func() (context.Context, context.CancelFunc)
		wantIs error
	}{
		{
			name: "deadline",
			ctxFn: func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), 50*time.Millisecond)
			},
			wantIs: context.DeadlineExceeded,
		},
		{
			name: "cancel",
			ctxFn: func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				go func() {
					time.Sleep(50 * time.Millisecond)
					cancel()
				}()
				return ctx, cancel
			},
			wantIs: context.Canceled,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proxyAddr, tr := startMockSocks(t, socksOptions{noReply: true})
			transport, err := NewTransport(socksProxyURL("user", pass, proxyAddr))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := tc.ctxFn()
			defer cancel()
			start := time.Now()
			_, err = transport.DialContext(ctx, "tcp", "127.0.0.1:9")
			if err == nil {
				t.Fatalf("DialContext unexpectedly succeeded")
			}
			if !errors.Is(err, tc.wantIs) && !strings.Contains(err.Error(), tc.wantIs.Error()) {
				t.Errorf("DialContext err = %v, want %v", err, tc.wantIs)
			}
			if strings.Contains(err.Error(), pass) {
				t.Errorf("cancellation error leaked password: %v", err)
			}
			if time.Since(start) > 2*time.Second {
				t.Errorf("cancellation took too long: %v", time.Since(start))
			}
			waitClosed(t, tr)
		})
	}
}

func TestSocks5DialErrorsDoNotLeakPassword(t *testing.T) {
	const pass = "dial-secret-333"
	transport, err := NewTransport(socksProxyURL("user", pass, "127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = transport.DialContext(context.Background(), "tcp", "127.0.0.1:9")
	if err == nil {
		t.Fatal("dial to closed proxy unexpectedly succeeded")
	}
	if strings.Contains(err.Error(), pass) {
		t.Fatalf("dial error leaked password: %v", err)
	}
}

func waitClosed(t *testing.T, tr *socksTracker) {
	t.Helper()
	select {
	case <-tr.closeCh:
	case <-time.After(2 * time.Second):
		t.Errorf("mock SOCKS5 server did not observe client connection close")
	}
}

func mustAtoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// EOF: "socks5_test.go"
