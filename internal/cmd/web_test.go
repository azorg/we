// File: "web_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func TestRunWebToolsOffByDefaultAndExplicitEnable(t *testing.T) {
	var toolSets [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		var names []string
		for _, tl := range req.Tools {
			names = append(names, tl.Name)
		}
		toolSets = append(toolSets, names)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	run := func(extra ...string) {
		t.Helper()
		args := append([]string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session"}, extra...)
		args = append(args, "hi")
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 0 || strings.TrimSpace(out) != "ok" {
			t.Fatalf("run %v: code=%d out=%q err=%q", extra, code, out, errOut)
		}
	}
	run()
	run("--tools", "+web_search,+web_fetch")
	if len(toolSets) != 2 {
		t.Fatalf("requests = %d", len(toolSets))
	}
	hasWeb := func(names []string) (bool, bool) {
		var search, fetch bool
		for _, n := range names {
			if n == "web_search" {
				search = true
			}
			if n == "web_fetch" {
				fetch = true
			}
		}
		return search, fetch
	}
	if s, f := hasWeb(toolSets[0]); s || f {
		t.Errorf("default tool set exposed web tools: %v", toolSets[0])
	}
	if s, f := hasWeb(toolSets[1]); !s || !f {
		t.Errorf("--tools +web_search,+web_fetch missing web tools: %v", toolSets[1])
	}
}

func TestRunRestoresSessionWebToolsState(t *testing.T) {
	sessionDir := t.TempDir()
	store := session.NewFileStore(sessionDir)
	sess := &session.Session{Header: session.Header{ID: "web-sess", Cwd: t.TempDir(), Model: "m1"}}
	if err := sess.SetWebToolsEnabled(true); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatal(err)
	}
	var names []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		names = names[:0]
		for _, tl := range req.Tools {
			names = append(names, tl.Name)
		}
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	args := []string{
		"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages",
		"--model", "m1", "--session-dir", sessionDir, "--session", "web-sess", "hi",
	}
	code, out, errOut := runMainWithIO(t, "", args...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("run resumed web session: code=%d out=%q err=%q", code, out, errOut)
	}
	foundSearch, foundFetch := false, false
	for _, n := range names {
		if n == "web_search" {
			foundSearch = true
		}
		if n == "web_fetch" {
			foundFetch = true
		}
	}
	if !foundSearch || !foundFetch {
		t.Errorf("resumed session did not restore web tools: %v", names)
	}
	loaded, err := store.Load(context.Background(), "web-sess")
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.WebToolsEnabled() {
		t.Errorf("saved session lost web-tools-state after run")
	}
}

func TestRunWebSearchToolExecution(t *testing.T) {
	searchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"title":"Go Docs","url":"https://go.dev/doc/","content":"official docs"}]}`))
	}))
	defer searchSrv.Close()
	t.Setenv("WE_WEB_SEARXNG_URL", searchSrv.URL)
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	var secondReq llm.Request
	calls := 0
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"tool_use","id":"tu1","name":"web_search","input":{"query":"golang docs"}}]}`))
			return
		}
		secondReq = req
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"final answer"}]}`))
	}))
	defer llmSrv.Close()
	args := []string{
		"run", "--api-key", "k", "--base-url", llmSrv.URL, "--provider", "anthropic-messages",
		"--model", "m1", "--no-session", "--full-access", "--tools", "+web_search",
		"find golang docs",
	}
	code, out, errOut := runMainWithIO(t, "", args...)
	if code != 0 || strings.TrimSpace(out) != "final answer" {
		t.Fatalf("web search run: code=%d out=%q err=%q", code, out, errOut)
	}
	rawMessages, _ := json.Marshal(secondReq.Messages)
	joined := string(rawMessages)
	if !strings.Contains(joined, "Search (searxng) for: golang docs") || !strings.Contains(joined, "Go Docs") {
		t.Fatalf("second provider request missing web_search tool result: %s", joined)
	}
	// Public URLs are operational context and remain readable under the
	// safe redaction policy (REQ-SEC-044); secrets/PII are still candidates.
	if !strings.Contains(joined, "https://go.dev/doc/") {
		t.Errorf("public URL should remain readable in tool result: %s", joined)
	}
}

// EOF: "web_test.go"
