// File: "ext_oauth_flow.go"

package cmd

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/proxy"
)

type oauthAuthFlow struct {
	handle        string
	srv           *http.Server
	ln            net.Listener
	verifier      string
	state         string
	redirectURI   string
	tokenEndpoint string
	clientID      string
	clientSecret  string
	deadline      time.Time
	timer         *time.Timer

	mu      sync.Mutex
	code    string
	errCode string
}

func oauthRandom(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func oauthPKCE() (verifier, challenge string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func (h *extHost) oauthEndpoint(ctx context.Context, extName string, perms map[string]any, raw, field string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%s: invalid http/https URL", field)
	}
	if err := h.oauthAllowHost(ctx, extName, perms, u, field); err != nil {
		return nil, err
	}
	return u, nil
}

func (h *extHost) oauthAllowHost(ctx context.Context, extName string, perms map[string]any, u *url.URL, api string) error {
	if ext.PermissionAllowsHost(perms, u.Hostname()) {
		return nil
	}
	if perms["net-ask"] == true {
		return h.allowDynamicNet(ctx, extName, api, u)
	}
	return fmt.Errorf("%s: permission denied for host %s", api, u.Hostname())
}

func oauthCleanCode(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 128 {
		return "oauth_error"
	}
	for _, r := range raw {
		if r < 0x21 || r > 0x7e {
			return "oauth_error"
		}
	}
	return raw
}

// oauthJSON performs a bounded JSON request using the same offline/proxy and
// redaction rules as oauthPostForm.
func (h *extHost) oauthJSON(ctx context.Context, method, endpoint, contentType string, body []byte) (int, map[string]any, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return 0, nil, errors.New("oauth: invalid http/https URL")
	}
	cfg, _ := h.loadConfig()
	offline := offlineMode() || cfg.Offline
	if offline && !isLoopbackHost(u.Hostname()) && !isLoopbackIP(u.Hostname()) {
		return 0, nil, fmt.Errorf("oauth: offline mode blocks %s", u.Host)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("oauth: build request: %w", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	var base = http.DefaultTransport
	if rawProxy := strings.TrimSpace(cfg.HTTPProxy); rawProxy != "" {
		t, perr := proxy.NewTransport(rawProxy)
		if perr != nil {
			return 0, nil, fmt.Errorf("oauth: invalid proxy configuration: %w", perr)
		}
		base = t
	} else if bt, ok := http.DefaultTransport.(*http.Transport); ok && bt != nil {
		base = bt.Clone()
	}
	timeout := h.timeout
	if timeout <= 0 {
		timeout = DefaultExtensionTimeout
	}
	client := &http.Client{Timeout: timeout, Transport: base, CheckRedirect: safeExtRedirect}
	resp, err := client.Do(req)
	if err != nil {
		red := h.redactionEngine(cfg)
		msg := err.Error()
		if red != nil {
			msg = red.Mask(msg)
		}
		return 0, nil, fmt.Errorf("oauth: %s: %s", redactedURL(endpoint), msg)
	}
	defer func() { _ = resp.Body.Close() }()
	const limit = 64 << 10
	data, rerr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if rerr != nil {
		return 0, nil, fmt.Errorf("oauth: read response: %w", rerr)
	}
	if len(data) > limit {
		return 0, nil, errors.New("oauth: response too large")
	}
	var parsed map[string]any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &parsed); err != nil {
			return 0, nil, fmt.Errorf("oauth: invalid JSON response (HTTP %d)", resp.StatusCode)
		}
	}
	return resp.StatusCode, parsed, nil
}

func (h *extHost) oauthDrop(handle string) {
	h.oauthMu.Lock()
	f := h.oauthFlows[handle]
	if f != nil {
		delete(h.oauthFlows, handle)
	}
	h.oauthMu.Unlock()
	if f == nil {
		return
	}
	if f.timer != nil {
		f.timer.Stop()
	}
	_ = f.srv.Close()
	_ = f.ln.Close()
}

func (h *extHost) oauthAuthorizeStart(ctx context.Context, extName string, perms map[string]any, opts map[string]any) (map[string]any, error) {
	provider := strings.TrimSpace(optString(opts, "provider"))
	if provider == "" || !ext.PermissionAllowsName(perms, "auth", provider) {
		return nil, errors.New("permission denied: auth provider")
	}
	clientID := strings.TrimSpace(optString(opts, "client_id"))
	clientSecret := optString(opts, "client_secret")
	if len(clientSecret) > 8192 || strings.ContainsAny(clientSecret, "\x00\r\n") {
		return nil, errors.New("invalid client_secret")
	}
	authEndpoint := strings.TrimSpace(optString(opts, "authorization_endpoint"))
	tokenEndpoint := strings.TrimSpace(optString(opts, "token_endpoint"))
	metadataURL := strings.TrimSpace(optString(opts, "metadata_url"))
	issuer := strings.TrimSpace(optString(opts, "issuer"))
	registrationEndpoint := strings.TrimSpace(optString(opts, "registration_endpoint"))
	scope := strings.TrimSpace(optString(opts, "scope"))
	if authEndpoint == "" || tokenEndpoint == "" {
		if metadataURL == "" && issuer != "" {
			metadataURL = strings.TrimRight(issuer, "/") + "/.well-known/oauth-authorization-server"
		}
		if metadataURL == "" {
			return nil, errors.New("authorization_endpoint/token_endpoint or metadata_url/issuer are required")
		}
		if _, err := h.oauthEndpoint(ctx, extName, perms, metadataURL, "metadata_url"); err != nil {
			return nil, err
		}
		status, meta, err := h.oauthJSON(ctx, http.MethodGet, metadataURL, "", nil)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK || meta == nil {
			return nil, fmt.Errorf("oauth metadata: HTTP %d", status)
		}
		authEndpoint, _ = meta["authorization_endpoint"].(string)
		tokenEndpoint, _ = meta["token_endpoint"].(string)
		if registrationEndpoint == "" {
			registrationEndpoint, _ = meta["registration_endpoint"].(string)
		}
		if strings.TrimSpace(authEndpoint) == "" || strings.TrimSpace(tokenEndpoint) == "" {
			return nil, errors.New("oauth metadata missing authorization/token endpoint")
		}
	}
	if _, err := h.oauthEndpoint(ctx, extName, perms, authEndpoint, "authorization_endpoint"); err != nil {
		return nil, err
	}
	if _, err := h.oauthEndpoint(ctx, extName, perms, tokenEndpoint, "token_endpoint"); err != nil {
		return nil, err
	}
	callbackPort := 0
	if port, present, err := optRequestInt(opts, "callback_port"); err != nil {
		return nil, fmt.Errorf("callback_port: %w", err)
	} else if present {
		if port < 0 || port > 65535 {
			return nil, errors.New("callback_port must be 0..65535")
		}
		callbackPort = port
	}
	timeoutMs := 300000
	if ms, present, err := optRequestInt(opts, "timeout_ms"); err != nil {
		return nil, fmt.Errorf("timeout_ms: %w", err)
	} else if present {
		if ms < 100 || ms > 900000 {
			return nil, errors.New("timeout_ms must be 100..900000")
		}
		timeoutMs = ms
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(callbackPort)))
	if err != nil {
		return nil, fmt.Errorf("oauth callback listen: %w", err)
	}
	redirectURI := "http://" + ln.Addr().String() + "/callback"
	if clientID == "" {
		if strings.TrimSpace(registrationEndpoint) == "" {
			_ = ln.Close()
			return nil, errors.New("client_id is required (or metadata registration_endpoint)")
		}
		if _, err := h.oauthEndpoint(ctx, extName, perms, registrationEndpoint, "registration_endpoint"); err != nil {
			_ = ln.Close()
			return nil, err
		}
		regBody, _ := json.Marshal(map[string]any{
			"client_name": "we", "redirect_uris": []string{redirectURI},
			"grant_types": []string{"authorization_code"}, "response_types": []string{"code"},
			"token_endpoint_auth_method": "none",
		})
		status, reg, err := h.oauthJSON(ctx, http.MethodPost, registrationEndpoint, "application/json", regBody)
		if err != nil {
			_ = ln.Close()
			return nil, err
		}
		if status < 200 || status >= 300 || reg == nil {
			_ = ln.Close()
			return nil, fmt.Errorf("oauth registration: HTTP %d", status)
		}
		clientID, _ = reg["client_id"].(string)
		if strings.TrimSpace(clientID) == "" {
			_ = ln.Close()
			return nil, errors.New("oauth registration missing client_id")
		}
		if clientSecret == "" {
			clientSecret, _ = reg["client_secret"].(string)
		}
	}
	verifier, challenge, err := oauthPKCE()
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	state, err := oauthRandom(16)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	handle, err := oauthRandom(16)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	authURL, err := url.Parse(authEndpoint)
	if err != nil {
		_ = ln.Close()
		return nil, errors.New("oauth: invalid authorization endpoint")
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", strings.TrimSpace(clientID))
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	if scope != "" {
		q.Set("scope", scope)
	}
	authURL.RawQuery = q.Encode()
	flow := &oauthAuthFlow{
		handle: handle, verifier: verifier, state: state, redirectURI: redirectURI,
		tokenEndpoint: strings.TrimSpace(tokenEndpoint), clientID: strings.TrimSpace(clientID),
		clientSecret: clientSecret, deadline: time.Now().Add(time.Duration(timeoutMs) * time.Millisecond),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		gotState := r.URL.Query().Get("state")
		if subtle.ConstantTimeCompare([]byte(gotState), []byte(state)) != 1 {
			http.Error(w, "state mismatch", http.StatusBadRequest)
			return
		}
		if e := strings.TrimSpace(r.URL.Query().Get("error")); e != "" {
			code := oauthCleanCode(e)
			flow.mu.Lock()
			if flow.code == "" && flow.errCode == "" {
				flow.errCode = code
			}
			flow.mu.Unlock()
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			// #nosec G705 -- text/plain OAuth callback; code is restricted to printable ASCII by oauthCleanCode
			if _, werr := io.WriteString(w, "we: OAuth failed: "+code+"\n"); werr != nil {
				return
			}
			return
		}
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		if code == "" || len(code) > 4096 || strings.ContainsAny(code, "\r\n\x00") {
			http.Error(w, "missing code", http.StatusBadRequest)
			return
		}
		flow.mu.Lock()
		if flow.code == "" && flow.errCode == "" {
			flow.code = code
		}
		flow.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, werr := io.WriteString(w, "we: OAuth complete. You can close this window.\n"); werr != nil {
			return
		}
	})
	flow.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 32 << 10}
	flow.ln = ln
	h.oauthMu.Lock()
	if h.oauthFlows == nil {
		h.oauthFlows = map[string]*oauthAuthFlow{}
	}
	h.oauthFlows[handle] = flow
	h.oauthMu.Unlock()
	go func() { _ = flow.srv.Serve(ln) }()
	flow.timer = time.AfterFunc(time.Duration(timeoutMs)*time.Millisecond, func() { h.oauthDrop(handle) })
	opened := false
	opener := h.openURL
	if opener == nil {
		opener = openBrowserURL
	}
	if err := opener(authURL.String()); err == nil {
		opened = true
	}
	return map[string]any{
		"handle": handle, "url": authURL.String(), "redirect_uri": redirectURI,
		"opened": opened, "expires_in": float64((timeoutMs + 999) / 1000),
	}, nil
}

func (h *extHost) oauthAuthorizePoll(ctx context.Context, extName string, perms map[string]any, handle string) (map[string]any, error) {
	h.oauthMu.Lock()
	flow := h.oauthFlows[handle]
	h.oauthMu.Unlock()
	if flow == nil {
		return nil, errors.New("unknown or expired flow")
	}
	if time.Now().After(flow.deadline) {
		h.oauthDrop(handle)
		return nil, errors.New("flow expired")
	}
	flow.mu.Lock()
	code, errCode := flow.code, flow.errCode
	flow.mu.Unlock()
	if errCode != "" {
		h.oauthDrop(handle)
		return map[string]any{"error": errCode}, nil
	}
	if code == "" {
		return map[string]any{"pending": true}, nil
	}
	h.oauthDrop(handle)
	form := map[string]string{
		"grant_type": "authorization_code", "code": code,
		"redirect_uri": flow.redirectURI, "client_id": flow.clientID, "code_verifier": flow.verifier,
	}
	if flow.clientSecret != "" {
		form["client_secret"] = flow.clientSecret
	}
	return h.oauthPostForm(ctx, extName, perms, flow.tokenEndpoint, form)
}

func (h *extHost) oauthAuthorizeCancel(handle string) error {
	h.oauthMu.Lock()
	_, exists := h.oauthFlows[handle]
	h.oauthMu.Unlock()
	if !exists {
		return errors.New("unknown or expired flow")
	}
	h.oauthDrop(handle)
	return nil
}

// EOF: "ext_oauth_flow.go"
