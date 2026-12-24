// File: "ws.go"

package mcpbrowser

import (
	"bufio"
	"context"
	"crypto/rand"
	// #nosec G505 -- RFC 6455 WebSocket handshake requires SHA-1 for Sec-WebSocket-Accept
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	wsGUID           = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsMaxMessage     = 32 << 20
	wsDefaultTimeout = 30 * time.Second
)

// ErrWSClosed reports a closed WebSocket connection.
var ErrWSClosed = errors.New("mcpbrowser: websocket closed")

type wsConn struct {
	conn net.Conn
	br   *bufio.Reader
	mu   sync.Mutex
}

// dialWS opens a client WebSocket connection to ws://host:port/path.
func dialWS(ctx context.Context, rawURL string, timeout time.Duration) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("mcpbrowser: websocket url: %w", err)
	}
	if u.Scheme != "ws" {
		return nil, fmt.Errorf("mcpbrowser: unsupported websocket scheme %q", u.Scheme)
	}
	host := u.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(host, "80")
	}
	if timeout <= 0 {
		timeout = wsDefaultTimeout
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	keyBytes := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, keyBytes); err != nil {
		_ = conn.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(keyBytes)
	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + u.Host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReaderSize(conn, 64*1024)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mcpbrowser: websocket handshake: %w", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		return nil, fmt.Errorf("mcpbrowser: websocket handshake HTTP %d", resp.StatusCode)
	}
	// #nosec G401 -- RFC 6455 WebSocket handshake requires SHA-1 for Sec-WebSocket-Accept
	sum := sha1.Sum([]byte(key + wsGUID))
	wantAccept := base64.StdEncoding.EncodeToString(sum[:])
	if strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept")) != wantAccept {
		_ = conn.Close()
		return nil, errors.New("mcpbrowser: websocket handshake accept mismatch")
	}
	_ = conn.SetDeadline(time.Time{})
	return &wsConn{conn: conn, br: br}, nil
}

// close closes the underlying connection.
func (c *wsConn) close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// writeFrame writes one masked client frame.
func (c *wsConn) writeFrame(opcode byte, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return ErrWSClosed
	}
	var mask [4]byte
	if _, err := io.ReadFull(rand.Reader, mask[:]); err != nil {
		return err
	}
	head := make([]byte, 0, 14)
	head = append(head, 0x80|opcode)
	n := len(payload)
	switch {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xffff:
		head = append(head, 0x80|126)
		head = binary.BigEndian.AppendUint16(head, uint16(n))
	default:
		head = append(head, 0x80|127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	head = append(head, mask[:]...)
	masked := make([]byte, n)
	for i, b := range payload {
		masked[i] = b ^ mask[i%4]
	}
	if _, err := c.conn.Write(head); err != nil {
		return err
	}
	_, err := c.conn.Write(masked)
	return err
}

// writeText sends one text message.
func (c *wsConn) writeText(payload []byte) error {
	if len(payload) > wsMaxMessage {
		return fmt.Errorf("mcpbrowser: websocket message too large (%d bytes)", len(payload))
	}
	return c.writeFrame(0x1, payload)
}

// readFrame reads one unmasked server frame.
func (c *wsConn) readFrame() (fin bool, opcode byte, payload []byte, err error) {
	var head [2]byte
	if _, err = io.ReadFull(c.br, head[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return false, 0, nil, ErrWSClosed
		}
		return false, 0, nil, err
	}
	fin = head[0]&0x80 != 0
	if head[0]&0x70 != 0 {
		return false, 0, nil, errors.New("mcpbrowser: websocket reserved bits set")
	}
	opcode = head[0] & 0x0f
	masked := head[1]&0x80 != 0
	n := uint64(head[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err = io.ReadFull(c.br, b[:]); err != nil {
			return false, 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err = io.ReadFull(c.br, b[:]); err != nil {
			return false, 0, nil, err
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	if masked {
		return false, 0, nil, errors.New("mcpbrowser: websocket server frame must not be masked")
	}
	if n > wsMaxMessage {
		return false, 0, nil, fmt.Errorf("mcpbrowser: websocket frame too large (%d bytes)", n)
	}
	if opcode >= 0x8 && (n > 125 || !fin) {
		return false, 0, nil, errors.New("mcpbrowser: invalid websocket control frame")
	}
	payload = make([]byte, int(n))
	if _, err = io.ReadFull(c.br, payload); err != nil {
		return false, 0, nil, err
	}
	return fin, opcode, payload, nil
}

// readMessage returns the next complete text or binary message, answering
// ping frames and rejecting unexpected control/data sequences.
func (c *wsConn) readMessage(ctx context.Context, timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		timeout = wsDefaultTimeout
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := c.conn.SetReadDeadline(deadline); err != nil {
		return nil, err
	}
	var data []byte
	started := false
	for {
		fin, opcode, payload, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch opcode {
		case 0x9: // ping
			if err := c.writeFrame(0xA, payload); err != nil {
				return nil, err
			}
			continue
		case 0xA: // pong
			continue
		case 0x8: // close
			_ = c.writeFrame(0x8, payload)
			return nil, ErrWSClosed
		case 0x0: // continuation
			if !started {
				return nil, errors.New("mcpbrowser: unexpected websocket continuation frame")
			}
			if len(data)+len(payload) > wsMaxMessage {
				return nil, errors.New("mcpbrowser: websocket message too large")
			}
			data = append(data, payload...)
		case 0x1, 0x2:
			if started {
				return nil, errors.New("mcpbrowser: nested websocket data frame")
			}
			started = true
			data = append(data, payload...)
		default:
			return nil, fmt.Errorf("mcpbrowser: unsupported websocket opcode %d", opcode)
		}
		if fin && started {
			return data, nil
		}
	}
}

// EOF: "ws.go"
