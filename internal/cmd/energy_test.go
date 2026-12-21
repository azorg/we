// File: "energy_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azorg/we/internal/calibrate"
	"github.com/azorg/we/internal/config"
)

func TestModelPricingAndEnergyFlags(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "config", "models", "provider", "add", "local", "--api", "openai-completions", "--base-url", "http://127.0.0.1:18030/v1")
	if code != 0 {
		t.Fatalf("provider add code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "local", "qwen4",
		"--name", "Qwen", "--context-window", "131072", "--max-tokens", "32768",
		"--input-cost", "0.30", "--output-cost", "1.20", "--cache-read-cost", "0.006",
		"--power-watts", "220", "--energy-price-kwh", "0.15", "--energy-j-per-token", "4.2",
		"--currency", "usd")
	if code != 0 {
		t.Fatalf("model add code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["local"].Models["qwen4"]
	if m.InputCost != 0.30 || m.OutputCost != 1.20 || m.CacheReadCost != 0.006 ||
		m.PowerWatts != 220 || m.EnergyPriceKWh != 0.15 || m.EnergyJPerToken != 4.2 || m.Currency != "USD" {
		t.Fatalf("model after add = %+v", m)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "edit", "local", "qwen4", "--energy-j-per-token", "3.5", "--currency", "EUR")
	if code != 0 {
		t.Fatalf("model edit code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m = cfg.Providers["local"].Models["qwen4"]
	if m.EnergyJPerToken != 3.5 || m.Currency != "EUR" || m.InputCost != 0.30 {
		t.Fatalf("model after edit = %+v", m)
	}
	// Invalid values fail closed.
	code, _, _ = runMainWithIO(t, "", "config", "models", "model", "edit", "local", "qwen4", "--power-watts", "-1")
	if code == 0 {
		t.Fatalf("negative power-watts accepted")
	}
	// Wizard accepts pricing/energy flags.
	code, out, errOut = runMainWithIO(t, "", "config", "models", "add", "--provider", "cloud", "--api", "openai-completions", "--base-url", "https://example.invalid/v1", "--model", "m", "--input-cost", "0.3", "--output-cost", "1.2", "--currency", "usd", "--no-default")
	if code != 0 {
		t.Fatalf("wizard pricing code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	wm := cfg.Providers["cloud"].Models["m"]
	if wm.InputCost != 0.3 || wm.OutputCost != 1.2 || wm.Currency != "USD" {
		t.Fatalf("wizard model pricing = %+v", wm)
	}
}

func TestModelsEnergyCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, _, errOut := runMainWithIO(t, "", "config", "models", "provider", "add", "local", "--api", "openai-completions", "--base-url", "http://127.0.0.1:18030/v1")
	if code != 0 {
		t.Fatalf("provider add: %s", errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "local", "q", "--name", "Q")
	if code != 0 {
		t.Fatalf("model add: %s", errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "config", "models", "energy", "local/q", "--power-watts", "220", "--energy-price-kwh", "0.15", "--currency", "usd", "--json")
	if code != 0 {
		t.Fatalf("energy set code=%d out=%q err=%q", code, out, errOut)
	}
	var view energyView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("energy json: %v out=%q", err, out)
	}
	if view.Ref != "local/q" || view.PowerWatts != 220 || view.EnergyPriceKWh != 0.15 || view.Currency != "USD" || view.Method != "power-duration" {
		t.Fatalf("energy view = %+v", view)
	}
	code, out, _ = runMainWithIO(t, "", "config", "models", "energy", "local/q", "--energy-j-per-token", "4.2")
	if code != 0 || !strings.Contains(out, "energy-j-per-token: 4.2") || !strings.Contains(out, "method: j-per-token") {
		t.Fatalf("energy show code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "models", "energy", "local/q", "--clear", "--json")
	if code != 0 {
		t.Fatalf("energy clear code=%d out=%q", code, out)
	}
	var cleared energyView
	if err := json.Unmarshal([]byte(out), &cleared); err != nil {
		t.Fatal(err)
	}
	if cleared.PowerWatts != 0 || cleared.EnergyPriceKWh != 0 || cleared.EnergyJPerToken != 0 || cleared.Method != "unset" {
		t.Fatalf("energy after clear = %+v", cleared)
	}
	code, _, _ = runMainWithIO(t, "", "config", "models", "energy", "local/q", "--clear", "--power-watts", "1")
	if code != 2 {
		t.Fatalf("clear+set code=%d want 2", code)
	}
	code, _, _ = runMainWithIO(t, "", "config", "models", "energy", "missing/q")
	if code == 0 {
		t.Fatalf("unknown model accepted")
	}
}

func TestModelsCalibrateCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) == 0 || !strings.Contains(req.Messages[0].Content, calibrate.NeedleCode) {
			http.Error(w, "missing needle", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "mock", "model": "q",
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": calibrate.NeedleCode}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 50, "completion_tokens": 10, "total_tokens": 60},
		})
	}))
	defer srv.Close()
	code, _, errOut := runMainWithIO(t, "", "config", "models", "provider", "add", "local", "--api", "openai-completions", "--base-url", srv.URL+"/v1")
	if code != 0 {
		t.Fatalf("provider add: %s", errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "local", "q", "--context-window", "8192", "--max-tokens", "512", "--power-watts", "220", "--energy-price-kwh", "0.15", "--currency", "USD")
	if code != 0 {
		t.Fatalf("model add: %s", errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "config", "models", "calibrate", "local/q", "--context-tokens", "128", "--runs", "1", "--json")
	if code != 0 {
		t.Fatalf("calibrate code=%d out=%q err=%q", code, out, errOut)
	}
	var res calibrate.Result
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("calibrate json: %v out=%q", err, out)
	}
	if res.Ref != "local/q" || res.Runs != 1 || res.EnergyJPerToken <= 0 || res.PowerWatts != 220 || !res.CostKnown {
		t.Fatalf("calibrate result = %+v", res)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["local"].Models["q"]
	if m.EnergyJPerToken != res.EnergyJPerToken || m.PowerWatts != 220 || m.EnergyPriceKWh != 0.15 {
		t.Fatalf("saved model = %+v result=%+v", m, res)
	}
	// Missing power on a model and missing --power-watts fails closed.
	code, _, _ = runMainWithIO(t, "", "config", "models", "model", "add", "local", "nopower", "--context-window", "8192", "--max-tokens", "512")
	if code != 0 {
		t.Fatalf("model nopower add failed")
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "calibrate", "local/nopower", "--context-tokens", "128", "--runs", "1")
	if code == 0 || !strings.Contains(errOut, "power-watts") {
		t.Fatalf("calibrate without power code=%d err=%q", code, errOut)
	}
}
