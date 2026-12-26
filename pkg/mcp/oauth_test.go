// File: "oauth_test.go"

package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestLoginOAuthDynamicClientAndPKCE(t *testing.T) {
	var mu sync.Mutex
	var challenge string
	var registered bool
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/meta":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"authorization_endpoint": srv.URL + "/authorize",
				"token_endpoint":         srv.URL + "/token",
				"registration_endpoint":  srv.URL + "/register",
			})
		case "/register":
			registered = true
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "dyn-client", "client_secret": "dyn-secret"})
		case "/authorize":
			mu.Lock()
			challenge = r.URL.Query().Get("code_challenge")
			mu.Unlock()
			if r.URL.Query().Get("client_id") != "dyn-client" || r.URL.Query().Get("code_challenge_method") != "S256" {
				t.Errorf("bad authorize params: %s", r.URL.RawQuery)
			}
			redirect := r.URL.Query().Get("redirect_uri")
			state := r.URL.Query().Get("state")
			http.Redirect(w, r, redirect+"?code=code123&state="+url.QueryEscape(state), http.StatusFound)
		case "/token":
			_ = r.ParseForm()
			if r.Form.Get("client_id") != "dyn-client" || r.Form.Get("client_secret") != "dyn-secret" || r.Form.Get("code") != "code123" {
				t.Errorf("bad token form: %v", r.Form)
			}
			mustChallenge := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			got := base64.RawURLEncoding.EncodeToString(mustChallenge[:])
			mu.Lock()
			want := challenge
			mu.Unlock()
			if got != want {
				t.Errorf("PKCE challenge mismatch: got %q want %q", got, want)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok-123", "token_type": "Bearer", "scope": "read"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tok, err := LoginOAuth(context.Background(), Server{
		URL:   srv.URL + "/mcp",
		OAuth: &OAuthConfig{AuthServerMetadataURL: srv.URL + "/meta"},
	}, OAuthLoginOptions{
		Timeout: 5e9,
		OpenURL: func(authURL string) error {
			_, err := http.Get(authURL)
			return err
		},
	})
	if err != nil || tok.AccessToken != "tok-123" || !strings.HasPrefix(tok.TokenType, "Bearer") {
		t.Fatalf("LoginOAuth = %+v err=%v", tok, err)
	}
	if !registered {
		t.Errorf("dynamic client registration not used")
	}
}

func TestHTTPClientBearerTokenHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"protocolVersion": "2024-11-05"}})
	}))
	defer srv.Close()
	c, err := StartHTTP(Server{URL: srv.URL, AccessToken: "tok-123"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.Initialize(context.Background()); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if gotAuth != "Bearer tok-123" {
		t.Errorf("Authorization = %q", gotAuth)
	}
}

// EOF: "oauth_test.go"
