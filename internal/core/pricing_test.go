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

func TestCostAccountingEnergyJPerTokenPrecedence(t *testing.T) {
	raw := map[string]any{
		"prompt_tokens": 1000, "completion_tokens": 500,
		"prompt_tokens_details": map[string]any{"cached_tokens": 200},
	}
	p := Pricing{EnergyJPerToken: 2, PowerWatts: 1000, EnergyPriceKWh: 0.5, Currency: "USD"}
	u := accountCost(Usage{}, p, raw, 10*time.Second)
	// total tokens = prompt 1000 + completion 500 = 1500; J/token wins over power*duration.
	wantKWh := 1500.0 * 2 / 3_600_000
	wantCost := wantKWh * 0.5
	if !u.CostKnown || math.Abs(u.EnergyKWh-wantKWh) > 1e-15 || math.Abs(u.Cost-wantCost) > 1e-15 || u.Currency != "USD" {
		t.Fatalf("j/token accounting = %+v want kWh=%g cost=%g", u, wantKWh, wantCost)
	}
	// Anthropic-style usage excludes cached tokens from input_tokens.
	anth := map[string]any{
		"input_tokens": 1000, "output_tokens": 500,
		"cache_read_input_tokens": 200, "cache_creation_input_tokens": 100,
	}
	a := accountCost(Usage{}, Pricing{EnergyJPerToken: 2, EnergyPriceKWh: 0.5, Currency: "USD"}, anth, time.Second)
	wantAnthKWh := 1800.0 * 2 / 3_600_000
	if math.Abs(a.EnergyKWh-wantAnthKWh) > 1e-15 || math.Abs(a.Cost-wantAnthKWh*0.5) > 1e-15 {
		t.Fatalf("anthropic j/token accounting = %+v want kWh=%g", a, wantAnthKWh)
	}
	// Energy without a price is still reported, but cost stays unknown.
	noPrice := accountCost(Usage{}, Pricing{EnergyJPerToken: 2, Currency: "EUR"}, raw, time.Second)
	if noPrice.CostKnown || noPrice.Cost != 0 || math.Abs(noPrice.EnergyKWh-wantKWh) > 1e-15 || noPrice.Currency != "EUR" {
		t.Fatalf("energy without price = %+v", noPrice)
	}
	// Token cost and energy cost are additive.
	both := accountCost(Usage{}, Pricing{InputCost: 1, OutputCost: 2, EnergyJPerToken: 1, EnergyPriceKWh: 0.2, Currency: "USD"}, raw, time.Second)
	wantTokens := (800*1.0 + 500*2.0) / 1e6
	wantEnergy := (1500.0 * 1 / 3_600_000) * 0.2
	if !both.CostKnown || math.Abs(both.Cost-(wantTokens+wantEnergy)) > 1e-12 {
		t.Fatalf("combined cost = %+v want %g", both, wantTokens+wantEnergy)
	}
	// Energy with only power and no price is reported without cost.
	pwr := accountCost(Usage{}, Pricing{PowerWatts: 1000, Currency: "USD"}, nil, 36*time.Second)
	if pwr.CostKnown || math.Abs(pwr.EnergyKWh-0.01) > 1e-12 {
		t.Fatalf("power energy without price = %+v", pwr)
	}
}

// EOF: "pricing_test.go"
