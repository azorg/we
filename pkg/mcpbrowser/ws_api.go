// File: "ws_api.go"

package mcpbrowser

import (
	"context"
	"time"
)

// WSConn is a minimal client WebSocket connection used by the browser
// drivers to speak their protocol (WebDriver BiDi, DevTools Protocol).
type WSConn struct {
	c *wsConn
}

// DialWS opens a client WebSocket connection to rawURL.
func DialWS(ctx context.Context, rawURL string, timeout time.Duration) (*WSConn, error) {
	c, err := dialWS(ctx, rawURL, timeout)
	if err != nil {
		return nil, err
	}
	return &WSConn{c: c}, nil
}

// WriteText sends one text message.
func (w *WSConn) WriteText(payload []byte) error {
	return w.c.writeText(payload)
}

// ReadMessage returns the next complete text or binary message, answering
// ping frames.
func (w *WSConn) ReadMessage(ctx context.Context, timeout time.Duration) ([]byte, error) {
	return w.c.readMessage(ctx, timeout)
}

// Close closes the underlying connection.
func (w *WSConn) Close() error {
	return w.c.close()
}

// EOF: "ws_api.go"
