// File: "cli_flags_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/mcp"
)

func Test_Main_RunSessionSelectionFlags(t *testing.T) {
	agentDir := t.TempDir()
	sessionDir := filepath.Join(agentDir, "sessions")
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Chdir(ws)

	var requests []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		requests = append(requests, len(req.Messages))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()

	common := []string{"run", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--session-dir", sessionDir}
	code, out, errOut := runMain(t, append(append([]string{}, common...), "--session-id", "sess-one", "--name", "first name", "hello")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("first run: code=%d out=%q err=%q", code, out, errOut)
	}
	store := session.NewFileStore(sessionDir)
	sess, err := store.Load(context.Background(), "sess-one")
	if err != nil {
		t.Fatalf("load sess-one: %v", err)
	}
	if sess.Header.Name != "first name" || len(sess.Messages) < 2 {
		t.Fatalf("sess-one header=%+v messages=%d", sess.Header, len(sess.Messages))
	}

	out, errOut = "", ""
	code, out, errOut = runMain(t, append(append([]string{}, common...), "--session", "sess-one", "--name", "renamed", "again")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("session run: code=%d out=%q err=%q", code, out, errOut)
	}
	sess, err = store.Load(context.Background(), "sess-one")
	if err != nil {
		t.Fatalf("reload sess-one: %v", err)
	}
	if sess.Header.Name != "renamed" || len(sess.Messages) < 4 {
		t.Fatalf("resumed sess-one name=%q messages=%d", sess.Header.Name, len(sess.Messages))
	}
	if len(requests) < 2 || requests[1] < 3 {
		t.Fatalf("second request history sizes = %v, want resumed messages", requests)
	}

	code, out, errOut = runMain(t, append(append([]string{}, common...), "--fork", "sess-one", "--name", "forked", "third")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("fork run: code=%d out=%q err=%q", code, out, errOut)
	}
	infos, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	var forkID string
	for _, in := range infos {
		if in.Name == "forked" {
			forkID = in.ID
		}
	}
	if forkID == "" || forkID == "sess-one" {
		t.Fatalf("forked session not found in %+v", infos)
	}
	fork, err := store.Load(context.Background(), forkID)
	if err != nil {
		t.Fatalf("load fork: %v", err)
	}
	if fork.Header.Cwd != ws || len(fork.Messages) < 6 {
		t.Fatalf("fork header=%+v messages=%d", fork.Header, len(fork.Messages))
	}

	code, out, errOut = runMain(t, append(append([]string{}, common...), "--resume", "fourth")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("resume run: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_SessionFlagConflicts(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	cases := [][]string{
		{"run", "--fork", "s1", "--session", "s2", "hi"},
		{"run", "--fork", "s1", "--continue", "hi"},
		{"run", "--fork", "s1", "--resume", "hi"},
		{"run", "--fork", "s1", "--no-session", "hi"},
		{"run", "--session-id", "s1", "--session", "s2", "hi"},
		{"run", "--session-id", "s1", "--continue", "hi"},
		{"run", "--session-id", "s1", "--resume", "hi"},
		{"run", "--session", "s1", "--continue", "hi"},
		{"run", "--continue", "--resume", "hi"},
		{"tui", "--fork", "s1", "--session", "s2"},
		{"tui", "--continue", "--resume"},
	}
	for _, args := range cases {
		code, out, errOut := runMain(t, args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "cannot be combined") {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

func Test_Main_ModelsPatternsListAndTuiModeGlobal(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "config", "models", "provider", "add", "p1", "--api", "ollama"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("add p1: %d %q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "config", "models", "model", "add", "p1", "m1", "--tools"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("add p1/m1: %d %q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "config", "models", "model", "add", "p1", "m2", "--tools"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("add p1/m2: %d %q", code, errOut.String())
	}

	code, outText, errText := runMain(t, "run", "--list-models", "--models", "p1/m1")
	if code != 0 || !strings.Contains(outText, "p1/m1") || strings.Contains(outText, "p1/m2") {
		t.Fatalf("--models list: code=%d out=%q err=%q", code, outText, errText)
	}

	code, _, errText = runMain(t, "--tui-mode", "bogus", "help")
	if code != 2 || !strings.Contains(errText, "invalid --tui-mode") {
		t.Fatalf("bad global --tui-mode: code=%d err=%q", code, errText)
	}
	code, _, errText = runMain(t, "--tui-mode")
	if code != 2 || !strings.Contains(errText, "requires fullscreen or regular") {
		t.Fatalf("missing global --tui-mode: code=%d err=%q", code, errText)
	}
	code, outText, errText = runMain(t, "--tui-mode=regular", "help")
	if code != 0 || !strings.Contains(outText, "Usage:") || errText != "" {
		t.Fatalf("global --tui-mode + help: code=%d out=%q err=%q", code, outText, errText)
	}
	code, _, errText = runMain(t, "run", "--tui-mode", "bogus", "hi")
	if code != 2 || !strings.Contains(errText, "invalid --tui-mode") {
		t.Fatalf("run --tui-mode: code=%d err=%q", code, errText)
	}
}

func Test_Main_ExplicitExtensionAndResourceFlags(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Chdir(ws)

	extraRoot := filepath.Join(t.TempDir(), "ext")
	writeLuaToolExt(t, extraRoot, "explicitlua", "explicit_echo")

	var tools []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		tools = tools[:0]
		for _, tool := range req.Tools {
			tools = append(tools, tool.Name)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	hasTool := func(name string) bool {
		for _, n := range tools {
			if n == name {
				return true
			}
		}
		return false
	}

	code, out, errOut := runMain(t, "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session",
		"--no-extensions", "-e", filepath.Join(extraRoot, "explicitlua"), "hi")
	if code != 0 || strings.TrimSpace(out) != "ok" || !hasTool("explicit_echo") {
		t.Fatalf("explicit extension run: code=%d out=%q err=%q tools=%v", code, out, errOut, tools)
	}
	_, _, _ = runMain(t, "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session",
		"--no-extensions", "hi")
	if hasTool("explicit_echo") {
		t.Fatalf("--no-extensions discovery failed: tools=%v", tools)
	}
	code, out, errOut = runMain(t, "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session",
		"-e", filepath.Join(t.TempDir(), "missing"), "hi")
	if code != 1 || out != "" || !strings.Contains(errOut, "extension path") {
		t.Fatalf("missing explicit extension: code=%d out=%q err=%q", code, out, errOut)
	}

	// --use-theme validation and TUI resource flags.
	code, _, errOut = runMain(t, "tui", "--use-theme", "no-such-theme")
	if code != 2 || !strings.Contains(errOut, "unknown --use-theme") {
		t.Fatalf("bad --use-theme: code=%d err=%q", code, errOut)
	}
	themeFile := filepath.Join(t.TempDir(), "mytheme.yaml")
	if err := os.WriteFile(themeFile, []byte("header: \"#010203\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skillFile := filepath.Join(t.TempDir(), "skill.md")
	if err := os.WriteFile(skillFile, []byte("---\nname: cli-skill\ndescription: cli skill\n---\nSkill body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	promptFile := filepath.Join(t.TempDir(), "prompt.md")
	if err := os.WriteFile(promptFile, []byte("---\nname: cli-prompt\n---\nPrompt body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "/debug\n/help\n/quit\n", "tui", "--no-session",
		"--no-skills", "--skill", skillFile, "--prompt-template", promptFile,
		"--no-prompt-templates", "--theme", themeFile, "--use-theme", "mytheme", "--no-themes")
	if code != 0 {
		t.Fatalf("tui resource flags: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, want := range []string{"theme: mytheme", "/skill:cli-skill", "/cli-prompt"} {
		if !strings.Contains(out, want) {
			t.Errorf("tui resource output missing %q:\n%s", want, out)
		}
	}
}

func TestResolveSessionDirPrecedence(t *testing.T) {
	t.Setenv("WE_SESSION_DIR", "/env/sess")
	cfg := config.Default()
	cfg.SessionDir = "/cfg/sess"
	if got := resolveSessionDir("/flag/sess", cfg); got != "/flag/sess" {
		t.Errorf("flag precedence = %q", got)
	}
	if got := resolveSessionDir("", cfg); got != "/env/sess" {
		t.Errorf("env precedence = %q", got)
	}
	t.Setenv("WE_SESSION_DIR", "")
	if got := resolveSessionDir("", cfg); got != "/cfg/sess" {
		t.Errorf("config precedence = %q", got)
	}
	cfg.SessionDir = ""
	if got := resolveSessionDir("", cfg); got != session.DefaultDir() {
		t.Errorf("default precedence = %q, want %q", got, session.DefaultDir())
	}
}

func TestMCPResourceSummaryScopes(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	disabled := false
	if err := mcp.Save(mcp.GlobalPath(agentDir), mcp.Config{Servers: map[string]mcp.Server{
		"remote":     {URL: "http://127.0.0.1:1"},
		"disabled":   {URL: "http://127.0.0.1:2", Enabled: &disabled},
		"overridden": {URL: "http://127.0.0.1:3"},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, ".we"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := mcp.Save(mcp.ProjectPath(ws), mcp.Config{Servers: map[string]mcp.Server{
		"overridden": {URL: "http://127.0.0.1:4"},
		"project":    {Command: "true"},
	}}); err != nil {
		t.Fatal(err)
	}
	got := mcpResourceSummary(ws, true)
	want := []string{"project mcp:overridden", "project mcp:project", "user mcp:remote"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("mcpResourceSummary = %v, want %v", got, want)
	}
	untrusted := mcpResourceSummary(ws, false)
	if strings.Join(untrusted, ",") != "user mcp:overridden,user mcp:remote" {
		t.Fatalf("untrusted mcpResourceSummary = %v", untrusted)
	}
}

func Test_Main_SkillLintAndEnableCommandsConfig(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	validDir := filepath.Join(t.TempDir(), "review")
	if err := os.MkdirAll(validDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(validDir, "SKILL.md"), []byte("---\nname: review\ndescription: code review\n---\n\nReview the code.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMain(t, "ext", "lint", validDir)
	if code != 0 || !strings.Contains(out, "skill ok: review") {
		t.Fatalf("ext lint valid skill: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "ext", "lint", validDir, "--json")
	if code != 0 || !strings.Contains(out, `"kind": "skill"`) || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("ext lint valid skill json: code=%d out=%q err=%q", code, out, errOut)
	}
	badDir := filepath.Join(t.TempDir(), "bad")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "SKILL.md"), []byte("---\nname: bad\n---\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMain(t, "ext", "lint", badDir)
	if code != 1 || !strings.Contains(errOut, "description: description is required") {
		t.Fatalf("ext lint bad skill: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "ext", "lint", badDir, "--json")
	if code != 1 || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, `"field": "description"`) {
		t.Fatalf("ext lint bad skill json: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runMain(t, "config", "set", "config:enable-skill-commands", "false")
	if code != 0 || !strings.Contains(out, "config:enable-skill-commands: false") {
		t.Fatalf("config set enable-skill-commands: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "config", "get", "config:enable-skill-commands")
	if code != 0 || strings.TrimSpace(out) != "false" {
		t.Fatalf("config get enable-skill-commands: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "config", "unset", "config:enable-skill-commands")
	if code != 0 || !strings.Contains(out, "reset: config:enable-skill-commands") {
		t.Fatalf("config unset enable-skill-commands: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "config", "get", "config:enable-skill-commands")
	if code != 0 || strings.TrimSpace(out) != "true" {
		t.Fatalf("config get default: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_OfflineAndVerboseFlags(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_OFFLINE", "")
	t.Setenv("WE_VERBOSE", "")
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Chdir(ws)

	mcpCalls := 0
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mcpCalls++
		w.WriteHeader(http.StatusNotImplemented)
	}))
	defer mcpSrv.Close()
	cfg := mcp.Config{Servers: map[string]mcp.Server{
		"remote": {URL: mcpSrv.URL, Exposure: "direct"},
	}}
	if err := mcp.Save(mcp.GlobalPath(agentDir), cfg); err != nil {
		t.Fatal(err)
	}
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer llmSrv.Close()

	code, out, errOut := runMain(t, "--offline", "run", "--api-key", "k", "--base-url", llmSrv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hi")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("offline run: code=%d out=%q err=%q", code, out, errOut)
	}
	if mcpCalls != 0 {
		t.Fatalf("offline mode contacted MCP HTTP server %d times", mcpCalls)
	}
	if !strings.Contains(errOut, "offline mode") {
		t.Errorf("offline run missing MCP skip warning: %q", errOut)
	}
	_ = os.Unsetenv("WE_OFFLINE")

	code, out, errOut = runMain(t, "run", "--verbose", "--no-mcp", "--api-key", "k", "--base-url", llmSrv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hi")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("verbose run: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "verbose: model=") || !strings.Contains(errOut, "m1") || !strings.Contains(errOut, "tools=") {
		t.Errorf("verbose startup diagnostic missing: %q", errOut)
	}
	if strings.Contains(out, "verbose:") {
		t.Errorf("verbose diagnostic polluted stdout: %q", out)
	}

	// doctor --probe-api honors offline mode without network access.
	t.Setenv("WE_PROVIDER", "anthropic-messages")
	t.Setenv("WE_MODEL", "m1")
	t.Setenv("WE_BASE_URL", llmSrv.URL)
	code, out, errOut = runMain(t, "--offline", "doctor", "--json", "--probe-api")
	if code != 0 {
		t.Fatalf("doctor offline: code=%d err=%q", code, errOut)
	}
	if !strings.Contains(out, "offline (skipped)") {
		t.Errorf("doctor offline probe not skipped: %s", out)
	}
}

// EOF: "cli_flags_test.go"
