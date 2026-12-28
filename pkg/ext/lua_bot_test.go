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

// TestLuaBotAsyncClients holds one model call until its socket disconnects.
func TestLuaBotAsyncClients(t *testing.T) {
	dir, m := makeLuaExt(t, `
local pending={}
function invoke()
 return we.http.serve({token="fixture", ws={
  ["/chat"]=function(event,conn,payload)
   if event=="close" then
    if pending[conn] then we.task.cancel(pending[conn]);pending[conn]=nil end
   elseif event=="message" then
    if payload.data=="poll" then
     if not pending[conn] then conn:send("empty");return end
     local out,err=we.task.result(pending[conn])
     if not out then conn:send(err.code);return end
     pending[conn]=nil
     conn:send(out.value.text)
    else
     pending[conn]=assert(we.model.completeAsync({{role="user",content=payload.data}},{model="mock/m"}))
     conn:send("accepted")
    end
   end
  end,
 }}):url()
end`)
	m.Permissions = map[string]any{"model": true, "listen": true, "session-tasks": true}
	h := timerTestHost()
	defer h.Close()
	h.SetScope("chat", "chat", dir, true)
	started, cancelled := make(chan struct{}), make(chan struct{})
	rt := startTimerTest(t, h, dir, m, LuaOptions{TaskGrant: func(string) string { return "rule" }, Capabilities: LuaCapabilities{
		ModelComplete: func(ctx context.Context, messages []any, _ map[string]any) (any, error) {
			text := messages[0].(map[string]any)["content"].(string)
			if text == "slow" {
				close(started)
				<-ctx.Done()
				close(cancelled)
				return nil, ctx.Err()
			}
			return map[string]any{"text": "reply:" + text}, nil
		},
	}})
	defer rt.Close()
	raw, err := rt.Invoke(t.Context(), "start", nil)
	if err != nil {
		t.Fatal(err)
	}
	var addr string
	if err = json.Unmarshal(raw, &addr); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	dial := func() *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, strings.Replace(addr, "http://", "ws://", 1)+"/chat", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer fixture"}}})
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	ask := func(conn *websocket.Conn, text string) string {
		t.Helper()
		if err := conn.Write(ctx, websocket.MessageText, []byte(text)); err != nil {
			t.Fatal(err)
		}
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	slow := dial()
	defer func() { _ = slow.CloseNow() }()
	if ask(slow, "slow") != "accepted" {
		t.Fatal("slow request was not admitted")
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("slow model did not start")
	}
	fast := dial()
	defer func() { _ = fast.CloseNow() }()
	if ask(fast, "poll") != "empty" || ask(fast, "fast") != "accepted" {
		t.Fatal("incorrect client binding")
	}
	for {
		reply := ask(fast, "poll")
		if reply == "reply:fast" {
			break
		}
		if reply != "pending" {
			t.Fatal(reply)
		}
		time.Sleep(time.Millisecond)
	}
	if ask(slow, "poll") != "pending" {
		t.Fatal("slow client received another response")
	}
	if err := slow.Close(websocket.StatusNormalClosure, "done"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-cancelled:
	case <-ctx.Done():
		t.Fatal("disconnect did not cancel job")
	}
	if ask(fast, "poll") != "empty" {
		t.Fatal("stale client response")
	}
}

// EOF: "lua_bot_test.go"
