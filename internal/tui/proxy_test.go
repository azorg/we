// File: "proxy_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

func wizardStepByKey(steps []wizardStep, key string) (wizardStep, int) {
	for i, st := range steps {
		if st.Key == key {
			return st, i
		}
	}
	return wizardStep{}, -1
}

func TestTUIWizardProxyPromptsDefaultsMaskAndSave(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	const pass = "TUIProxySecret-123"
	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "p", API: "openai-completions", BaseURL: "http://127.0.0.1:1/v1", Model: "m",
		ProviderProxy: "http://puser:" + pass + "@provider.example:3128", ProviderProxySet: true,
		Proxy: "socks5://muser:" + pass + "@model.example:1080", ProxySet: true,
		SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "p/m", opts: Options{WorkDir: agentDir}}
	s.startWizard()
	for key, prompt := range map[string]string{
		"provider-proxy": func() string { st, _ := wizardStepByKey(s.wizardSteps, "provider-proxy"); return st.Prompt }(),
		"proxy":          func() string { st, _ := wizardStepByKey(s.wizardSteps, "proxy"); return st.Prompt }(),
	} {
		for _, want := range []string{
			"http://user:password@host:port", "socks5://user:password@host:port",
			"anonymous", "3128/1080", "optional", "not needed by default",
		} {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s prompt missing %q: %q", key, want, prompt)
			}
		}
		if strings.Contains(prompt, pass) {
			t.Errorf("%s prompt leaked password: %q", key, prompt)
		}
	}
	pp, _ := wizardStepByKey(s.wizardSteps, "provider-proxy")
	mp, _ := wizardStepByKey(s.wizardSteps, "proxy")
	if !strings.Contains(pp.Prompt, "provider.example:3128") || !strings.Contains(mp.Prompt, "model.example:1080") {
		t.Errorf("redacted proxy defaults missing: %q / %q", pp.Prompt, mp.Prompt)
	}
	// Both proxy steps are masked while editing.
	if !wizardStepIsSecret("provider-proxy") || !wizardStepIsSecret("proxy") {
		t.Errorf("proxy wizard steps must be secret/masked")
	}
	echo := wizardEcho(pp.Prompt, "provider-proxy", "http://u:"+pass+"@echo.example:3128")
	if strings.Contains(echo, pass) || !strings.Contains(echo, "echo.example:3128") {
		t.Errorf("wizardEcho proxy = %q", echo)
	}
	if got := wizardEcho(mp.Prompt, "proxy", ""); !strings.Contains(got, "(empty)") {
		t.Errorf("wizardEcho empty proxy = %q", got)
	}
	if !isSensitiveConfigPath("config:http-proxy") || !isSensitiveConfigPath("models:providers.p.proxy") ||
		!isSensitiveConfigPath("models:providers.p.models.m.proxy") {
		t.Errorf("proxy config paths must be sensitive")
	}
}

func TestTUIWizardProxyInvalidRetryClearAndSave(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	const pass = "TUIProxyFlowSecret-456"
	proxyURL := "http://user:" + pass + "@proxy.example:3128"
	modelProxy := "socks5://user:" + pass + "@mproxy.example:1080"
	s := &session{cfg: config.Default(), mode: core.PermissionChat, modelRef: "", opts: Options{WorkDir: ws}}
	s.startWizard()
	answers := []string{"local", "ollama", "http://127.0.0.1:1"}
	for _, ans := range answers {
		if out := s.handleWizardInput(ans); strings.Contains(out, pass) {
			t.Fatalf("wizard echo leaked password: %q", out)
		}
	}
	stepBefore := s.wizardStep
	bad := "https://user:" + pass + "@bad.example"
	if out := s.handleWizardInput(bad); !strings.Contains(out, "error:") || strings.Contains(out, pass) {
		t.Fatalf("invalid proxy response = %q", out)
	}
	if s.wizardStep != stepBefore {
		t.Fatalf("invalid proxy advanced wizard step %d -> %d", stepBefore, s.wizardStep)
	}
	if _, _, err := (&config.WizardState{Steps: s.wizardSteps, Step: s.wizardStep, Data: s.wizardData, Defaults: s.wizardDefaults}).Submit(bad); err == nil || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid proxy submit error = %v", err)
	}
	// Supply valid provider proxy and remaining answers including model proxy.
	rest := []string{proxyURL, "", "m1", modelProxy, "", "M1", "", "", "false", "false", "", "3", "Y"}
	var last string
	for _, ans := range rest {
		if !s.wizard {
			t.Fatalf("wizard ended early before %q", ans)
		}
		last = s.handleWizardInput(ans)
		if strings.Contains(last, pass) {
			t.Fatalf("wizard echo leaked password: %q", last)
		}
	}
	if s.wizard {
		t.Fatal("wizard did not finish")
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["local"].Proxy != proxyURL || cfg.Providers["local"].Models["m1"].Proxy != modelProxy {
		t.Fatalf("saved proxies = %+v", cfg.Providers["local"])
	}
	raw, err := os.ReadFile(filepath.Join(agentDir, "models.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), pass) {
		t.Fatalf("models.yaml missing proxy configuration")
	}
	if strings.Contains(last, pass) {
		t.Fatalf("final wizard output leaked password: %q", last)
	}

	// Enter-only edit preserves proxies and prompts only redacted defaults.
	s = &session{cfg: cfg, mode: core.PermissionChat, modelRef: "local/m1", opts: Options{WorkDir: ws}}
	s.startWizard()
	for i := 0; i < 30 && s.wizard; i++ {
		step, ok := s.wizardSteps[s.wizardStep], s.wizardStep < len(s.wizardSteps)
		if ok && (step.Key == "provider-proxy" || step.Key == "proxy") && strings.Contains(step.Prompt, pass) {
			t.Fatalf("%s prompt leaked password: %q", step.Key, step.Prompt)
		}
		out := s.handleWizardInput("")
		if strings.Contains(out, pass) {
			t.Fatalf("edit echo leaked password: %q", out)
		}
	}
	cfg, _ = config.Load("")
	if cfg.Providers["local"].Proxy != proxyURL || cfg.Providers["local"].Models["m1"].Proxy != modelProxy {
		t.Fatalf("Enter-only edit changed proxies: %+v", cfg.Providers["local"])
	}

	// Clear both proxies with "-" tokens in a fresh wizard session.
	s = &session{cfg: cfg, mode: core.PermissionChat, modelRef: "local/m1", opts: Options{WorkDir: ws}}
	s.startWizard()
	clearAnswers := []string{"", "", "", "-", "", "", "none", "", "", "", "", "", "", "", "", ""}
	for _, ans := range clearAnswers {
		if !s.wizard {
			break
		}
		out := s.handleWizardInput(ans)
		if strings.Contains(out, pass) {
			t.Fatalf("clear echo leaked password: %q", out)
		}
	}
	if s.wizard {
		t.Fatal("clear wizard did not finish")
	}
	cfg, _ = config.Load("")
	if cfg.Providers["local"].Proxy != "" || cfg.Providers["local"].Models["m1"].Proxy != "" {
		t.Fatalf("proxies not cleared: %+v", cfg.Providers["local"])
	}
}

// EOF: "proxy_test.go"
