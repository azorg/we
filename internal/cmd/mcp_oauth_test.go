// File: "mcp_oauth_test.go"

package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func Test_Main_MCPOAuthLoginProbeLogout(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	var mcpAuth string
	var srv *httptest.Server
	var tokenFormChecked bool
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/meta":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"authorization_endpoint": srv.URL + "/authorize",
				"token_endpoint":         srv.URL + "/token",
				"registration_endpoint":  srv.URL + "/register",
			})
		case "/register":
			_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "cid", "client_secret": "csecret"})
		case "/authorize":
			redirect := r.URL.Query().Get("redirect_uri")
			state := r.URL.Query().Get("state")
			http.Redirect(w, r, redirect+"?code=code1&state="+state, http.StatusFound)
		case "/token":
			_ = r.ParseForm()
			tokenFormChecked = r.Form.Get("code") == "code1" && r.Form.Get("client_id") == "cid"
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "mcp-tok", "token_type": "Bearer"})
		case "/mcp":
			mcpAuth = r.Header.Get("Authorization")
			body, _ := io.ReadAll(r.Body)
			var req struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			_ = json.Unmarshal(body, &req)
			if len(req.ID) == 0 || string(req.ID) == "null" {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			var result any
			switch req.Method {
			case "initialize":
				result = map[string]any{"protocolVersion": "2024-11-05", "serverInfo": map[string]any{"name": "oauthmock", "version": "1"}}
			case "tools/list":
				result = map[string]any{"tools": []map[string]any{{"name": "echo", "description": "echo"}}}
			default:
				result = map[string]any{}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(req.ID), "result": result})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	script := filepath.Join(t.TempDir(), "browser.sh")
	py := `#!/bin/sh
exec python3 -c 'import sys,urllib.request; urllib.request.urlopen(sys.argv[1]).read()' "$1"
`
	if err := os.WriteFile(script, []byte(py), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BROWSER", script)
	code, out, errOut := runMainWithIO(t, "", "config", "mcp", "add", "remote", "--url", srv.URL+"/mcp", "--oauth-auth-server-metadata-url", srv.URL+"/meta")
	if code != 0 {
		t.Fatalf("mcp add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "login", "remote", "--project", ws, "--timeout", "5")
	if code != 0 || !strings.Contains(out, "stored OAuth token") || strings.Contains(out, "mcp-tok") || strings.Contains(errOut, "mcp-tok") {
		t.Fatalf("mcp login: code=%d out=%q err=%q", code, out, errOut)
	}
	if !tokenFormChecked {
		t.Errorf("PKCE token form not checked")
	}
	if tok, ok, err := config.LoadOAuthToken(agent, "mcp:remote"); err != nil || !ok || tok != "mcp-tok" {
		t.Fatalf("stored token = %q ok=%v err=%v", tok, ok, err)
	}
	if info, err := os.Stat(config.AuthPath(agent)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("auth permissions: %v %v", info, err)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "probe", "remote", "--project", ws, "--json")
	if code != 0 || !strings.Contains(out, `"serverName": "oauthmock"`) || mcpAuth != "Bearer mcp-tok" {
		t.Fatalf("probe with oauth token: code=%d out=%q err=%q auth=%q", code, out, errOut, mcpAuth)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "mcp", "logout", "remote")
	if code != 0 || !strings.Contains(out, "removed stored OAuth") {
		t.Fatalf("logout: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, ok, _ := config.LoadOAuthToken(agent, "mcp:remote"); ok {
		t.Errorf("token still stored after logout")
	}
}
