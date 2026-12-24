// File: "lua_oauth.go"

package ext

import (
	"context"
	"net/url"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

func (r *LuaRuntime) oauthEndpoint(call string, L *lua.LState, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		L.RaiseError("%s: invalid http/https endpoint", call)
		return "", false
	}
	if !permissionAllowsHost(r.man.Permissions, "net", u.Hostname()) {
		if !permissionGranted(r.man.Permissions, "net-ask") || r.opts.Capabilities.OAuthPostForm == nil {
			L.RaiseError("permission denied: %s endpoint (%s)", call, u.Hostname())
			return "", false
		}
	}
	return raw, true
}

func (r *LuaRuntime) oauthProvider(call string, L *lua.LState, raw string) (string, bool) {
	provider := strings.TrimSpace(raw)
	if provider == "" || len(provider) > 64 || strings.ContainsAny(provider, "/ \t\r\n") {
		L.RaiseError("%s: invalid provider name", call)
		return "", false
	}
	if !permissionAllowsName(r.man.Permissions, "auth", provider) {
		L.RaiseError("permission denied: %s provider (%s)", call, provider)
		return "", false
	}
	return provider, true
}

func oauthOpt(opts *lua.LTable, name string) lua.LValue {
	v := opts.RawGetString(name)
	if v == nil {
		return lua.LNil
	}
	return v
}

// oauthDeviceStartImpl runs we.oauth.device_start(opts).
func (r *LuaRuntime) oauthDeviceStartImpl(L *lua.LState) int {
	opts, ok := L.Get(1).(*lua.LTable)
	if !ok || L.Get(1) == lua.LNil {
		L.RaiseError("oauth.device_start: options table is required")
		return 0
	}
	providerVal := oauthOpt(opts, "provider")
	provider, ok := providerVal.(lua.LString)
	if !ok {
		L.RaiseError("oauth.device_start: provider is required")
		return 0
	}
	if _, ok := r.oauthProvider("oauth.device_start", L, string(provider)); !ok {
		return 0
	}
	endpointVal := opts.RawGetString("endpoint")
	if endpointVal == nil || endpointVal == lua.LNil {
		endpointVal = opts.RawGetString("device_authorization_endpoint")
	}
	ep, ok := endpointVal.(lua.LString)
	if !ok {
		L.RaiseError("oauth.device_start: endpoint is required")
		return 0
	}
	endpoint, ok := r.oauthEndpoint("oauth.device_start", L, string(ep))
	if !ok {
		return 0
	}
	clientID, ok := opts.RawGetString("client_id").(lua.LString)
	if !ok || strings.TrimSpace(string(clientID)) == "" {
		L.RaiseError("oauth.device_start: client_id is required")
		return 0
	}
	form := map[string]string{"client_id": strings.TrimSpace(string(clientID))}
	if scope, ok := opts.RawGetString("scope").(lua.LString); ok && strings.TrimSpace(string(scope)) != "" {
		form["scope"] = strings.TrimSpace(string(scope))
	}
	if r.opts.Capabilities.OAuthPostForm == nil {
		L.RaiseError("oauth.device_start: unavailable")
		return 0
	}
	ctx, cancel := context.WithTimeout(r.L.Context(), r.oauthTimeout())
	defer cancel()
	resp, err := r.opts.Capabilities.OAuthPostForm(ctx, endpoint, form)
	if err != nil {
		L.RaiseError("oauth.device_start: %v", err)
		return 0
	}
	out := L.NewTable()
	if code, ok := resp["error"].(string); ok && code != "" {
		out.RawSetString("error", lua.LString(code))
		L.Push(out)
		return 1
	}
	for _, key := range []string{"device_code", "user_code", "verification_uri", "verification_uri_complete"} {
		if v, ok := resp[key].(string); ok && v != "" {
			out.RawSetString(key, lua.LString(v))
		}
	}
	for _, key := range []string{"expires_in", "interval"} {
		if v, ok := resp[key].(float64); ok {
			out.RawSetString(key, lua.LNumber(v))
		}
	}
	if out.RawGetString("device_code") == lua.LNil || out.RawGetString("user_code") == lua.LNil || out.RawGetString("verification_uri") == lua.LNil {
		L.RaiseError("oauth.device_start: invalid response")
		return 0
	}
	L.Push(out)
	return 1
}

func (r *LuaRuntime) oauthTimeout() time.Duration {
	if r.opts.Timeout <= 0 {
		return DefaultTimeout
	}
	return r.opts.Timeout
}

func (r *LuaRuntime) oauthTokenImpl(L *lua.LState) int {
	opts, ok := L.Get(1).(*lua.LTable)
	if !ok || L.Get(1) == lua.LNil {
		L.RaiseError("oauth.token: options table is required")
		return 0
	}
	providerVal := oauthOpt(opts, "provider")
	provider, ok := providerVal.(lua.LString)
	if !ok {
		L.RaiseError("oauth.token: provider is required")
		return 0
	}
	if _, ok := r.oauthProvider("oauth.token", L, string(provider)); !ok {
		return 0
	}
	endpointVal := opts.RawGetString("endpoint")
	if endpointVal == nil || endpointVal == lua.LNil {
		endpointVal = opts.RawGetString("token_endpoint")
	}
	ep, ok := endpointVal.(lua.LString)
	if !ok {
		L.RaiseError("oauth.token: endpoint is required")
		return 0
	}
	endpoint, ok := r.oauthEndpoint("oauth.token", L, string(ep))
	if !ok {
		return 0
	}
	clientID, ok := opts.RawGetString("client_id").(lua.LString)
	if !ok || strings.TrimSpace(string(clientID)) == "" {
		L.RaiseError("oauth.token: client_id is required")
		return 0
	}
	grantVal, ok := opts.RawGetString("grant_type").(lua.LString)
	if !ok {
		L.RaiseError("oauth.token: grant_type is required")
		return 0
	}
	grant := strings.TrimSpace(string(grantVal))
	form := map[string]string{"client_id": strings.TrimSpace(string(clientID)), "grant_type": grant}
	add := func(key, optName string) {
		if v, ok := opts.RawGetString(optName).(lua.LString); ok && string(v) != "" {
			form[key] = string(v)
		}
	}
	add("client_secret", "client_secret")
	switch grant {
	case "refresh_token":
		add("refresh_token", "refresh_token")
		if form["refresh_token"] == "" {
			L.RaiseError("oauth.token: refresh_token is required")
			return 0
		}
	case "urn:ietf:params:oauth:grant-type:device_code":
		add("device_code", "device_code")
		if form["device_code"] == "" {
			L.RaiseError("oauth.token: device_code is required")
			return 0
		}
	case "authorization_code":
		add("code", "code")
		add("redirect_uri", "redirect_uri")
		add("code_verifier", "code_verifier")
		if form["code"] == "" {
			L.RaiseError("oauth.token: code is required")
			return 0
		}
	case "client_credentials":
	default:
		L.RaiseError("oauth.token: unsupported grant_type")
		return 0
	}
	if r.opts.Capabilities.OAuthPostForm == nil {
		L.RaiseError("oauth.token: unavailable")
		return 0
	}
	ctx, cancel := context.WithTimeout(r.L.Context(), r.oauthTimeout())
	defer cancel()
	resp, err := r.opts.Capabilities.OAuthPostForm(ctx, endpoint, form)
	if err != nil {
		L.RaiseError("oauth.token: %v", err)
		return 0
	}
	out := L.NewTable()
	if code, ok := resp["error"].(string); ok && code != "" {
		out.RawSetString("error", lua.LString(code))
		L.Push(out)
		return 1
	}
	for _, key := range []string{"access_token", "token_type", "scope", "refresh_token", "id_token"} {
		if v, ok := resp[key].(string); ok && v != "" {
			out.RawSetString(key, lua.LString(v))
		}
	}
	if v, ok := resp["expires_in"].(float64); ok {
		out.RawSetString("expires_in", lua.LNumber(v))
	}
	if out.RawGetString("access_token") == lua.LNil {
		L.RaiseError("oauth.token: invalid response")
		return 0
	}
	L.Push(out)
	return 1
}

// EOF: "lua_oauth.go"

func (r *LuaRuntime) oauthAuthorizeStartImpl(L *lua.LState) int {
	opts, ok := L.Get(1).(*lua.LTable)
	if !ok || L.Get(1) == lua.LNil {
		L.RaiseError("oauth.authorize_start: options table is required")
		return 0
	}
	providerVal := oauthOpt(opts, "provider")
	provider, ok := providerVal.(lua.LString)
	if !ok {
		L.RaiseError("oauth.authorize_start: provider is required")
		return 0
	}
	if _, ok := r.oauthProvider("oauth.authorize_start", L, string(provider)); !ok {
		return 0
	}
	if r.opts.Capabilities.OAuthAuthorizeStart == nil {
		L.RaiseError("oauth.authorize_start: unavailable")
		return 0
	}
	ctx, cancel := context.WithTimeout(r.L.Context(), r.oauthTimeout())
	defer cancel()
	resp, err := r.opts.Capabilities.OAuthAuthorizeStart(ctx, luaTableToMap(opts))
	if err != nil {
		L.RaiseError("oauth.authorize_start: %v", err)
		return 0
	}
	out := L.NewTable()
	for _, key := range []string{"handle", "url", "redirect_uri"} {
		if v, ok := resp[key].(string); ok && v != "" {
			out.RawSetString(key, lua.LString(v))
		}
	}
	if v, ok := resp["expires_in"].(float64); ok {
		out.RawSetString("expires_in", lua.LNumber(v))
	}
	if v, ok := resp["opened"].(bool); ok {
		out.RawSetString("opened", lua.LBool(v))
	}
	if out.RawGetString("handle") == lua.LNil || out.RawGetString("url") == lua.LNil {
		L.RaiseError("oauth.authorize_start: invalid response")
		return 0
	}
	L.Push(out)
	return 1
}

func (r *LuaRuntime) oauthAuthorizePollImpl(L *lua.LState) int {
	handle := strings.TrimSpace(L.CheckString(1))
	if handle == "" {
		L.RaiseError("oauth.authorize_poll: handle is required")
		return 0
	}
	if r.opts.Capabilities.OAuthAuthorizePoll == nil {
		L.RaiseError("oauth.authorize_poll: unavailable")
		return 0
	}
	ctx, cancel := context.WithTimeout(r.L.Context(), r.oauthTimeout())
	defer cancel()
	resp, err := r.opts.Capabilities.OAuthAuthorizePoll(ctx, handle)
	if err != nil {
		L.RaiseError("oauth.authorize_poll: %v", err)
		return 0
	}
	out := L.NewTable()
	if pending, _ := resp["pending"].(bool); pending {
		out.RawSetString("pending", lua.LTrue)
		L.Push(out)
		return 1
	}
	if code, ok := resp["error"].(string); ok && code != "" {
		out.RawSetString("error", lua.LString(code))
		L.Push(out)
		return 1
	}
	for _, key := range []string{"access_token", "token_type", "scope", "refresh_token", "id_token"} {
		if v, ok := resp[key].(string); ok && v != "" {
			out.RawSetString(key, lua.LString(v))
		}
	}
	if v, ok := resp["expires_in"].(float64); ok {
		out.RawSetString("expires_in", lua.LNumber(v))
	}
	if out.RawGetString("access_token") == lua.LNil {
		L.RaiseError("oauth.authorize_poll: invalid response")
		return 0
	}
	L.Push(out)
	return 1
}

func (r *LuaRuntime) oauthAuthorizeCancelImpl(L *lua.LState) int {
	handle := strings.TrimSpace(L.CheckString(1))
	if handle == "" {
		L.RaiseError("oauth.authorize_cancel: handle is required")
		return 0
	}
	if r.opts.Capabilities.OAuthAuthorizeCancel == nil {
		L.RaiseError("oauth.authorize_cancel: unavailable")
		return 0
	}
	if err := r.opts.Capabilities.OAuthAuthorizeCancel(handle); err != nil {
		L.RaiseError("oauth.authorize_cancel: %v", err)
		return 0
	}
	L.Push(lua.LTrue)
	return 1
}
