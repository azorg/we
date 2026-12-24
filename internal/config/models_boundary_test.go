// File: "models_boundary_test.go"

package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestModelActionsPersistEditsAndLiteralRemovals(t *testing.T) {
	src, dir := newTestMenuSource(t)
	settings := filepath.Join(dir, ConfigJSONName)
	src.service().Path = settings
	const settingsBefore = `{"theme":"dark"}`
	writeBoundaryFixture(t, settings, settingsBefore)
	const provider = "local.test"
	const id = "model.v2"
	const ref = provider + "/" + id
	run := func(op, want string, args ...string) {
		t.Helper()
		if got, err := src.RunActionArgs("models:"+op, args); err != nil || got != want {
			t.Fatalf("models %s = %q, %v; want %q", op, got, err, want)
		}
	}
	load := func() Config {
		t.Helper()
		cfg, err := LoadFile(settings)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	run("add", "model saved: anchor/default", "--provider=anchor", "--model=default", "--api=ollama")
	run("add", "model saved: "+ref, "--provider="+provider, "--model="+id, "--api=ollama",
		"--name=Version Two", "--headers=X-One=a", "--context-window=32K", "--max-tokens=4K",
		"--thinking=true", "--tools=true", "--input-cost=1", "--output-cost=2", "--cache-read-cost=0.1",
		"--cache-write-cost=0.2", "--currency=eur", "--power-watts=120", "--energy-price-kwh=0.25",
		"--energy-j-per-token=0.5", "--proxy=http://127.0.0.1:1234", "--provider-proxy=http://127.0.0.1:4321",
		"--tls-insecure=true", "--provider-tls-insecure=true", "--")
	cfg := load()
	p := cfg.Providers[provider]
	m := p.Models[id]
	if cfg.DefaultModel != "anchor/default" || !reflect.DeepEqual(p.Headers, map[string]string{"X-One": "a"}) ||
		p.Proxy != "http://127.0.0.1:4321" || !p.TLSInsecure {
		t.Fatalf("unexpected provider settings or default after add: default=%q", cfg.DefaultModel)
	}
	if m.Name != "Version Two" || m.ContextWindow != 32000 || m.MaxTokens != 4000 || !m.Thinking || !m.Tools ||
		m.InputCost != 1 || m.OutputCost != 2 || m.CacheReadCost != 0.1 || m.CacheWriteCost != 0.2 ||
		m.Currency != "EUR" || m.PowerWatts != 120 || m.EnergyPriceKWh != 0.25 || m.EnergyJPerToken != 0.5 ||
		m.Proxy != "http://127.0.0.1:1234" || !m.TLSInsecure {
		t.Fatalf("model options did not persist: %+v", m)
	}

	run("edit", "model saved: "+ref, "--server="+provider, "--model="+id, "--thinking=false", "--tools=false",
		"--proxy=", "--provider-proxy=", "--tls-insecure=false", "--provider-tls-insecure=false")
	p = load().Providers[provider]
	m = p.Models[id]
	if m.Thinking || m.Tools || m.TLSInsecure || p.TLSInsecure || m.Proxy != "" || p.Proxy != "" || m.Name != "Version Two" {
		t.Fatalf("edit did not clear the requested options or changed the model name: %+v", m)
	}
	run("energy", "energy updated: "+ref, "--provider="+provider, "--model="+id,
		"--power-watts=85", "--energy-price-kwh=0.3", "--energy-j-per-token=0.125", "--currency=usd")
	m = load().Providers[provider].Models[id]
	if m.PowerWatts != 85 || m.EnergyPriceKWh != 0.3 || m.EnergyJPerToken != 0.125 || m.Currency != "USD" {
		t.Fatalf("energy patch did not persist: %+v", m)
	}
	run("energy", "energy cleared: "+ref, "--provider="+provider, "--model="+id, "--clear")
	m = load().Providers[provider].Models[id]
	if m.PowerWatts != 0 || m.EnergyPriceKWh != 0 || m.EnergyJPerToken != 0 || m.Currency != "USD" || m.InputCost != 1 {
		t.Fatalf("energy clear changed the wrong fields: %+v", m)
	}

	run("add", "model saved: "+provider+"/keep", "--provider="+provider, "--model=keep")
	run("remove", "model removed: "+ref, "--provider="+provider, "--model="+id)
	p = load().Providers[provider]
	if _, exists := p.Models[id]; exists || len(p.Models) != 1 {
		t.Fatalf("model removal did not isolate the literal key: %v", p.Models)
	}
	if _, exists := p.Models["keep"]; !exists {
		t.Fatal("model removal lost its sibling")
	}
	run("remove", "provider removed: "+provider, "--provider="+provider)
	cfg = load()
	if _, exists := cfg.Providers[provider]; exists || cfg.DefaultModel != "anchor/default" || len(cfg.Providers) != 1 {
		t.Fatalf("provider removal changed the wrong entry: %v", cfg.ProviderNames())
	}
	if got := readTestFile(t, settings); got != settingsBefore {
		t.Fatalf("models actions rewrote settings: %q", got)
	}
}

func TestModelActionsRejectInvalidRequestsWithoutWrites(t *testing.T) {
	src, dir := newTestMenuSource(t)
	out, err := src.RunActionArgs("models:add", []string{"--provider=local", "--model=base", "--api=ollama"})
	if err != nil || out != "model saved: local/base" {
		t.Fatalf("seed models = %q, %v", out, err)
	}
	path := filepath.Join(dir, ModelsFileName)
	before := readTestFile(t, path)
	for _, tc := range []struct {
		name, op, want string
		args           []string
	}{
		{"positional", "add", "unexpected argument", []string{"local"}},
		{"after separator", "add", "unexpected argument", []string{"--", "local"}},
		{"missing flag value", "add", "--provider requires a value", []string{"--provider"}},
		{"missing provider", "add", "--provider is required", []string{"--model=base"}},
		{"missing model", "edit", "--model is required", []string{"--provider=local"}},
		{"unknown provider", "edit", "unknown provider", []string{"--provider=missing", "--model=base"}},
		{"unknown model", "edit", "unknown model", []string{"--provider=local", "--model=missing"}},
		{"default provider", "remove", "default model provider", []string{"--provider=local"}},
		{"default model", "remove", "default model", []string{"--provider=local", "--model=base"}},
		{"energy target", "energy", "--provider and --model are required", []string{"--provider=local"}},
		{"calibration", "calibrate", "runtime benchmark context", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertBoundaryActionError(t, src, "models:"+tc.op, tc.want, tc.args...)
			if got := readTestFile(t, path); got != before {
				t.Fatal("rejected action rewrote models")
			}
		})
	}
	for op, flags := range map[string][]string{
		"edit":   {"headers", "context-window", "max-tokens", "thinking", "tools", "input-cost", "output-cost", "cache-read-cost", "cache-write-cost", "power-watts", "energy-price-kwh", "energy-j-per-token", "tls-insecure", "provider-tls-insecure"},
		"energy": {"power-watts", "energy-price-kwh", "energy-j-per-token"},
	} {
		for _, flag := range flags {
			t.Run(op+"/"+flag, func(t *testing.T) {
				want := flag
				if flag == "headers" {
					want = "key=value"
				}
				assertBoundaryActionError(t, src, "models:"+op, want, "--provider=local", "--model=base", "--"+flag+"=invalid")
				if got := readTestFile(t, path); got != before {
					t.Fatal("invalid option rewrote models")
				}
			})
		}
	}
}

func assertBoundaryActionError(t *testing.T, src *MenuSource, action, want string, args ...string) {
	t.Helper()
	if out, err := src.RunActionArgs(action, args); out != "" || err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s = %q, %v; want no output and error containing %q", action, out, err, want)
	}
}

// EOF: "models_boundary_test.go"
