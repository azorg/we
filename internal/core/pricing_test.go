// File: "pricing_test.go"

package core

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

type usageClient struct{ usage map[string]any }

func (c usageClient) Messages(_ context.Context, _ llm.Request) (*llm.Response, error) {
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}, Usage: c.usage}, nil
}

func TestCostAccountingTokensAPI(t *testing.T) {
	c := usageClient{usage: map[string]any{"input_tokens": 1000, "output_tokens": 500, "cache_read_input_tokens": 200}}
	res, err := Run(context.Background(), Options{
		WorkDir: t.TempDir(), Model: "m", Client: c,
		Pricing: Pricing{InputCost: 3, OutputCost: 15, CacheReadCost: 0.3, Currency: "USD"},
	}, "hi")
	if err != nil {
		t.Fatal(err)
	}
	want := (1000*3.0 + 200*0.3 + 500*15.0) / 1e6
	if !res.Usage.CostKnown || math.Abs(res.Usage.Cost-want) > 1e-12 || res.Usage.Currency != "USD" {
		t.Fatalf("cost = %+v want %.9f", res.Usage, want)
	}
	if res.Usage.DurationMs < 0 {
		t.Errorf("duration_ms = %d", res.Usage.DurationMs)
	}
	if res.Usage.EnergyKWh != 0 {
		t.Errorf("unexpected energy = %v", res.Usage.EnergyKWh)
	}
}

func TestCostAccountingOpenAICachedAndEnergy(t *testing.T) {
	raw := map[string]any{
		"prompt_tokens": 1000, "completion_tokens": 500,
		"prompt_tokens_details": map[string]any{"cached_tokens": 200},
	}
	u := accountCost(Usage{}, Pricing{InputCost: 1, OutputCost: 2, CacheReadCost: 0.1}, raw, 2*time.Second)
	want := (800*1.0 + 200*0.1 + 500*2.0) / 1e6
	if !u.CostKnown || math.Abs(u.Cost-want) > 1e-12 {
		t.Fatalf("openai cached cost = %v want %v", u.Cost, want)
	}
	// Local energy: 1000W for 36s = 0.01 kWh; 0.2 per kWh = 0.002.
	e := accountCost(Usage{}, Pricing{PowerWatts: 1000, EnergyPriceKWh: 0.2, Currency: "EUR"}, nil, 36*time.Second)
	if !e.CostKnown || math.Abs(e.EnergyKWh-0.01) > 1e-12 || math.Abs(e.Cost-0.002) > 1e-12 || e.Currency != "EUR" {
		t.Fatalf("energy accounting = %+v", e)
	}
	// No configured pricing stays unknown.
	unk := accountCost(Usage{}, Pricing{}, nil, time.Second)
	if unk.CostKnown || unk.Cost != 0 {
		t.Fatalf("unknown pricing = %+v", unk)
	}
}

// EOF: "pricing_test.go"
