// File: "proxy_test.go"

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigProxyValidationFailClosedWithoutSecrets(t *testing.T) {
	const pass = "ConfigProxySecret-777"
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"p": {API: "ollama", Proxy: "https://user:" + pass + "@proxy.example", Models: map[string]Model{"m": {}}},
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), `provider "p"`) || !strings.Contains(err.Error(), "proxy") || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid provider proxy error = %v", err)
	}

	cfg = Default()
	cfg.Providers = map[string]Provider{
		"p": {API: "ollama", Models: map[string]Model{"m": {Proxy: "http://user:" + pass + "@proxy.example/path"}}},
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), `provider "p" model "m"`) || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid model proxy error = %v", err)
	}

	cfg = Default()
	cfg.HTTPProxy = "https://user:" + pass + "@proxy.example"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "http-proxy") || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid global proxy error = %v", err)
	}

	for _, tc := range []struct {
		global, provider, model string
	}{
		{"http://proxy.example", "", ""},
		{"", "socks5://user:" + pass + "@proxy.example", ""},
		{"", "", "http://user:pass@[2001:db8::1]:8080"},
		{"   ", "", ""},
	} {
		cfg = Default()
		cfg.HTTPProxy = tc.global
		if tc.provider != "" || tc.model != "" {
			cfg.Providers = map[string]Provider{"p": {API: "ollama", Proxy: tc.provider, Models: map[string]Model{"m": {Proxy: tc.model}}}}
		}
		cfg.Normalize()
		if err := cfg.Validate(); err != nil {
			t.Errorf("valid proxies %+v rejected: %v", tc, err)
		}
	}
}

func TestConfigResolveProxyPriority(t *testing.T) {
	cfg := Default()
	cfg.HTTPProxy = "http://global-proxy:3128"
	cfg.Providers = map[string]Provider{
		"p": {
			API:   "ollama",
			Proxy: "socks5://provider-proxy:1080",
			Models: map[string]Model{
				"inherit": {},
				"model":   {Proxy: "http://model-proxy:3128"},
				"blank":   {Proxy: "   "},
			},
		},
		"direct": {
			API:    "ollama",
			Models: map[string]Model{"m": {}},
		},
		"blank-provider": {
			API:    "ollama",
			Proxy:  "  ",
			Models: map[string]Model{"m": {Proxy: ""}},
		},
	}
	r, err := cfg.Resolve("p/inherit")
	if err != nil || r.Proxy != "socks5://provider-proxy:1080" {
		t.Fatalf("inherit provider proxy = %+v err=%v", r, err)
	}
	r, err = cfg.Resolve("p/model")
	if err != nil || r.Proxy != "http://model-proxy:3128" {
		t.Fatalf("model proxy = %+v err=%v", r, err)
	}
	r, err = cfg.Resolve("p/blank")
	if err != nil || r.Proxy != "socks5://provider-proxy:1080" {
		t.Fatalf("blank model proxy = %+v err=%v", r, err)
	}
	r, err = cfg.Resolve("direct/m")
	if err != nil || r.Proxy != "http://global-proxy:3128" {
		t.Fatalf("global fallback = %+v err=%v", r, err)
	}
	r, err = cfg.Resolve("blank-provider/m")
	if err != nil || r.Proxy != "http://global-proxy:3128" {
		t.Fatalf("blank provider fallback = %+v err=%v", r, err)
	}
	cfg.HTTPProxy = ""
	r, err = cfg.Resolve("direct/m")
	if err != nil || r.Proxy != "" {
		t.Fatalf("empty proxy should stay empty: %+v err=%v", r, err)
	}
	// Resolve validates a malformed explicit proxy fail-closed without leaking.
	pass := "ResolveSecret-555"
	cfg.Providers["p"].Models["bad"] = Model{Proxy: "ftp://user:" + pass + "@proxy.example"}
	if _, err := cfg.Resolve("p/bad"); err == nil || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid resolved proxy error = %v", err)
	}
}

func TestConfigProxyYAMLJSONRoundTripAndComments(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	modelsPath := filepath.Join(dir, "models.yaml")
	configYAML := "# keep config comment\nhttp-proxy: http://user:pass@proxy.example:3128\n"
	modelsYAML := "# keep models comment\n" +
		"default-model: p/m\n" +
		"providers:\n" +
		"  p:\n" +
		"    api: ollama\n" +
		"    proxy: socks5://provider.example\n" +
		"    models:\n" +
		"      m:\n" +
		"        proxy: http://model.example:8080\n"
	if err := os.WriteFile(configPath, []byte(configYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelsPath, []byte(modelsYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPProxy != "http://user:pass@proxy.example:3128" ||
		cfg.Providers["p"].Proxy != "socks5://provider.example" ||
		cfg.Providers["p"].Models["m"].Proxy != "http://model.example:8080" {
		t.Fatalf("loaded proxies = %q %+v", cfg.HTTPProxy, cfg.Providers)
	}
	if err := Save(configPath, cfg, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		configPath: {"# keep config comment", "http-proxy:", "user:pass@proxy.example"},
		modelsPath: {"# keep models comment", "proxy: socks5://provider.example", "proxy: http://model.example:8080"},
	} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(string(raw), w) {
				t.Errorf("%s missing %q:\n%s", name, w, raw)
			}
		}
	}
	data, err := Render(cfg, "json", false)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json render: %v", err)
	}
	if m["http-proxy"] != "http://user:pass@proxy.example:3128" {
		t.Errorf("json http-proxy = %v", m["http-proxy"])
	}
	providers := m["providers"].(map[string]any)
	p := providers["p"].(map[string]any)
	if p["proxy"] != "socks5://provider.example" {
		t.Errorf("json provider proxy = %v", p["proxy"])
	}
	if p["models"].(map[string]any)["m"].(map[string]any)["proxy"] != "http://model.example:8080" {
		t.Errorf("json model proxy missing")
	}
	// Service update preserves comments/order while changing proxies.
	svc := NewService(dir)
	if _, err := svc.Update(func(c *Config) error {
		c.HTTPProxy = "socks5://user:pass@global.example:1080"
		p := c.Providers["p"]
		p.Proxy = "http://provider2.example:3128"
		m := p.Models["m"]
		m.Proxy = "socks5://model2.example"
		p.Models["m"] = m
		c.Providers["p"] = p
		return nil
	}); err != nil {
		t.Fatalf("service update proxies: %v", err)
	}
	rawConfig, _ := os.ReadFile(configPath)
	rawModels, _ := os.ReadFile(modelsPath)
	if !strings.Contains(string(rawConfig), "# keep config comment") || !strings.Contains(string(rawConfig), "socks5://user:pass@global.example:1080") {
		t.Errorf("config comments/proxy lost:\n%s", rawConfig)
	}
	if !strings.Contains(string(rawModels), "# keep models comment") || !strings.Contains(string(rawModels), "http://provider2.example:3128") || !strings.Contains(string(rawModels), "socks5://model2.example") {
		t.Errorf("models comments/proxy lost:\n%s", rawModels)
	}
	// JSON round-trip preserves proxy fields.
	jsonDir := t.TempDir()
	jsonPath := filepath.Join(jsonDir, "config.json")
	if err := Save(jsonPath, cfg, false); err != nil {
		t.Fatalf("save json config: %v", err)
	}
	jcfg, err := LoadFile(jsonPath)
	if err != nil {
		t.Fatalf("load json config: %v", err)
	}
	if jcfg.HTTPProxy != cfg.HTTPProxy || jcfg.Providers["p"].Proxy != cfg.Providers["p"].Proxy ||
		jcfg.Providers["p"].Models["m"].Proxy != cfg.Providers["p"].Models["m"].Proxy {
		t.Fatalf("json proxy round-trip mismatch: %+v", jcfg)
	}
}

func TestMenuSourceProxySensitiveRedactedAndFieldOps(t *testing.T) {
	src, dir := newTestMenuSource(t)
	const pass = "MenuProxySecret-888"
	cfg := Default()
	cfg.HTTPProxy = "http://user:" + pass + "@global.example:3128"
	cfg.Providers = map[string]Provider{
		"local": {
			API:   "ollama",
			Proxy: "socks5://user:" + pass + "@provider.example:1080",
			Models: map[string]Model{
				"m1": {Proxy: "http://user:" + pass + "@model.example:3128"},
			},
		},
	}
	cfg.DefaultModel = "local/m1"
	if err := Save(filepath.Join(dir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	tree := BuildMenuTree()
	for _, path := range []string{
		"config:http-proxy",
		"models:providers.<name>.proxy",
		"models:providers.<name>.models.<id>.proxy",
	} {
		node, err := tree.Find(path)
		if err != nil || node == nil {
			t.Fatalf("tree missing %s: %v", path, err)
		}
		if !node.Sensitive {
			t.Errorf("%s not sensitive", path)
		}
		for _, want := range []string{"http://user:password@host:port", "socks5://user:password@host:port", "3128/1080", "anonymous", "not needed by default"} {
			if !strings.Contains(node.Description, want) {
				t.Errorf("%s description missing %q: %q", path, want, node.Description)
			}
		}
	}
	for _, path := range []string{
		"config:http-proxy",
		"models:providers.local.proxy",
		"models:providers.local.models.m1.proxy",
	} {
		got, err := src.Get(path)
		if err != nil {
			t.Fatalf("Get(%s): %v", path, err)
		}
		if strings.Contains(got, pass) || !strings.Contains(got, "://") || strings.Contains(got, "user") {
			t.Errorf("Get(%s) = %q (must be redacted)", path, got)
		}
		if choices, err := src.Choices(path); err != nil || len(choices) != 0 {
			t.Errorf("Choices(%s) = %v err=%v", path, choices, err)
		}
	}
	// Set valid credentials and verify redacted get; invalid fail-closed without secret.
	if err := src.Set("models:providers.local.proxy", "http://newuser:newpass@newproxy.example:3128"); err != nil {
		t.Fatalf("set provider proxy: %v", err)
	}
	if got, _ := src.Get("models:providers.local.proxy"); got != "http://newproxy.example:3128" {
		t.Errorf("provider proxy get = %q", got)
	}
	if err := src.Set("models:providers.local.models.m1.proxy", "socks5://newuser:newpass@newmodel.example"); err != nil {
		t.Fatalf("set model proxy: %v", err)
	}
	if got, _ := src.Get("models:providers.local.models.m1.proxy"); got != "socks5://newmodel.example:1080" {
		t.Errorf("model proxy get = %q", got)
	}
	if err := src.Set("config:http-proxy", "http://user:newpass@global2.example:3128"); err != nil {
		t.Fatalf("set global proxy: %v", err)
	}
	if got, _ := src.Get("config:http-proxy"); got != "http://global2.example:3128" {
		t.Errorf("global proxy get = %q", got)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	for _, path := range []string{
		"config:http-proxy",
		"models:providers.local.proxy",
		"models:providers.local.models.m1.proxy",
	} {
		err := src.Set(path, "https://user:"+pass+"@bad.example")
		if err == nil || strings.Contains(err.Error(), pass) {
			t.Errorf("Set(%s) invalid err = %v", path, err)
		}
	}
	after, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if string(before) != string(after) {
		t.Errorf("invalid proxy set modified models.yaml")
	}
	// Empty clears and removes keys.
	if err := src.Set("models:providers.local.proxy", ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("models:providers.local.proxy"); got != "" {
		t.Errorf("provider proxy after clear = %q", got)
	}
	if err := src.Set("models:providers.local.models.m1.proxy", ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("models:providers.local.models.m1.proxy"); got != "" {
		t.Errorf("model proxy after clear = %q", got)
	}
	if err := src.Unset("config:http-proxy"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("config:http-proxy"); got != "" {
		t.Errorf("global proxy after unset = %q", got)
	}
	// Listings/summaries and models actions never print credentials.
	const pass2 = "ListingSecret-999"
	if err := src.Set("models:providers.local.proxy", "http://user:"+pass2+"@listing.example:3128"); err != nil {
		t.Fatal(err)
	}
	if err := src.Set("models:providers.local.models.m1.proxy", "http://user:"+pass2+"@model-list.example:3128"); err != nil {
		t.Fatal(err)
	}
	out, err := src.RunAction("models:list")
	if err != nil || strings.Contains(out, pass2) {
		t.Fatalf("models list leaked proxy credentials or failed: out=%q err=%v", out, err)
	}
	cfg2, err := LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(providerSummary("local", cfg2.Providers["local"]), pass2) {
		t.Errorf("provider summary leaked password")
	}
	if strings.Contains(mustModelSummary(t, src, "local", "m1"), pass2) {
		t.Errorf("model summary leaked password")
	}
	if _, ok := LookupArea("http-proxy"); !ok {
		t.Errorf("setup area http-proxy missing")
	}
}

func mustModelSummary(t *testing.T, src *MenuSource, provider, model string) string {
	t.Helper()
	out, err := src.Get("models:providers." + provider + ".models")
	if err != nil {
		t.Fatalf("get model list summary: %v", err)
	}
	out2, err := src.Get("models:providers." + provider)
	if err != nil {
		t.Fatalf("get provider entry summary: %v", err)
	}
	return out + out2
}

func TestSetupFlowProxyAreaValidationAndMasking(t *testing.T) {
	const pass = "SetupProxySecret-123"
	area, ok := LookupArea("http-proxy")
	if !ok {
		t.Fatal("http-proxy area missing")
	}
	if area.Desc == "" || len(area.Params) != 1 || area.Params[0].Key != "http-proxy" {
		t.Fatalf("http-proxy area = %+v", area)
	}
	label := area.Params[0].Label
	for _, want := range []string{"http://user:password@host:port", "socks5://user:password@host:port", "3128/1080", "anonymous", "empty=none", "not needed by default"} {
		if !strings.Contains(label, want) {
			t.Errorf("area label missing %q: %q", want, label)
		}
	}
	cfg := Default()
	cfg.HTTPProxy = "http://user:" + pass + "@setup.example:3128"
	st := SetupState{Config: cfg, PermissionMode: cfg.PermissionMode, Theme: cfg.Theme, Themes: []string{cfg.Theme}}
	steps := PrepareSetupArea(area, st)
	if len(steps) != 1 {
		t.Fatalf("steps = %+v", steps)
	}
	prompt := SetupStepPrompt(steps[0])
	if strings.Contains(prompt, pass) || !strings.Contains(prompt, "http://setup.example:3128") {
		t.Errorf("setup prompt leaked or missed redacted proxy: %q", prompt)
	}
	echo := SetupStepEcho(steps[0], steps[0].Def)
	if strings.Contains(echo, pass) {
		t.Errorf("setup echo leaked password: %q", echo)
	}
	// Invalid apply fails closed without password; valid is trimmed and clears via empty/-.
	bad := Default()
	if err := ApplySetupKey(&bad, "http-proxy", "https://user:"+pass+"@bad.example", nil); err == nil || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid ApplySetupKey error = %v", err)
	}
	good := Default()
	if err := ApplySetupKey(&good, "http-proxy", "  socks5://user:"+pass+"@proxy.example  ", nil); err != nil {
		t.Fatal(err)
	}
	if good.HTTPProxy != "socks5://user:"+pass+"@proxy.example" {
		t.Errorf("stored http-proxy = %q", good.HTTPProxy)
	}
	if SetupConfigValue(good, "http-proxy") != good.HTTPProxy {
		t.Errorf("SetupConfigValue = %q", SetupConfigValue(good, "http-proxy"))
	}
	if got, err := NormalizeSetupValue("http-proxy", "http://proxy.example", SetupState{Config: Default()}); err != nil || got != "http://proxy.example" {
		t.Errorf("NormalizeSetupValue = %q err=%v", got, err)
	}
	for _, clearVal := range []string{"", "-", "none", "unset"} {
		c := good
		if err := ApplySetupKey(&c, "http-proxy", clearVal, nil); err != nil || c.HTTPProxy != "" {
			t.Errorf("clear via %q: proxy=%q err=%v", clearVal, c.HTTPProxy, err)
		}
	}
	if err := UnsetSetupKey(&good, "http-proxy"); err != nil || good.HTTPProxy != "" {
		t.Errorf("UnsetSetupKey proxy=%q err=%v", good.HTTPProxy, err)
	}
}

func TestWizardProxyDefaultsPromptEchoValidateResetAndOptions(t *testing.T) {
	const pass = "WizardProxySecret-654"
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"p": {
			API:   "ollama",
			Proxy: "http://user:" + pass + "@provider.example:3128",
			Models: map[string]Model{
				"m": {Proxy: "socks5://user:" + pass + "@model.example:1080"},
			},
		},
	}
	cfg.DefaultModel = "p/m"
	defaults := WizardDefaults(cfg, "p/m")
	if defaults["provider-proxy"] == "" || defaults["proxy"] == "" {
		t.Fatalf("wizard proxy defaults missing: %+v", defaults)
	}
	if d := WizardDefaults(Default(), ""); d["provider-proxy"] != "" || d["proxy"] != "" {
		t.Fatalf("default config wizard proxy steps should be empty: %+v", d)
	}
	st := NewWizardStateForConfig(cfg, "p/m")
	keys := []string{}
	prompts := map[string]string{}
	for _, step := range st.Steps {
		keys = append(keys, step.Key)
		prompts[step.Key] = step.Prompt
	}
	joined := strings.Join(keys, ",")
	if !strings.Contains(joined, "base-url,provider-proxy,provider-tls-insecure,model,proxy,tls-insecure,name") {
		t.Fatalf("proxy steps not placed after base-url/model: %s", joined)
	}
	for key, prompt := range map[string]string{"provider-proxy": prompts["provider-proxy"], "proxy": prompts["proxy"]} {
		for _, want := range []string{"http://user:password@host:port", "socks5://user:password@host:port", "anonymous", "3128/1080", "optional", "empty=none", "not needed by default"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s prompt missing %q: %q", key, want, prompt)
			}
		}
		if strings.Contains(prompt, pass) {
			t.Errorf("%s prompt leaked password: %q", key, prompt)
		}
	}
	if !strings.Contains(prompts["provider-proxy"], "provider.example:3128") || !strings.Contains(prompts["proxy"], "model.example:1080") {
		t.Errorf("proxy prompts missing redacted defaults: %q / %q", prompts["provider-proxy"], prompts["proxy"])
	}
	echo := WizardEcho(prompts["provider-proxy"], "provider-proxy", "http://user:"+pass+"@echo.example:3128")
	if strings.Contains(echo, pass) || !strings.Contains(echo, "echo.example:3128") {
		t.Errorf("WizardEcho proxy = %q", echo)
	}
	if got := WizardEcho("P:", "proxy", ""); !strings.Contains(got, "(empty)") {
		t.Errorf("WizardEcho empty proxy = %q", got)
	}

	// Submit validation does not advance or leak password; normalize clear tokens.
	bad := NewWizardState(WizardDefaults(Default(), ""))
	for bad.Steps[bad.Step].Key != "provider-proxy" {
		if _, _, err := bad.Submit(""); err != nil {
			t.Fatal(err)
		}
	}
	stepBefore := bad.Step
	if _, _, err := bad.Submit("https://user:" + pass + "@bad.example"); err == nil || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid proxy submit err = %v", err)
	}
	if bad.Step != stepBefore {
		t.Fatalf("invalid proxy submit advanced step %d -> %d", stepBefore, bad.Step)
	}
	if _, _, err := bad.Submit("http://user:" + pass + "@good.example:3128"); err != nil {
		t.Fatalf("valid proxy submit: %v", err)
	}
	if bad.Data["provider-proxy"] != "http://user:"+pass+"@good.example:3128" {
		t.Errorf("stored wizard proxy = %q", bad.Data["provider-proxy"])
	}
	for _, token := range []string{"-", "none", "unset"} {
		st := NewWizardState(WizardDefaults(Default(), ""))
		for st.Steps[st.Step].Key != "provider-proxy" {
			if _, _, err := st.Submit(""); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := st.Submit(token); err != nil || st.Data["provider-proxy"] != "" {
			t.Errorf("clear token %q: data=%q err=%v", token, st.Data["provider-proxy"], err)
		}
	}

	// Interactive options mark proxy fields set; provider change resets proxies.
	defaultsState := NewWizardState(WizardDefaults(Default(), ""))
	for i := 0; i < 30; i++ {
		done, err := submitEmptyUntilDone(defaultsState)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		_ = i
	}
	opts := defaultsState.Options()
	if !opts.ProviderProxySet || opts.ProviderProxy != "" || !opts.ProxySet || opts.Proxy != "" {
		t.Errorf("interactive empty proxy options = %+v", opts)
	}

	// Provider change wipes old provider/model proxy defaults and data.
	change := NewWizardState(WizardDefaults(cfg, "p/m"))
	if _, _, err := change.Submit("different"); err != nil {
		t.Fatal(err)
	}
	if change.Defaults["provider-proxy"] != "" || change.Defaults["proxy"] != "" {
		t.Errorf("provider change kept old proxy defaults: %+v", change.Defaults)
	}
	for _, step := range change.Steps[change.Step:] {
		if step.Key == "proxy" || step.Key == "provider-proxy" {
			if step.Default != "" || strings.Contains(step.Prompt, "provider.example") || strings.Contains(step.Prompt, "model.example") || strings.Contains(step.Prompt, pass) {
				t.Errorf("provider change kept stale %s prompt/default: %+v", step.Key, step)
			}
		}
	}
}

func submitEmptyUntilDone(st *WizardState) (bool, error) {
	step, ok := st.Current()
	if !ok {
		return true, nil
	}
	answer := ""
	if step.Key == "model" {
		answer = "m1"
	}
	_, done, err := st.Submit(answer)
	return done, err
}

func TestServiceWizardAppliesAndClearsProxy(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir)
	const pass = "ServiceWizardSecret-321"
	if _, err := svc.Wizard(WizardOptions{
		Provider: "p", API: "ollama", BaseURL: "http://127.0.0.1:1", Model: "m",
		ProviderProxy: "http://user:" + pass + "@provider.example:3128", ProviderProxySet: true,
		Proxy: "socks5://user:" + pass + "@model.example:1080", ProxySet: true,
		SetDefault: true,
	}); err != nil {
		t.Fatalf("Wizard set proxies: %v", err)
	}
	cfg, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["p"].Proxy != "http://user:"+pass+"@provider.example:3128" ||
		cfg.Providers["p"].Models["m"].Proxy != "socks5://user:"+pass+"@model.example:1080" {
		t.Fatalf("stored proxies = %+v", cfg.Providers["p"])
	}
	r, err := cfg.Resolve("p/m")
	if err != nil || r.Proxy != "socks5://user:"+pass+"@model.example:1080" {
		t.Fatalf("resolved proxy = %+v err=%v", r, err)
	}
	// Invalid wizard proxy fails closed without password and leaves config.
	before, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if _, err := svc.Wizard(WizardOptions{
		Provider: "p", Model: "m", Proxy: "https://user:" + pass + "@bad.example", ProxySet: true,
	}); err == nil || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid wizard proxy err = %v", err)
	}
	if _, err := svc.Wizard(WizardOptions{
		Provider: "p", Model: "m", ProviderProxy: "https://user:" + pass + "@bad.example", ProviderProxySet: true,
	}); err == nil || strings.Contains(err.Error(), pass) {
		t.Fatalf("invalid provider wizard proxy err = %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if string(before) != string(after) {
		t.Errorf("invalid wizard proxy modified models.yaml")
	}
	// Empty with Set clears both levels.
	if _, err := svc.Wizard(WizardOptions{
		Provider: "p", Model: "m", ProviderProxy: "", ProviderProxySet: true, Proxy: "", ProxySet: true,
	}); err != nil {
		t.Fatalf("clear wizard proxies: %v", err)
	}
	cfg, _ = svc.Load()
	if cfg.Providers["p"].Proxy != "" || cfg.Providers["p"].Models["m"].Proxy != "" {
		t.Fatalf("proxies not cleared: %+v", cfg.Providers["p"])
	}
	// Without Set flags existing proxies are preserved.
	if _, err := svc.Wizard(WizardOptions{
		Provider: "p", Model: "m", ProviderProxySet: true, ProviderProxy: "http://provider-only.example:3128",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Wizard(WizardOptions{Provider: "p", Model: "m", Name: "M"}); err != nil {
		t.Fatal(err)
	}
	cfg, _ = svc.Load()
	if cfg.Providers["p"].Proxy != "http://provider-only.example:3128" {
		t.Fatalf("wizard without Set flags changed proxy: %+v", cfg.Providers["p"])
	}
}

// EOF: "proxy_test.go"
