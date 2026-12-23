// File: "oauth_lifecycle_test.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLuaOAuthAuthorizeBridge(t *testing.T) {
	dir, m := makeLuaExt(t, `
function invoke(name, args)
  if name == "authorize_start" then
    return we.oauth.authorize_start(args.options)
  end
  return we.oauth[name](args.handle)
end
`)
	m.Permissions = map[string]any{"auth": []string{"demo"}}
	type call struct {
		op  string
		arg any
	}
	start := "authorize_start"
	poll := "authorize_poll"
	cancel := "authorize_cancel"
	options := map[string]any{"provider": "demo", "scope": "read"}
	startArgs := map[string]any{"options": options}
	handle := map[string]any{"handle": " demo-flow "}
	blank := map[string]any{"handle": " "}
	startCall := []call{{start, options}}
	pollCall := []call{{poll, "demo-flow"}}
	cancelCall := []call{{cancel, "demo-flow"}}
	cases := []struct {
		name, op    string
		args        map[string]any
		response    map[string]any
		callbackErr error
		unavailable bool
		want        map[string]any
		fail        string
		calls       []call
	}{
		{name: "missing options", op: start, fail: "oauth.authorize_start: options table is required"},
		{name: "missing provider", op: start, args: map[string]any{"options": map[string]any{}}, fail: "oauth.authorize_start: provider is required"},
		{name: "invalid provider", op: start, args: map[string]any{"options": map[string]any{"provider": " "}}, fail: "oauth.authorize_start: invalid provider name"},
		{name: "unlisted provider", op: start, args: map[string]any{"options": map[string]any{"provider": "other"}}, fail: "permission denied: oauth.authorize_start provider (other)"},
		{name: "start unavailable", op: start, args: startArgs, unavailable: true, fail: "oauth.authorize_start: unavailable"},
		{name: "start callback error", op: start, args: startArgs, callbackErr: errors.New("opener unavailable"), fail: "oauth.authorize_start: opener unavailable", calls: startCall},
		{name: "missing url", op: start, args: startArgs, response: map[string]any{"handle": "demo-flow"}, fail: "oauth.authorize_start: invalid response", calls: startCall},
		{name: "missing handle", op: start, args: startArgs, response: map[string]any{"url": "https://auth.example/authorize"}, fail: "oauth.authorize_start: invalid response", calls: startCall},
		{name: "started", op: start, args: startArgs, calls: startCall,
			response: map[string]any{"handle": "demo-flow", "url": "https://auth.example/authorize", "redirect_uri": "http://127.0.0.1:8765/callback", "opened": false, "expires_in": float64(60), "detail": "internal"},
			want:     map[string]any{"handle": "demo-flow", "url": "https://auth.example/authorize", "redirect_uri": "http://127.0.0.1:8765/callback", "opened": false, "expires_in": float64(60)}},
		{name: "poll missing handle", op: poll, args: blank, fail: "oauth.authorize_poll: handle is required"},
		{name: "poll unavailable", op: poll, args: handle, unavailable: true, fail: "oauth.authorize_poll: unavailable"},
		{name: "poll callback error", op: poll, args: handle, callbackErr: errors.New("flow unavailable"), fail: "oauth.authorize_poll: flow unavailable", calls: pollCall},
		{name: "pending", op: poll, args: handle, response: map[string]any{"pending": true, "detail": "waiting"}, want: map[string]any{"pending": true}, calls: pollCall},
		{name: "expired", op: poll, args: handle, response: map[string]any{"pending": false, "error": "expired_token", "detail": "expired"}, want: map[string]any{"error": "expired_token"}, calls: pollCall},
		{name: "empty token", op: poll, args: handle, response: map[string]any{"access_token": ""}, fail: "oauth.authorize_poll: invalid response", calls: pollCall},
		{name: "completed", op: poll, args: handle, calls: pollCall,
			response: map[string]any{"access_token": "fixture-access", "token_type": "Bearer", "scope": "read", "refresh_token": "fixture-refresh", "id_token": "fixture-id", "expires_in": float64(900), "detail": "internal"},
			want:     map[string]any{"access_token": "fixture-access", "token_type": "Bearer", "scope": "read", "refresh_token": "fixture-refresh", "id_token": "fixture-id", "expires_in": float64(900)}},
		{name: "cancel missing handle", op: cancel, args: blank, fail: "oauth.authorize_cancel: handle is required"},
		{name: "cancel unavailable", op: cancel, args: handle, unavailable: true, fail: "oauth.authorize_cancel: unavailable"},
		{name: "cancel callback error", op: cancel, args: handle, callbackErr: errors.New("already closed"), fail: "oauth.authorize_cancel: already closed", calls: cancelCall},
		{name: "canceled", op: cancel, args: handle, calls: cancelCall},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []call
			var contexts []context.Context
			var opts LuaOptions
			if !tc.unavailable {
				opts.Capabilities.OAuthAuthorizeStart = func(ctx context.Context, opts map[string]any) (map[string]any, error) {
					calls = append(calls, call{start, opts})
					contexts = append(contexts, ctx)
					return tc.response, tc.callbackErr
				}
				opts.Capabilities.OAuthAuthorizePoll = func(ctx context.Context, handle string) (map[string]any, error) {
					calls = append(calls, call{poll, handle})
					contexts = append(contexts, ctx)
					return tc.response, tc.callbackErr
				}
				opts.Capabilities.OAuthAuthorizeCancel = func(handle string) error {
					calls = append(calls, call{cancel, handle})
					return tc.callbackErr
				}
			}
			rt, err := StartLua(dir, m, opts)
			if err != nil || rt == nil {
				t.Fatalf("StartLua: runtime present=%v, err=%v; want a runtime without error", rt != nil, err)
			}
			defer rt.Close()
			ctx, stop := context.WithTimeout(t.Context(), time.Second)
			defer stop()
			raw, err := rt.Invoke(ctx, tc.op, tc.args)
			if tc.fail != "" {
				if raw != nil || err == nil || !strings.Contains(err.Error(), tc.fail) {
					t.Fatalf("Invoke = %s, %v; want nil and %q", raw, err, tc.fail)
				}
			} else if err != nil {
				t.Fatalf("Invoke = %s, %v; want success", raw, err)
			} else if tc.op == cancel {
				if string(raw) != "true" {
					t.Fatalf("cancel result = %s, want true", raw)
				}
			} else {
				var got map[string]any
				if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("result = %s, decode error=%v; want %#v", raw, err, tc.want)
				}
			}
			if !reflect.DeepEqual(calls, tc.calls) {
				t.Fatalf("calls = %#v; want %#v", calls, tc.calls)
			}
			wantContexts := 0
			if tc.op != cancel {
				wantContexts = len(tc.calls)
			}
			if len(contexts) != wantContexts {
				t.Fatalf("callback contexts = %d, want %d", len(contexts), wantContexts)
			}
			for _, got := range contexts {
				deadline, ok := got.Deadline()
				want, okWant := ctx.Deadline()
				if !ok || !okWant || !deadline.Equal(want) || got.Err() != context.Canceled {
					t.Fatalf("callback context deadline = %v (%v), err=%v; want %v and canceled after return", deadline, ok, got.Err(), want)
				}
			}
		})
	}
}

// EOF: "oauth_lifecycle_test.go"
