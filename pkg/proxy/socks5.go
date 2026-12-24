// File: "socks5.go"

package proxy

// SOCKS5 client protocol handling adapted from cnet/pkg/proxy/socks5 at
// revision ff43d2bd5d908f3ab5ea8395f32a034b3363a2ee.
// origin: cnet/pkg/proxy/socks5 @ ff43d2bd5d908f3ab5ea8395f32a034b3363a2ee

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	socks5Version = 0x05

	socks5MethodNoAuth       = 0x00
	socks5MethodUsernamePass = 0x02
	socks5MethodNoAcceptable = 0xFF

	socks5CmdConnect = 0x01

	socks5ATypeIPv4   = 0x01
	socks5ATypeDomain = 0x03
	socks5ATypeIPv6   = 0x04

	socks5ReplySuccess = 0x00

	socks5AuthVersion = 0x01

	socks5HandshakeTimeout = 30 * time.Second
)

func socks5ReplyMessage(reply byte) string {
	switch reply {
	case socks5ReplySuccess:
		return "success"
	case 0x01:
		return "general failure"
	case 0x02:
		return "connection not allowed"
	case 0x03:
		return "network unreachable"
	case 0x04:
		return "host unreachable"
	case 0x05:
		return "connection refused"
	case 0x06:
		return "TTL expired"
	case 0x07:
		return "command not supported"
	case 0x08:
		return "address type not supported"
	default:
		return fmt.Sprintf("unknown reply code 0x%02x", reply)
	}
}

// dialSOCKS5 establishes a TCP connection to target through the SOCKS5 proxy.
// The proxy receives ATYP=domain for host names so DNS resolution is remote.
// The handshake deadline is cleared before returning a long-lived tunnel.
func (c Config) dialSOCKS5(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), target string) (net.Conn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("proxy: SOCKS5 connect: %w", err)
	}
	conn, err := dial(ctx, "tcp", c.Address())
	if err != nil {
		return nil, fmt.Errorf("proxy: connect SOCKS5 proxy: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = conn.Close()
		}
	}()
	if deadline, has := ctx.Deadline(); has {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, fmt.Errorf("proxy: set SOCKS5 handshake deadline: %w", err)
		}
	} else {
		if err := conn.SetDeadline(time.Now().Add(socks5HandshakeTimeout)); err != nil {
			return nil, fmt.Errorf("proxy: set SOCKS5 handshake deadline: %w", err)
		}
	}
	// Cancel the handshake promptly when the caller context is cancelled even
	// without a deadline. The callback is detached after the handshake so it
	// never closes a long-lived tunnel.
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	err = c.socks5Handshake(conn, target)
	if !stopCancel() && err == nil {
		err = errors.New("proxy: SOCKS5 connect cancelled")
	}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("proxy: SOCKS5 connect: %w", ctxErr)
		}
		if deadline, has := ctx.Deadline(); has && !time.Now().Before(deadline) {
			return nil, fmt.Errorf("proxy: SOCKS5 connect: %w", context.DeadlineExceeded)
		}
		return nil, err
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, fmt.Errorf("proxy: clear SOCKS5 handshake deadline: %w", err)
	}
	ok = true
	return conn, nil
}

func (c Config) socks5Handshake(conn net.Conn, target string) error {
	methods := []byte{socks5MethodNoAuth}
	if c.HasAuth() {
		methods = append(methods, socks5MethodUsernamePass)
	}
	greeting := make([]byte, 0, 2+len(methods))
	// #nosec G115 -- SOCKS5 methods list has at most two entries
	greeting = append(greeting, socks5Version, byte(len(methods)))
	greeting = append(greeting, methods...)
	if _, err := conn.Write(greeting); err != nil {
		return fmt.Errorf("proxy: SOCKS5 write greeting: %w", err)
	}
	selected := make([]byte, 2)
	if _, err := io.ReadFull(conn, selected); err != nil {
		return fmt.Errorf("proxy: SOCKS5 read method selection: %w", err)
	}
	if selected[0] != socks5Version {
		return fmt.Errorf("proxy: SOCKS5 invalid version %d", selected[0])
	}
	switch selected[1] {
	case socks5MethodNoAuth:
		// No authentication requested.
	case socks5MethodUsernamePass:
		if !c.HasAuth() {
			return errors.New("proxy: SOCKS5 proxy requires username/password authentication")
		}
		if err := c.socks5Authenticate(conn); err != nil {
			return err
		}
	case socks5MethodNoAcceptable:
		return errors.New("proxy: SOCKS5 proxy rejected all offered authentication methods")
	default:
		return fmt.Errorf("proxy: SOCKS5 proxy selected unsupported authentication method 0x%02x", selected[1])
	}
	req, err := socks5ConnectRequest(target)
	if err != nil {
		return err
	}
	if _, err := conn.Write(req); err != nil {
		return fmt.Errorf("proxy: SOCKS5 write CONNECT request: %w", err)
	}
	if err := socks5ReadReply(conn); err != nil {
		return err
	}
	return nil
}

func (c Config) socks5Authenticate(conn net.Conn) error {
	if len(c.Username) == 0 || len(c.Username) > 255 || len(c.Password) == 0 || len(c.Password) > 255 {
		return errors.New("proxy: SOCKS5 username and password must be 1..255 bytes")
	}
	req := make([]byte, 0, 3+len(c.Username)+len(c.Password))
	// #nosec G115 -- SOCKS5 username/password validated to 1..255 bytes
	req = append(req, socks5AuthVersion, byte(len(c.Username)))
	req = append(req, c.Username...)
	// #nosec G115 -- SOCKS5 username/password validated to 1..255 bytes
	req = append(req, byte(len(c.Password)))
	req = append(req, c.Password...)
	if _, err := conn.Write(req); err != nil {
		return fmt.Errorf("proxy: SOCKS5 write authentication request: %w", err)
	}
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil {
		return fmt.Errorf("proxy: SOCKS5 read authentication response: %w", err)
	}
	if resp[0] != socks5AuthVersion {
		return fmt.Errorf("proxy: SOCKS5 invalid authentication version %d", resp[0])
	}
	if resp[1] != 0x00 {
		return fmt.Errorf("proxy: SOCKS5 authentication failed (status 0x%02x)", resp[1])
	}
	return nil
}

func socks5ConnectRequest(target string) ([]byte, error) {
	host, portStr, err := net.SplitHostPort(target)
	if err != nil || host == "" {
		return nil, errors.New("proxy: invalid SOCKS5 target address")
	}
	port, err := parsePort(portStr)
	if err != nil {
		return nil, errors.New("proxy: invalid SOCKS5 target port")
	}
	buf := make([]byte, 0, 16)
	buf = append(buf, socks5Version, socks5CmdConnect, 0x00)
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			buf = append(buf, socks5ATypeIPv4)
			buf = append(buf, ip4...)
		} else if ip16 := ip.To16(); ip16 != nil {
			buf = append(buf, socks5ATypeIPv6)
			buf = append(buf, ip16...)
		} else {
			return nil, errors.New("proxy: invalid SOCKS5 target IP address")
		}
	} else {
		if len(host) > 255 {
			return nil, errors.New("proxy: SOCKS5 target domain name too long")
		}
		// #nosec G115 -- SOCKS5 domain name validated to at most 255 bytes
		buf = append(buf, socks5ATypeDomain, byte(len(host)))
		buf = append(buf, host...)
	}
	// #nosec G115 -- SOCKS5 port validated to 0..65535
	buf = append(buf, byte(port>>8), byte(port&0xFF))
	return buf, nil
}

func parsePort(portStr string) (int, error) {
	if portStr == "" {
		return 0, errors.New("empty port")
	}
	for _, r := range portStr {
		if r < '0' || r > '9' {
			return 0, errors.New("non-numeric port")
		}
	}
	var port int
	for _, r := range portStr {
		port = port*10 + int(r-'0')
		if port > 65535 {
			return 0, errors.New("port out of range")
		}
	}
	if port < 1 {
		return 0, errors.New("port out of range")
	}
	return port, nil
}

func socks5ReadReply(r io.Reader) error {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return fmt.Errorf("proxy: SOCKS5 read reply: %w", err)
	}
	if header[0] != socks5Version {
		return fmt.Errorf("proxy: SOCKS5 invalid reply version %d", header[0])
	}
	reply := header[1]
	var skip int
	switch header[3] {
	case socks5ATypeIPv4:
		skip = 4
	case socks5ATypeIPv6:
		skip = 16
	case socks5ATypeDomain:
		lenBuf := make([]byte, 1)
		if _, err := io.ReadFull(r, lenBuf); err != nil {
			return fmt.Errorf("proxy: SOCKS5 read reply domain length: %w", err)
		}
		if lenBuf[0] == 0 {
			return errors.New("proxy: SOCKS5 reply has empty domain address")
		}
		skip = int(lenBuf[0])
	default:
		return fmt.Errorf("proxy: SOCKS5 reply has unsupported address type 0x%02x", header[3])
	}
	if skip > 0 {
		if _, err := io.CopyN(io.Discard, r, int64(skip)); err != nil {
			return fmt.Errorf("proxy: SOCKS5 read reply address: %w", err)
		}
	}
	if _, err := io.CopyN(io.Discard, r, 2); err != nil {
		return fmt.Errorf("proxy: SOCKS5 read reply port: %w", err)
	}
	if reply != socks5ReplySuccess {
		return fmt.Errorf("proxy: SOCKS5 CONNECT failed: %s (reply 0x%02x)", socks5ReplyMessage(reply), reply)
	}
	return nil
}

// EOF: "socks5.go"
