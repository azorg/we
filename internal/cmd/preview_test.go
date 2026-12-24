// File: "preview_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPreviewRequestNoSendAndMasked(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_SESSION_DIR", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Chdir(ws)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	if err := os.WriteFile(filepath.Join(ws, "note.txt"), []byte("file mail bob@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Preview works without an API key and never contacts the provider.
	code, out, errOut := runMainWithIO(t, "", "run", "--preview-request", "--no-mcp",
		"--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "check @note.txt for alice@example.com")
	if code != 0 {
		t.Fatalf("preview run: code=%d out=%q err=%q", code, out, errOut)
	}
	if calls != 0 {
		t.Fatalf("preview contacted provider %d times", calls)
	}
	if strings.Contains(out, "alice@example.com") || strings.Contains(out, "bob@example.com") {
		t.Errorf("preview leaked raw emails:\n%s", out)
	}
	for _, want := range []string{"__WE_", "check", "file mail", "tools"} {
		if !strings.Contains(out, want) {
			t.Errorf("preview missing %q:\n%s", want, out)
		}
	}
	var req map[string]any
	if err := json.Unmarshal([]byte(out), &req); err != nil {
		t.Fatalf("preview output is not JSON: %v\n%s", err, out)
	}
	if req["model"] != "m1" || req["system"] == nil || req["messages"] == nil || req["tools"] == nil {
		t.Errorf("preview request fields = %+v", req)
	}
	system, _ := req["system"].(string)
	for _, want := range []string{"\n# Tools\n", "\n# Model\nYou are powered by the model", "\n# Environment\n", "\nPlatform: ", "\nDate: "} {
		if !strings.Contains(system, want) {
			t.Errorf("preview system prompt missing %q:\n%s", want, system)
		}
	}
}

func TestTUIPreviewRequestCommand(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_SESSION_DIR", "")
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Chdir(ws)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	code, out, errOut := runMainWithIO(t, "/preview-request check alice@example.com\n/quit\n",
		"tui", "--no-session", "--no-mcp", "--model", "anthropic-messages/m1")
	if code != 0 {
		t.Fatalf("tui preview: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, "alice@example.com") || !strings.Contains(out, "__WE_") {
		t.Errorf("tui preview did not mask/display request:\n%s", out)
	}
	if !strings.Contains(out, "\"system\"") || !strings.Contains(out, "\"messages\"") {
		t.Errorf("tui preview missing request JSON:\n%s", out)
	}
}

// EOF: "preview_test.go"
