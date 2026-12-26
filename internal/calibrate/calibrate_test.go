// File: "calibrate_test.go"

package calibrate

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
)

func writeCalibrateConfig(t *testing.T, dir, baseURL string) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"local": {
			API: "openai-completions", BaseURL: baseURL,
			Models: map[string]config.Model{"q": {Name: "Q", ContextWindow: 8192, MaxTokens: 512}},
		},
	}
	cfg.DefaultModel = "local/q"
	svc := &config.Service{Dir: dir}
	if _, err := svc.Update(func(c *config.Config) error {
		c.Providers = cfg.Providers
		c.DefaultModel = cfg.DefaultModel
		return nil
	}); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	return cfg
}

func openAIMock(t *testing.T, handler func(body string) (content string, usage map[string]any)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		body := ""
		if len(req.Messages) > 0 {
			body = req.Messages[0].Content
		}
		content, usage := handler(body)
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"id": "mock", "model": "q",
			"choices": []map[string]any{{
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
			"usage": usage,
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
}

func TestNeedlePromptDeterministic(t *testing.T) {
	a := NeedlePrompt(256)
	b := NeedlePrompt(256)
	if a != b {
		t.Fatalf("NeedlePrompt is not deterministic")
	}
	if !strings.Contains(a, NeedleCode) {
		t.Fatalf("NeedlePrompt missing code")
	}
	if !strings.Contains(a, "--- BEGIN TEXT ---") || !strings.Contains(a, "--- END TEXT ---") {
		t.Fatalf("NeedlePrompt missing delimiters")
	}
}

func TestRunSavesMedianEnergyJPerToken(t *testing.T) {
	dir := t.TempDir()
	var calls int
	srv := openAIMock(t, func(body string) (string, map[string]any) {
		calls++
		if !strings.Contains(body, NeedleCode) {
			t.Errorf("prompt missing needle code")
		}
		time.Sleep(2 * time.Millisecond)
		return " " + NeedleCode + "\n", map[string]any{
			"prompt_tokens": 100, "completion_tokens": 20, "total_tokens": 120,
		}
	})
	defer srv.Close()
	cfg := writeCalibrateConfig(t, dir, srv.URL+"/v1")
	resolved, err := cfg.Resolve("local/q")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), Options{
		Cfg: cfg, Resolved: resolved, Dir: dir,
		PowerWatts: 100, PowerWattsSet: true,
		EnergyPriceKWh: 0.2, EnergyPriceKWhSet: true,
		Currency: "usd", ContextTokens: 128, Runs: 3, Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 3 || len(res.RunResults) != 3 {
		t.Fatalf("calls=%d results=%d", calls, len(res.RunResults))
	}
	if res.EnergyJPerToken <= 0 || math.IsNaN(res.EnergyJPerToken) || math.IsInf(res.EnergyJPerToken, 0) {
		t.Fatalf("energy-j-per-token = %v", res.EnergyJPerToken)
	}
	if !res.CostKnown || res.Currency != "USD" || res.EstCostPer1M <= 0 {
		t.Fatalf("result cost fields = %+v", res)
	}
	if res.KWhPer1M <= 0 || math.Abs(res.KWhPer1M-res.EnergyJPerToken*1e6/3_600_000) > 1e-12 {
		t.Fatalf("kwh-per-1m = %v", res.KWhPer1M)
	}
	loaded, err := config.Load(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m := loaded.Providers["local"].Models["q"]
	if m.EnergyJPerToken != res.EnergyJPerToken || m.EnergyPriceKWh != 0.2 || m.Currency != "USD" || m.PowerWatts != 0 {
		t.Fatalf("saved model = %+v, want energy-j-per-token=%v", m, res.EnergyJPerToken)
	}
}

func TestRunRejectsMissingNeedleAndUsage(t *testing.T) {
	dir := t.TempDir()
	srv := openAIMock(t, func(string) (string, map[string]any) {
		return "wrong answer", map[string]any{"prompt_tokens": 10, "completion_tokens": 2, "total_tokens": 12}
	})
	defer srv.Close()
	cfg := writeCalibrateConfig(t, dir, srv.URL+"/v1")
	resolved, _ := cfg.Resolve("local/q")
	if _, err := Run(context.Background(), Options{
		Cfg: cfg, Resolved: resolved, Dir: dir,
		PowerWatts: 100, PowerWattsSet: true, ContextTokens: 128, Runs: 1, Timeout: 5 * time.Second,
	}); err == nil || !strings.Contains(err.Error(), "hidden code") {
		t.Fatalf("missing needle err = %v", err)
	}
	srv2 := openAIMock(t, func(string) (string, map[string]any) {
		return NeedleCode, nil
	})
	defer srv2.Close()
	cfg2 := writeCalibrateConfig(t, t.TempDir(), srv2.URL+"/v1")
	resolved2, _ := cfg2.Resolve("local/q")
	dir2 := t.TempDir()
	if _, err := Run(context.Background(), Options{
		Cfg: cfg2, Resolved: resolved2, Dir: dir2,
		PowerWatts: 100, PowerWattsSet: true, ContextTokens: 128, Runs: 1, Timeout: 5 * time.Second,
	}); err == nil || !strings.Contains(err.Error(), "token usage") {
		t.Fatalf("missing usage err = %v", err)
	}
}

func TestRunValidationErrors(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"local": {API: "openai-completions", BaseURL: "http://127.0.0.1:1/v1", Models: map[string]config.Model{
			"q": {ContextWindow: 1000, MaxTokens: 512},
		}},
	}
	cfg.DefaultModel = "local/q"
	resolved, err := cfg.Resolve("local/q")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		opts Options
		want string
	}{
		{"missing power", Options{Resolved: resolved, Dir: dir, ContextTokens: 128, Runs: 1}, "power-watts"},
		{"negative power", Options{Resolved: resolved, Dir: dir, PowerWatts: -1, PowerWattsSet: true, ContextTokens: 128, Runs: 1}, "power-watts"},
		{"bad benchmark", Options{Resolved: resolved, Dir: dir, PowerWatts: 100, PowerWattsSet: true, Benchmark: "other", ContextTokens: 128, Runs: 1}, "unsupported benchmark"},
		{"bad runs", Options{Resolved: resolved, Dir: dir, PowerWatts: 100, PowerWattsSet: true, ContextTokens: 128, Runs: MaxRuns + 1}, "runs"},
		{"context overflow", Options{Resolved: resolved, Dir: dir, PowerWatts: 100, PowerWattsSet: true, ContextTokens: 900, Runs: 1}, "context-window"},
		{"bad currency", Options{Resolved: resolved, Dir: dir, PowerWatts: 100, PowerWattsSet: true, Currency: "US D", ContextTokens: 128, Runs: 1}, "currency"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Run(context.Background(), tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}
	if got := median([]float64{3, 1, 2}); got != 2 {
		t.Fatalf("median odd = %v", got)
	}
	if got := median([]float64{4, 1, 3, 2}); got != 2.5 {
		t.Fatalf("median even = %v", got)
	}
	if got := median(nil); got != 0 {
		t.Fatalf("median empty = %v", got)
	}
}

// EOF: "calibrate_test.go"
