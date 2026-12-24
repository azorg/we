// File: "oauth.go"

package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// writeCallbackQuiet writes the browser-facing OAuth callback response and
// drops the error: the browser may already have disconnected, and the callback
// result still completes the login flow.
func writeCallbackQuiet(w http.ResponseWriter, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		return
	}
}

// OAuthLoginOptions controls the browser flow.
type OAuthLoginOptions struct {
	OpenURL func(string) error
	Timeout time.Duration
}

type oauthMetadata struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RegistrationEndpoint  string `json:"registration_endpoint"`
}

func metadataURL(server Server) (string, error) {
	if server.OAuth != nil && strings.TrimSpace(server.OAuth.AuthServerMetadataURL) != "" {
		return strings.TrimSpace(server.OAuth.AuthServerMetadataURL), nil
	}
	u, err := url.Parse(server.URL)
	if err != nil {
		return "", err
	}
	return u.Scheme + "://" + u.Host + "/.well-known/oauth-authorization-server", nil
}

func pkcePair() (verifier, challenge string, err error) {
	b := make([]byte, oauthVerifierBytes)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

// LoginOAuth runs an authorization-code + PKCE browser flow with a local
// callback server and returns the issued access token (D-35).
func LoginOAuth(ctx context.Context, server Server, opts OAuthLoginOptions) (OAuthToken, error) {
	if server.OAuth == nil {
		return OAuthToken{}, errors.New("mcp: oauth is not configured for this server")
	}
	if strings.TrimSpace(server.URL) == "" {
		return OAuthToken{}, errors.New("mcp: oauth requires an HTTP url")
	}
	clientID := strings.TrimSpace(server.OAuth.ClientID)
	clientSecret := strings.TrimSpace(server.OAuth.ClientSecret)
	if strings.HasPrefix(clientSecret, "$") {
		clientSecret = strings.TrimSpace(os.Getenv(strings.TrimPrefix(clientSecret, "$")))
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultOAuthTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	murl, err := metadataURL(server)
	if err != nil {
		return OAuthToken{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, murl, nil)
	if err != nil {
		return OAuthToken{}, err
	}
	resp, err := (&http.Client{Timeout: DefaultTimeout}).Do(req)
	if err != nil {
		return OAuthToken{}, fmt.Errorf("mcp: oauth metadata: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return OAuthToken{}, fmt.Errorf("mcp: oauth metadata HTTP %d", resp.StatusCode)
	}
	var meta oauthMetadata
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxOAuthBodyBytes)).Decode(&meta); err != nil {
		return OAuthToken{}, fmt.Errorf("mcp: decode oauth metadata: %w", err)
	}
	if meta.AuthorizationEndpoint == "" || meta.TokenEndpoint == "" {
		return OAuthToken{}, errors.New("mcp: oauth metadata missing authorization/token endpoint")
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", server.OAuth.CallbackPort))
	if err != nil {
		return OAuthToken{}, fmt.Errorf("mcp: oauth callback listen: %w", err)
	}
	defer func() { _ = ln.Close() }()
	redirectURI := "http://" + ln.Addr().String() + "/callback"
	if clientID == "" {
		if strings.TrimSpace(meta.RegistrationEndpoint) == "" {
			return OAuthToken{}, errors.New("mcp: oauth client-id is required (or configure dynamic registration)")
		}
		regBody := map[string]any{
			"client_name":                "we",
			"redirect_uris":              []string{redirectURI},
			"grant_types":                []string{"authorization_code"},
			"response_types":             []string{"code"},
			"token_endpoint_auth_method": "none",
		}
		data, _ := json.Marshal(regBody)
		rreq, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.RegistrationEndpoint, strings.NewReader(string(data)))
		if err != nil {
			return OAuthToken{}, err
		}
		rreq.Header.Set("Content-Type", "application/json")
		rresp, err := (&http.Client{Timeout: DefaultTimeout}).Do(rreq)
		if err != nil {
			return OAuthToken{}, fmt.Errorf("mcp: oauth client registration: %w", err)
		}
		defer func() { _ = rresp.Body.Close() }()
		if rresp.StatusCode < httpStatusMin || rresp.StatusCode >= httpStatusMax {
			drainBody(rresp.Body)
			return OAuthToken{}, fmt.Errorf("mcp: oauth client registration HTTP %d", rresp.StatusCode)
		}
		var reg struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		}
		if err := json.NewDecoder(io.LimitReader(rresp.Body, maxOAuthBodyBytes)).Decode(&reg); err != nil || strings.TrimSpace(reg.ClientID) == "" {
			return OAuthToken{}, errors.New("mcp: oauth client registration missing client_id")
		}
		clientID = reg.ClientID
		if clientSecret == "" {
			clientSecret = reg.ClientSecret
		}
	}
	verifier, challenge, err := pkcePair()
	if err != nil {
		return OAuthToken{}, err
	}
	stateBytes := make([]byte, oauthStateBytes)
	if _, err := rand.Read(stateBytes); err != nil {
		return OAuthToken{}, err
	}
	state := hex.EncodeToString(stateBytes)
	type cbResult struct {
		code string
		err  error
	}
	cbCh := make(chan cbResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			http.Error(w, "state mismatch", http.StatusBadRequest)
			select {
			case cbCh <- cbResult{err: errors.New("mcp: oauth state mismatch")}:
			default:
			}
			return
		}
		if e := r.URL.Query().Get("error"); e != "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			writeCallbackQuiet(w, fmt.Sprintf("Authorization failed: %s\n", html.EscapeString(e)))
			select {
			case cbCh <- cbResult{err: fmt.Errorf("mcp: oauth authorization error: %s", e)}:
			default:
			}
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "missing code", http.StatusBadRequest)
			select {
			case cbCh <- cbResult{err: errors.New("mcp: oauth callback missing code")}:
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		writeCallbackQuiet(w, "we: OAuth complete. You can close this window.\n")
		select {
		case cbCh <- cbResult{code: code}:
		default:
		}
	})
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = srv.Shutdown(shutdownCtx)
		cancel()
	}()
	authURL, err := url.Parse(meta.AuthorizationEndpoint)
	if err != nil {
		return OAuthToken{}, err
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	if strings.TrimSpace(server.OAuth.Scope) != "" {
		q.Set("scope", strings.TrimSpace(server.OAuth.Scope))
	}
	authURL.RawQuery = q.Encode()
	if opts.OpenURL == nil {
		return OAuthToken{}, errors.New("mcp: oauth browser opener is unavailable")
	}
	if err := opts.OpenURL(authURL.String()); err != nil {
		return OAuthToken{}, fmt.Errorf("mcp: open browser: %w", err)
	}
	var cb cbResult
	select {
	case <-ctx.Done():
		return OAuthToken{}, fmt.Errorf("mcp: oauth login timed out: %w", ctx.Err())
	case cb = <-cbCh:
	}
	if cb.err != nil {
		return OAuthToken{}, cb.err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", cb.code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	form.Set("code_verifier", verifier)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	treq, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthToken{}, err
	}
	treq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	presp, err := (&http.Client{Timeout: DefaultTimeout}).Do(treq)
	if err != nil {
		return OAuthToken{}, fmt.Errorf("mcp: oauth token: %w", err)
	}
	defer func() { _ = presp.Body.Close() }()
	if presp.StatusCode != http.StatusOK {
		drainBody(presp.Body)
		return OAuthToken{}, fmt.Errorf("mcp: oauth token HTTP %d", presp.StatusCode)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		Scope       string `json:"scope"`
	}
	if err := json.NewDecoder(io.LimitReader(presp.Body, maxOAuthBodyBytes)).Decode(&tok); err != nil {
		return OAuthToken{}, fmt.Errorf("mcp: decode oauth token: %w", err)
	}
	if strings.TrimSpace(tok.AccessToken) == "" {
		return OAuthToken{}, errors.New("mcp: oauth token response missing access_token")
	}
	return OAuthToken{AccessToken: tok.AccessToken, TokenType: tok.TokenType, Scope: tok.Scope}, nil
}

// EOF: "oauth.go"
