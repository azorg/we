// File: "lua_bot_test.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestLuaBotWebSocketCompletion(t *testing.T) {
	dir, manifest := makeLuaExt(t, `
function invoke()
  return we.http.serve({token="test-only", ws={
    ["/chat"] = function(event, conn, payload)
      if event ~= "message" then return end
      local result = we.model.complete({{role="user", content=payload.data}}, {max_tokens=32})
      conn:send(result.text)
    end,
  }}):url()
end`)
	manifest.Permissions = map[string]any{"listen": true, "model": true}
	deadline := make(chan error, 1)
	rt, err := StartLua(dir, manifest, LuaOptions{Timeout: 500 * time.Millisecond, Capabilities: LuaCapabilities{
		ModelComplete: func(ctx context.Context, messages []any, opts map[string]any) (any, error) {
			if len(messages) != 1 || opts["max_tokens"] != float64(32) {
				return nil, errors.New("invalid completion arguments")
			}
			message, ok := messages[0].(map[string]any)
			if !ok || message["role"] != "user" {
				return nil, errors.New("invalid completion message")
			}
			switch message["content"] {
			case "ping":
				return map[string]any{"text": "answer"}, nil
			case "slow":
				<-ctx.Done()
				deadline <- ctx.Err()
				return nil, ctx.Err()
			default:
				return nil, errors.New("unexpected prompt")
			}
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(t.Context(), "start", nil)
	if err != nil {
		t.Fatal(err)
	}
	var url string
	if err := json.Unmarshal(raw, &url); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, strings.Replace(url, "http://", "ws://", 1)+"/chat", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer test-only"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	if err := conn.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	kind, answer, err := conn.Read(ctx)
	if err != nil || kind != websocket.MessageText || string(answer) != "answer" {
		t.Fatalf("completion reply: kind=%v answer=%q err=%v", kind, answer, err)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte("slow")); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-deadline:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("completion context: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("completion missed handler deadline")
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusInternalError {
		t.Fatalf("expected handler error to close WebSocket with 1011: %v", err)
	}
}

// EOF: "lua_bot_test.go"
