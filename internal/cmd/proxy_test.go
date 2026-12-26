// File: "proxy_test.go"

package cmd

import (
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func newMockProxy(t *testing.T, body string) (addr string, headers *[]string, paths *[]string, mu *sync.Mutex) {
	t.Helper()
	var h []string
	var p []string
	m := &sync.Mutex{}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.Lock()
		h = append(h, r.Header.Get("Proxy-Authorization"))
		p = append(p, r.URL.String())
		m.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String(), &h, &p, m
}

func TestConfigProxyCLIGetSetUnsetAndValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	const pass = "CLIProxySecret-123"
	proxyURL := "http://user:" + pass + "@proxy.example:3128"
	if code, out, errOut := runMainWithIO(t, "", "config", "http-proxy", proxyURL); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("set global proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	// Bare key compatibility for the global proxy key.
	if code, out, errOut := runMainWithIO(t, "", "config", "http-proxy"); code != 0 || strings.TrimSpace(out) != "http://proxy.example:3128" || strings.Contains(out, pass) {
		t.Fatalf("get bare http-proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "config", "http-proxy"); code != 0 || strings.TrimSpace(out) != "http://proxy.example:3128" || strings.Contains(out, pass) {
		t.Fatalf("get global proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "config", "show", "config:http-proxy"); code != 0 || strings.Contains(out, pass) || strings.TrimSpace(out) != "http://proxy.example:3128" {
		t.Fatalf("show global proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil || cfg.HTTPProxy != proxyURL {
		t.Fatalf("stored global proxy = %q err=%v", cfg.HTTPProxy, err)
	}
	// Invalid value fails closed without password and does not change the file.
	before, _ := os.ReadFile(filepath.Join(dir, "config.yaml"))
	bad := "https://user:" + pass + "@proxy.example"
	if code, out, errOut := runMainWithIO(t, "", "config", "http-proxy", bad); code == 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("invalid global proxy accepted/leaked: code=%d out=%q err=%q", code, out, errOut)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if string(before) != string(after) {
		t.Errorf("invalid proxy set modified config.yaml")
	}
	if code, _, errOut := runMainWithIO(t, "", "config", "unset", "http-proxy"); code != 0 {
		t.Fatalf("unset global proxy: code=%d err=%q", code, errOut)
	}
	if code, out, _ := runMainWithIO(t, "", "config", "http-proxy"); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("global proxy after unset: code=%d out=%q", code, out)
	}
	// Validate rejects an invalid proxy written directly to disk without leak.
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("http-proxy: https://user:"+pass+"@bad.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runMainWithIO(t, "", "config", "validate"); code == 0 || !strings.Contains(errOut, "proxy") || strings.Contains(errOut, pass) {
		t.Fatalf("validate invalid proxy: code=%d err=%q", code, errOut)
	}
}

func TestConfigProxyProviderAndModelAddEditFlags(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	const pass = "FlagProxySecret-456"
	pp := "http://puser:" + pass + "@provider.example:3128"
	mp := "socks5://muser:" + pass + "@model.example:1080"
	if code, out, errOut := runMainWithIO(t, "", "models", "provider", "add", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:11434", "--proxy", pp); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("provider add --proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "models", "model", "add", "local", "m1", "--tools", "--proxy", mp); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("model add --proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["local"].Proxy != pp || cfg.Providers["local"].Models["m1"].Proxy != mp {
		t.Fatalf("stored proxies = %+v", cfg.Providers["local"])
	}
	for _, tc := range []struct{ path, want string }{
		{"models:providers.local.proxy", "http://provider.example:3128"},
		{"models:providers.local.models.m1.proxy", "socks5://model.example:1080"},
	} {
		code, out, errOut := runMainWithIO(t, "", fileCmdArgs(tc.path)...)
		if code != 0 || strings.TrimSpace(out) != tc.want || strings.Contains(out, pass) {
			t.Errorf("get %s: code=%d out=%q err=%q want=%q", tc.path, code, out, errOut, tc.want)
		}
	}
	// Edit invalid proxy fails with safe error and leaves files untouched.
	before, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	bad := "ftp://user:" + pass + "@bad.example"
	if code, _, errOut := runMainWithIO(t, "", "models", "provider", "edit", "local", "--proxy", bad); code == 0 || strings.Contains(errOut, pass) {
		t.Fatalf("provider edit invalid proxy: code=%d err=%q", code, errOut)
	}
	if code, _, errOut := runMainWithIO(t, "", "models", "model", "edit", "local", "m1", "--proxy", bad); code == 0 || strings.Contains(errOut, pass) {
		t.Fatalf("model edit invalid proxy: code=%d err=%q", code, errOut)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if string(before) != string(after) {
		t.Errorf("invalid edits modified models.yaml")
	}
	// Empty --proxy clears both levels; files no longer contain credentials.
	if code, out, errOut := runMainWithIO(t, "", "models", "provider", "edit", "local", "--proxy", ""); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("provider edit clear proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "models", "model", "edit", "local", "m1", "--proxy", ""); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("model edit clear proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["local"].Proxy != "" || cfg.Providers["local"].Models["m1"].Proxy != "" {
		t.Fatalf("proxies not cleared: %+v", cfg.Providers["local"])
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if strings.Contains(string(raw), pass) {
		t.Errorf("cleared proxy password remains in models.yaml")
	}
	// Listings never expose proxy credentials.
	if code, _, _ := runMainWithIO(t, "", "models", "provider", "edit", "local", "--proxy", pp); code != 0 {
		t.Fatal("re-set provider proxy")
	}
	code, out, errOut := runMainWithIO(t, "", "models", "list", "--json")
	if code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("models list leaked proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "models", "provider", "list", "--json")
	if code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("provider list leaked proxy: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestConfigProxyWizardFlagAndInteractiveFlow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	const pass = "WizardCLISecret-789"
	pp := "http://wuser:" + pass + "@wprovider.example:3128"
	mp := "socks5://wuser:" + pass + "@wmodel.example:1080"
	// Direct wizard flags.
	if code, out, errOut := runMainWithIO(t, "", "models", "add",
		"--provider", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:11434",
		"--model", "m1", "--provider-proxy", pp, "--proxy", mp); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("wizard flags proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["local"].Proxy != pp || cfg.Providers["local"].Models["m1"].Proxy != mp {
		t.Fatalf("wizard flags proxies = %+v", cfg.Providers["local"])
	}

	// Interactive wizard updating existing model: Enter preserves proxies and
	// prompts/echo show only redacted proxy URLs.
	input := strings.Join([]string{"", "", "", "", "", "", "", "", "", "", "", "", "", "", "", ""}, "\n") + "\n"
	code, out, errOut := runMainWithIO(t, input, "models", "--interactive")
	if code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("interactive proxy preserve: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, want := range []string{
		"http://user:password@host:port", "socks5://user:password@host:port",
		"anonymous", "3128/1080", "not needed by default",
		"wprovider.example:3128", "wmodel.example:1080",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("interactive wizard output missing %q:\n%s", want, out)
		}
	}
	cfg, _ = config.Load("")
	if cfg.Providers["local"].Proxy != pp || cfg.Providers["local"].Models["m1"].Proxy != mp {
		t.Fatalf("interactive Enter changed proxies: %+v", cfg.Providers["local"])
	}

	// Clear both proxies via interactive clear tokens and validation retry:
	// invalid proxy does not advance; error must not contain password.
	lines := []string{"", "", "", "-invalid", "-", "", "m1", "none", "", "", "", "", "", "", "", "3", "Y"}
	code, out, errOut = runMainWithIO(t, strings.Join(lines, "\n")+"\n", "models", "--interactive")
	if code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("interactive proxy clear: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "proxy") {
		t.Errorf("interactive invalid proxy error missing: %q", errOut)
	}
	cfg, _ = config.Load("")
	if cfg.Providers["local"].Proxy != "" || cfg.Providers["local"].Models["m1"].Proxy != "" {
		t.Fatalf("interactive clear left proxies: %+v", cfg.Providers["local"])
	}
	// New provider through interactive wizard saves valid proxy credentials.
	lines = []string{"cloud", "openai-completions", "http://127.0.0.1:1/v1", pp, "", "m9", mp, "", "M9", "", "", "false", "false", "", "3", "Y"}
	code, out, errOut = runMainWithIO(t, strings.Join(lines, "\n")+"\n", "models", "--interactive")
	if code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("interactive new proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, _ = config.Load("")
	if cfg.Providers["cloud"].Proxy != pp || cfg.Providers["cloud"].Models["m9"].Proxy != mp {
		t.Fatalf("interactive new provider proxies = %+v", cfg.Providers["cloud"])
	}
}

func TestLegacyProxyCommandSpellings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	const pass = "LegacyProxySecret-888"
	pp := "http://u:" + pass + "@p.example:3128"
	mp := "socks5://u:" + pass + "@m.example:1080"
	// Removed `we config provider|model|wizard` spellings return a hint and do
	// not write configuration (ADR-0034).
	for _, args := range [][]string{
		{"config", "provider", "add", "legacy", "--api", "ollama", "--proxy", pp},
		{"config", "model", "add", "legacy", "m1", "--proxy", mp},
		{"config", "wizard", "--provider", "legacy2"},
	} {
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 2 || out != "" || strings.Contains(errOut, pass) || !strings.Contains(errOut, "removed") {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "models.yaml")); err == nil {
		t.Fatalf("removed spellings wrote models.yaml")
	}
	// Canonical top-level commands work and keep secrets out of output.
	if code, out, errOut := runMainWithIO(t, "", "models", "provider", "add", "legacy", "--api", "ollama", "--base-url", "http://127.0.0.1:1", "--proxy", pp); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("provider add: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "models", "model", "add", "legacy", "m1", "--proxy", mp); code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("model add: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["legacy"].Proxy != pp || cfg.Providers["legacy"].Models["m1"].Proxy != mp {
		t.Fatalf("proxy config = %+v", cfg.Providers)
	}
}

func TestRunAndSubagentUseProviderProxy(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_SESSION_DIR", filepath.Join(agentDir, "sessions"))
	t.Setenv("PROXY_TEST_KEY", "k")
	const pass = "RunProxySecret-321"
	proxyBody := `{"id":"x","model":"m1","choices":[{"message":{"role":"assistant","content":"proxied-answer"},"finish_reason":"stop"}]}`
	proxySrvAddr, headers, gotPaths, hmu := newMockProxy(t, proxyBody)
	proxyURL := "http://puser:" + pass + "@" + proxySrvAddr

	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "mock", API: "openai-completions", BaseURL: "http://provider.invalid/v1",
		APIKeyEnv: "PROXY_TEST_KEY", Model: "m1",
		ProviderProxy: proxyURL, ProviderProxySet: true,
		SetDefault: true,
	}); err != nil {
		t.Fatalf("seed provider proxy: %v", err)
	}
	code, out, errOut := runMainWithIO(t, "", "run", "--no-session", "--model", "mock/m1", "hello")
	if code != 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("run via proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "proxied-answer") {
		t.Fatalf("run output = %q", out)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("puser:"+pass))
	hmu.Lock()
	if len(*headers) != 1 || (*headers)[0] != wantAuth {
		t.Errorf("run proxy headers = %v, want %q", *headers, wantAuth)
	}
	if len(*gotPaths) != 1 || !strings.HasSuffix((*gotPaths)[0], "/v1/chat/completions") {
		t.Errorf("run proxy paths = %v", *gotPaths)
	}
	hmu.Unlock()

	// Subagent path passes resolved proxy to NewClient.
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.SubagentMaxDepth = 1
	roles := []agent.Role{{Name: "helper"}}
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, nil, roles, true, true, nil, nil)
	hmu.Lock()
	*headers = nil
	*gotPaths = nil
	hmu.Unlock()
	res, err := runner(context.Background(), core.SubagentRequest{Role: "helper", Prompt: "sub", ParentModel: "mock/m1"})
	if err != nil || res != "proxied-answer" {
		t.Fatalf("subagent via proxy = %q err=%v", res, err)
	}
	hmu.Lock()
	if len(*headers) != 1 || (*headers)[0] != wantAuth || strings.Contains(strings.Join(*gotPaths, ","), pass) {
		t.Errorf("subagent proxy headers=%v paths=%v", *headers, *gotPaths)
	}
	hmu.Unlock()
}

func TestTUIExecutorAndCompactionSummarizerUseResolvedProxy(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	sessionDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_SESSION_DIR", sessionDir)
	t.Setenv("TUI_PROXY_TEST_KEY", "k")
	const pass = "TUIProxyRuntimeSecret-987"
	proxyBody := `{"id":"x","model":"m1","choices":[{"message":{"role":"assistant","content":"tui-proxied-answer"},"finish_reason":"stop"}]}`
	proxySrvAddr, headers, gotPaths, hmu := newMockProxy(t, proxyBody)
	proxyURL := "http://tuser:" + pass + "@" + proxySrvAddr
	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "mock", API: "openai-completions", BaseURL: "http://provider.invalid/v1",
		APIKeyEnv: "TUI_PROXY_TEST_KEY", Model: "m1",
		Proxy: proxyURL, ProxySet: true, SetDefault: true,
	}); err != nil {
		t.Fatalf("seed TUI provider proxy: %v", err)
	}
	oldWD, _ := os.Getwd()
	if err := os.Chdir(ws); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("tuser:"+pass))

	// TUI line-mode executor closure must route its provider request via proxy.
	code, out, errOut := runMainWithIO(t, "hello\n/quit\n", "tui", "--no-session", "--no-mcp", "--no-tools", "--model", "mock/m1")
	if code != 0 || !strings.Contains(out, "tui-proxied-answer") {
		t.Fatalf("tui executor via proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("tui executor leaked proxy password: out=%q err=%q", out, errOut)
	}
	hmu.Lock()
	if len(*headers) != 1 || (*headers)[0] != wantAuth || len(*gotPaths) != 1 || !strings.HasSuffix((*gotPaths)[0], "/v1/chat/completions") {
		t.Errorf("tui executor proxy headers=%v paths=%v, want %q", *headers, *gotPaths, wantAuth)
	}
	*headers = nil
	*gotPaths = nil
	hmu.Unlock()

	// TUI compaction summarizer closure (from tuiApp.Run) must also use proxy.
	store := session.NewFileStore(sessionDir)
	msgs := make([]llm.Message, 0, 10)
	for i := 0; i < 5; i++ {
		msgs = append(msgs,
			llm.Message{Role: "user", Content: strings.Repeat("question ", 20) + "u"},
			llm.Message{Role: "assistant", Content: strings.Repeat("answer ", 20) + "a"},
		)
	}
	if err := store.Save(context.Background(), &session.Session{
		Header:   session.Header{ID: "sess-tui-proxy", Cwd: ws, Model: "mock/m1"},
		Messages: msgs,
	}); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "/compact\n/quit\n", "tui", "--session-dir", sessionDir, "--resume", "sess-tui-proxy", "--no-mcp", "--no-tools", "--model", "mock/m1")
	if code != 0 || !strings.Contains(out, "compacted:") {
		t.Fatalf("tui compaction summarizer via proxy: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("tui summarizer leaked proxy password: out=%q err=%q", out, errOut)
	}
	hmu.Lock()
	if len(*headers) != 1 || (*headers)[0] != wantAuth || len(*gotPaths) != 1 || !strings.HasSuffix((*gotPaths)[0], "/v1/chat/completions") {
		t.Errorf("tui summarizer proxy headers=%v paths=%v, want %q", *headers, *gotPaths, wantAuth)
	}
	hmu.Unlock()
}

func TestProxyPasswordNotLeakedInCLIOutputs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	const pass = "LeakCheckSecret-654"
	bad := "https://user:" + pass + "@bad.example"
	if code, out, errOut := runMainWithIO(t, "", "models", "provider", "add", "p", "--api", "ollama", "--proxy", bad); code == 0 || strings.Contains(out, pass) || strings.Contains(errOut, pass) {
		t.Fatalf("invalid provider proxy leaked: code=%d out=%q err=%q", code, out, errOut)
	}
	// Config show includes raw config.yaml by design like other config fields;
	// get/list paths must not leak. Ensure models.yaml has no stray file.
	if _, err := os.Stat(filepath.Join(dir, "models.yaml")); err == nil {
		raw, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
		if strings.Contains(string(raw), pass) {
			t.Errorf("failed provider add wrote password to models.yaml")
		}
	}
}

// EOF: "proxy_test.go"
