// File: "ws_test.go"

package mcpbrowser

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestWSReadMessageAnswersPingAndReassemblesFragments(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	gotPong := make(chan string, 1)
	gotText := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		br := bufio.NewReader(conn)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		key := req.Header.Get("Sec-WebSocket-Key")
		sum := sha1.Sum([]byte(key + wsGUID))
		accept := base64.StdEncoding.EncodeToString(sum[:])
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
		_ = writeWSFrame(conn, true, 0x9, []byte("p"))
		_ = writeWSFrame(conn, false, 0x1, []byte("hello"))
		_ = writeWSFrame(conn, true, 0x0, []byte(" world"))
		payload, opcode, err := readClientFrame(br)
		if err != nil {
			return
		}
		if opcode == 0xA {
			gotPong <- string(payload)
		}
		payload, opcode, err = readClientFrame(br)
		if err != nil {
			return
		}
		if opcode == 0x1 {
			gotText <- string(payload)
		}
		_, _ = io.Copy(io.Discard, br)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := DialWS(ctx, fmt.Sprintf("ws://127.0.0.1:%d/ws", port), 2*time.Second)
	if err != nil {
		t.Fatalf("DialWS: %v", err)
	}
	defer func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	}()
	msg, err := c.ReadMessage(ctx, 2*time.Second)
	if err != nil || string(msg) != "hello world" {
		t.Fatalf("ReadMessage = %q err=%v", msg, err)
	}
	select {
	case pong := <-gotPong:
		if pong != "p" {
			t.Fatalf("pong payload = %q", pong)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not receive pong")
	}
	if err := c.WriteText([]byte("ok")); err != nil {
		t.Fatalf("WriteText: %v", err)
	}
	select {
	case text := <-gotText:
		if text != "ok" {
			t.Fatalf("client text = %q", text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not receive client text")
	}
}

func TestWSReadMessageRejectsMaskedServerFrame(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		br := bufio.NewReader(conn)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		sum := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + wsGUID))
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
		mask := [4]byte{1, 2, 3, 4}
		payload := []byte("x")
		_, _ = conn.Write([]byte{0x81, 0x80 | byte(len(payload)), mask[0], mask[1], mask[2], mask[3], payload[0] ^ mask[0]})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, err := dialWS(ctx, fmt.Sprintf("ws://127.0.0.1:%d/ws", port), time.Second)
	if err != nil {
		t.Fatalf("dialWS: %v", err)
	}
	defer func() { _ = c.close() }()
	if _, err := c.readMessage(ctx, time.Second); err == nil || !errors.Is(err, ErrWSClosed) && !containsText(err.Error(), "must not be masked") {
		t.Fatalf("readMessage error = %v", err)
	}
}

func readClientFrame(br *bufio.Reader) ([]byte, byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(br, head[:]); err != nil {
		return nil, 0, err
	}
	opcode := head[0] & 0x0f
	masked := head[1]&0x80 != 0
	n := uint64(head[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return nil, 0, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return nil, 0, err
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(br, mask[:]); err != nil {
			return nil, 0, err
		}
	}
	payload := make([]byte, int(n))
	if _, err := io.ReadFull(br, payload); err != nil {
		return nil, 0, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return payload, opcode, nil
}

func writeWSFrame(w io.Writer, fin bool, opcode byte, payload []byte) error {
	first := opcode
	if fin {
		first |= 0x80
	}
	head := []byte{first}
	n := len(payload)
	switch {
	case n < 126:
		head = append(head, byte(n))
	case n <= 0xffff:
		head = append(head, 126)
		head = binary.BigEndian.AppendUint16(head, uint16(n))
	default:
		head = append(head, 127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	if _, err := w.Write(head); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func containsText(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestWSMessageSizeTransitions(t *testing.T) {
	client, server := net.Pipe()
	defer func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	for _, conn := range []net.Conn{client, server} {
		if err := conn.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
	}
	c := &WSConn{c: &wsConn{conn: client, br: bufio.NewReader(client)}}
	defer func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, size := range []int{125, 126, 65535, 65536} {
		payload := fmt.Appendf(make([]byte, 0, size), "%0*d", size, size)
		serverResult := make(chan error, 1)
		go func() {
			br := bufio.NewReader(server)
			header, err := br.Peek(2)
			if err != nil {
				serverResult <- err
				return
			}
			wantLength := byte(size)
			if size >= 65536 {
				wantLength = 127
			} else if size >= 126 {
				wantLength = 126
			}
			if header[0] != 0x81 || header[1] != 0x80|wantLength {
				serverResult <- fmt.Errorf("size %d: invalid client header %x", size, header)
				return
			}
			got, opcode, err := readClientFrame(br)
			if err != nil || opcode != 1 || string(got) != string(payload) {
				serverResult <- fmt.Errorf("size %d: invalid client frame (opcode=%d, length=%d, error=%v)", size, opcode, len(got), err)
				return
			}
			serverResult <- writeWSFrame(server, true, 1, payload)
		}()
		if err := c.WriteText(payload); err != nil {
			t.Fatalf("WriteText(%d): %v", size, err)
		}
		got, err := c.ReadMessage(ctx, 0)
		if err != nil || string(got) != string(payload) {
			t.Errorf("ReadMessage(%d) = %d bytes (equal=%t), %v", size, len(got), string(got) == string(payload), err)
		}
		if err := <-serverResult; err != nil {
			t.Fatal(err)
		}
	}
}

func TestWSDialRejectsUnsupportedScheme(t *testing.T) {
	got, err := DialWS(t.Context(), "http://example.test/", time.Second)
	if got != nil || err == nil || err.Error() != `mcpbrowser: unsupported websocket scheme "http"` {
		t.Errorf("DialWS = %v, %v; want nil and unsupported scheme error", got, err)
	}
}

// EOF: "ws_test.go"
