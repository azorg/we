// File: "remoteimage.go"

package remoteimage

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// MaxBytes is the maximum accepted input and encoded preview size.
	MaxBytes = 5 << 20

	fetchTimeout      = 12 * time.Second
	maxPixels         = 8_000_000
	maxSide           = 8192
	maxRedirects      = 4
	maxURLLength      = 4096
	maxResolvedAddrs  = 32
	dialTimeout       = 3 * time.Second
	tlsHandshakeLimit = 4 * time.Second
)

// Image is a bounded, first-frame PNG preview of a fetched image.
type Image struct {
	// PNG is the normalized PNG encoding of the image.
	PNG []byte

	// Width and Height are the pixel dimensions of the decoded image.
	Width int

	// Height is the height of the decoded image in pixels.
	Height int
}

var (
	errAddress = errors.New("not a public HTTP(S) image address")
	errTooBig  = errors.New("unsupported image or dimensions")
)

var nonPublicRanges = [...]netip.Prefix{
	v4Range(0, 0, 0, 8), v4Range(100, 64, 0, 10),
	v4Range(192, 0, 0, 24), v4Range(192, 0, 2, 24),
	v4Range(192, 88, 99, 24), v4Range(198, 18, 0, 15),
	v4Range(198, 51, 100, 24), v4Range(203, 0, 113, 24),
	v4Range(240, 0, 0, 4),
	netip.PrefixFrom(netip.AddrFrom16([16]byte{0x20, 0x01}), 23),
	netip.PrefixFrom(netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8}), 32),
	netip.PrefixFrom(netip.AddrFrom16([16]byte{0x20, 0x02}), 16),
	netip.PrefixFrom(netip.AddrFrom16([16]byte{0x3f, 0xff}), 20),
}

var publicIPv6 = netip.PrefixFrom(netip.AddrFrom16([16]byte{0x20}), 3)

var (
	lookupNetIP   = net.DefaultResolver.LookupNetIP
	dialContext   = (&net.Dialer{Timeout: dialTimeout}).DialContext
	newHTTPClient = func(transport http.RoundTripper) *http.Client {
		return &http.Client{Transport: remoteImageTransport{base: transport}, Timeout: fetchTimeout, CheckRedirect: checkRedirect}
	}
)

func v4Range(a, b, c byte, bits int) netip.Prefix {
	return netip.PrefixFrom(netip.AddrFrom4([4]byte{a, b, c}), bits)
}

// publicIP reports whether ip is a globally routable unicast address.
func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !publicIPv6.Contains(ip)) {
		return false
	}
	for _, blocked := range nonPublicRanges {
		if blocked.Contains(ip) {
			return false
		}
	}
	return true
}

func imageURL(raw string) (*url.URL, error) {
	if len(raw) > maxURLLength {
		return nil, errAddress
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errAddress
	}
	if port := u.Port(); port != "" && ((u.Scheme == "http" && port != "80") || (u.Scheme == "https" && port != "443")) {
		return nil, errAddress
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return nil, errAddress
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !publicIP(ip) {
			return nil, errAddress
		}
	} else if !strings.Contains(host, ".") {
		return nil, errAddress
	}
	u.Fragment = ""
	return u, nil
}

func dialPublic(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, errAddress
	}
	ips, err := lookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 || len(ips) > maxResolvedAddrs {
		return nil, errAddress
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, errAddress
		}
	}
	for _, ip := range ips {
		conn, err := dialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, errors.New("image host unavailable")
}

func checkRedirect(next *http.Request, via []*http.Request) error {
	if len(via) == 0 || len(via) > maxRedirects || (via[len(via)-1].URL.Scheme == "https" && next.URL.Scheme != "https") {
		return errAddress
	}
	_, err := imageURL(next.URL.String())
	return err
}

type remoteImageTransport struct {
	base http.RoundTripper
}

func (t remoteImageTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header = http.Header{"Accept": {"image/png,image/jpeg,image/gif"}, "User-Agent": {"we-image-preview/1"}}
	return t.base.RoundTrip(clone)
}

// Fetch downloads rawURL and returns a bounded PNG preview of its first frame.
// Only public HTTP(S) addresses are contacted; credentials, cookies, proxies,
// referrers, private-network targets and HTTPS downgrades are rejected.
func Fetch(ctx context.Context, rawURL string) (Image, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_OFFLINE"))) {
	case "1", "true", "yes", "on":
		return Image{}, errors.New("offline mode")
	}
	u, err := imageURL(rawURL)
	if err != nil {
		return Image{}, err
	}
	transport := &http.Transport{
		DialContext:            dialPublic,
		DisableCompression:     true,
		DisableKeepAlives:      true,
		TLSHandshakeTimeout:    tlsHandshakeLimit,
		MaxResponseHeaderBytes: 64 << 10,
	}
	defer transport.CloseIdleConnections()
	// #nosec G107 -- URL and redirects are validated, and dialPublic connects only to a verified public IP.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Image{}, errAddress
	}
	resp, err := newHTTPClient(transport).Do(req)
	if err != nil {
		return Image{}, errors.New("image download failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > MaxBytes {
		return Image{}, errors.New("image unavailable or too large")
	}
	return decodePreview(resp.Body)
}

func decodePreview(r io.Reader) (Image, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil || len(data) > MaxBytes {
		return Image{}, errTooBig
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "gif") ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxSide || cfg.Height > maxSide || cfg.Width*cfg.Height > maxPixels {
		return Image{}, errTooBig
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Image{}, errors.New("invalid image")
	}
	var buf previewBuffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, decoded); err != nil {
		return Image{}, errTooBig
	}
	return Image{PNG: buf.Bytes(), Width: decoded.Bounds().Dx(), Height: decoded.Bounds().Dy()}, nil
}

type previewBuffer struct{ bytes.Buffer }

func (b *previewBuffer) Write(p []byte) (int, error) {
	if len(p) > MaxBytes-b.Len() {
		return 0, errTooBig
	}
	return b.Buffer.Write(p)
}

// EOF: "remoteimage.go"
