// File: "remoteimage_test.go"

package remoteimage

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 200, G: 30, B: 40, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPublicIPRanges(t *testing.T) {
	public := []string{"8.8.8.8", "1.1.1.1", "2001:4860:4860::8888", "2606:4700:4700::1111"}
	private := []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.1.1",
		"100.64.0.1", "192.0.2.1", "198.51.100.1", "203.0.113.1", "240.0.0.1",
		"::1", "fe80::1", "fc00::1", "2001:db8::1"}
	for _, raw := range public {
		if !publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("public address rejected: %s", raw)
		}
	}
	for _, raw := range private {
		if publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("non-public address accepted: %s", raw)
		}
	}
}

func TestImageURL(t *testing.T) {
	valid := []string{"https://example.com/a.jpg", "http://example.com:80/a.png", "https://example.com:443/a.png", "http://8.8.8.8/a.png"}
	for _, raw := range valid {
		if _, err := imageURL(raw); err != nil {
			t.Errorf("imageURL(%q) = %v", raw, err)
		}
	}
	bad := []string{"", "file:///photo.png", "ftp://example.com/a", "https://user@example.com/a",
		"https://example.com:8443/a", "http://localhost/a", "http://foo.local/a", "http://127.0.0.1/a",
		"http://example/a", "https://" + strings.Repeat("a", maxURLLength)}
	for _, raw := range bad {
		if _, err := imageURL(raw); err == nil {
			t.Errorf("imageURL(%q) accepted", raw)
		}
	}
	u, err := imageURL("https://example.com/a.jpg#frag")
	if err != nil || u.Fragment != "" {
		t.Fatalf("fragment kept: %+v %v", u, err)
	}
}

func TestDialAndRedirectPolicy(t *testing.T) {
	oldLookup, oldDial := lookupNetIP, dialContext
	t.Cleanup(func() { lookupNetIP, dialContext = oldLookup, oldDial })
	ctx := context.Background()
	called := 0
	lookupNetIP = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	dialContext = func(context.Context, string, string) (net.Conn, error) {
		called++
		a, b := net.Pipe()
		_ = a.Close()
		return b, nil
	}
	conn, err := dialPublic(ctx, "tcp", "example.com:443")
	if err != nil || called != 1 {
		t.Fatalf("dial success: %v called=%d", err, called)
	}
	_ = conn.Close()
	dialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("blocked")
	}
	if _, err := dialPublic(ctx, "tcp", "example.com:443"); err == nil {
		t.Fatal("all dial failures accepted")
	}
	lookupNetIP = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("192.168.1.1")}, nil
	}
	if _, err := dialPublic(ctx, "tcp", "example.com:443"); err == nil {
		t.Fatal("private resolved IP accepted")
	}
	if _, err := dialPublic(ctx, "tcp", "bad-addr"); err == nil {
		t.Fatal("bad address accepted")
	}

	origin, _ := imageURL("https://example.com/a")
	via := []*http.Request{{URL: origin}}
	if err := checkRedirect(&http.Request{URL: origin}, via); err != nil {
		t.Fatalf("public redirect rejected: %v", err)
	}
	httpURL, _ := imageURL("http://example.com/a")
	if err := checkRedirect(&http.Request{URL: httpURL}, via); err == nil {
		t.Fatal("HTTPS downgrade accepted")
	}
	if err := checkRedirect(&http.Request{URL: origin}, nil); err == nil {
		t.Fatal("empty redirect history accepted")
	}
	if err := checkRedirect(&http.Request{URL: origin}, make([]*http.Request, maxRedirects+1)); err == nil {
		t.Fatal("redirect limit accepted")
	}
	privateURL, _ := url.Parse("http://192.168.1.1/x")
	if err := checkRedirect(&http.Request{URL: privateURL}, via); err == nil {
		t.Fatal("private redirect accepted")
	}
}

func TestFetchSuccessAndFailures(t *testing.T) {
	oldClient := newHTTPClient
	t.Cleanup(func() { newHTTPClient = oldClient })
	var body []byte
	status, errResp := http.StatusOK, error(nil)
	var contentLength int64 = -1
	newHTTPClient = func(http.RoundTripper) *http.Client {
		return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if errResp != nil {
				return nil, errResp
			}
			return &http.Response{StatusCode: status, ContentLength: contentLength, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}, Request: req}, nil
		})}
	}
	ctx := context.Background()
	t.Setenv("WE_OFFLINE", "0")
	body = pngBytes(t, 20, 10)
	img, err := Fetch(ctx, "https://example.com/a.png")
	if err != nil || img.Width != 20 || img.Height != 10 || len(img.PNG) == 0 {
		t.Fatalf("fetch png: %+v %v", img, err)
	}
	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, image.NewRGBA(image.Rect(0, 0, 12, 8)), nil); err != nil {
		t.Fatal(err)
	}
	body = jpegBuf.Bytes()
	if img, err = Fetch(ctx, "https://example.com/a.jpg"); err != nil || img.Width != 12 || img.Height != 8 {
		t.Fatalf("fetch jpeg: %+v %v", img, err)
	}
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, image.NewPaletted(image.Rect(0, 0, 4, 4), []color.Color{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	body = gifBuf.Bytes()
	if img, err = Fetch(ctx, "https://example.com/a.gif"); err != nil || img.Width != 4 || img.Height != 4 {
		t.Fatalf("fetch gif: %+v %v", img, err)
	}
	status, body = http.StatusNotFound, []byte("nope")
	if _, err := Fetch(ctx, "https://example.com/a.png"); err == nil {
		t.Fatal("404 accepted")
	}
	status, contentLength = http.StatusOK, MaxBytes+1
	if _, err := Fetch(ctx, "https://example.com/a.png"); err == nil {
		t.Fatal("oversized content length accepted")
	}
	contentLength = -1
	body = []byte("<html>no image</html>")
	if _, err := Fetch(ctx, "https://example.com/a.png"); err == nil {
		t.Fatal("html accepted")
	}
	status, body, errResp = http.StatusOK, nil, errors.New("timeout")
	if _, err := Fetch(ctx, "https://example.com/a.png"); err == nil {
		t.Fatal("transport error accepted")
	}
	errResp = nil
	t.Setenv("WE_OFFLINE", "1")
	if _, err := Fetch(ctx, "https://example.com/a.png"); err == nil {
		t.Fatal("offline mode fetched")
	}
	if _, err := Fetch(ctx, "http://127.0.0.1/a.png"); err == nil {
		t.Fatal("private URL fetched")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestDecodePreviewLimitsAndTransport(t *testing.T) {
	big := image.NewRGBA(image.Rect(0, 0, maxSide+1, 1))
	var b bytes.Buffer
	if err := png.Encode(&b, big); err != nil {
		t.Fatal(err)
	}
	if _, err := decodePreview(&b); err == nil {
		t.Fatal("oversized width accepted")
	}
	if _, err := decodePreview(strings.NewReader("not an image")); err == nil {
		t.Fatal("plain text accepted")
	}
	if _, err := decodePreview(strings.NewReader(strings.Repeat("x", MaxBytes+1))); err == nil {
		t.Fatal("oversized body accepted")
	}
	var seen http.Header
	base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		seen = req.Header.Clone()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/x", nil)
	req.Header.Set("Referer", "private")
	req.Header.Set("Cookie", "secret")
	if _, err := (remoteImageTransport{base: base}).RoundTrip(req); err != nil {
		t.Fatal(err)
	}
	if seen.Get("Referer") != "" || seen.Get("Cookie") != "" || seen.Get("Accept") != "image/png,image/jpeg,image/gif" || seen.Get("User-Agent") != "we-image-preview/1" {
		t.Fatalf("headers = %#v", seen)
	}
}

type slowBody struct {
	ctx   context.Context
	data  []byte
	pos   int
	chunk int
	delay time.Duration
}

func (b *slowBody) Read(p []byte) (int, error) {
	if b.pos >= len(b.data) {
		return 0, io.EOF
	}
	select {
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	case <-time.After(b.delay):
	}
	n := len(p)
	if n > b.chunk {
		n = b.chunk
	}
	if n > len(b.data)-b.pos {
		n = len(b.data) - b.pos
	}
	copy(p, b.data[b.pos:b.pos+n])
	b.pos += n
	return n, nil
}

func (b *slowBody) Close() error { return nil }

func installSlowingClient(t *testing.T, data []byte, chunk int, delay time.Duration) {
	t.Helper()
	oldClient := newHTTPClient
	t.Cleanup(func() { newHTTPClient = oldClient })
	newHTTPClient = func(http.RoundTripper) *http.Client {
		return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: -1,
				Body:          &slowBody{ctx: req.Context(), data: data, chunk: chunk, delay: delay},
				Header:        http.Header{},
				Request:       req,
			}, nil
		})}
	}
}

func TestFetchSlowImageWithinIdleAndTotal(t *testing.T) {
	t.Setenv("WE_OFFLINE", "0")
	data := pngBytes(t, 20, 10)
	installSlowingClient(t, data, 8, 5*time.Millisecond)
	img, err := fetch(context.Background(), "https://example.com/a.png", 2*time.Second, 100*time.Millisecond)
	if err != nil || img.Width != 20 || img.Height != 10 {
		t.Fatalf("slow valid image: %+v %v", img, err)
	}
}

func TestFetchTimeoutIsDistinctError(t *testing.T) {
	t.Setenv("WE_OFFLINE", "0")
	data := pngBytes(t, 20, 10)
	cases := []struct {
		name        string
		chunk       int
		delay       time.Duration
		total, idle time.Duration
	}{
		{name: "idle", chunk: 8, delay: 100 * time.Millisecond, total: 2 * time.Second, idle: 20 * time.Millisecond},
		{name: "total", chunk: 4, delay: 5 * time.Millisecond, total: 25 * time.Millisecond, idle: 100 * time.Millisecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installSlowingClient(t, data, tc.chunk, tc.delay)
			if _, err := fetch(context.Background(), "https://example.com/a.png", tc.total, tc.idle); !errors.Is(err, ErrTimeout) {
				t.Fatalf("timeout error = %v, want ErrTimeout", err)
			}
			if _, err := fetch(context.Background(), "https://example.com/a.png", tc.total, tc.idle); errors.Is(err, ErrTooLarge) || errors.Is(err, ErrInvalidImage) {
				t.Fatalf("timeout classified as image error: %v", err)
			}
		})
	}
}

func TestDecodePreviewErrorCategories(t *testing.T) {
	if _, err := decodePreview(bytes.NewReader([]byte("not an image"))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("plain text error = %v, want ErrTooLarge", err)
	}
	full := pngBytes(t, 20, 10)
	if _, err := decodePreview(bytes.NewReader(full[:len(full)/2])); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("truncated PNG error = %v, want ErrInvalidImage", err)
	}
}

// EOF: "remoteimage_test.go"
