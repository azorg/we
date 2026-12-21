// File: "pricing.go"

package cmd

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

func pricingFromModel(m config.Model) core.Pricing {
	return core.Pricing{
		InputCost:       m.InputCost,
		OutputCost:      m.OutputCost,
		CacheReadCost:   m.CacheReadCost,
		CacheWriteCost:  m.CacheWriteCost,
		Currency:        m.Currency,
		PowerWatts:      m.PowerWatts,
		EnergyPriceKWh:  m.EnergyPriceKWh,
		EnergyJPerToken: m.EnergyJPerToken,
	}
}

// usageJSON returns the machine-readable usage block including cost fields.
func usageJSON(u core.Usage) map[string]any {
	out := map[string]any{
		"input_tokens":   u.InputTokens,
		"output_tokens":  u.OutputTokens,
		"total_tokens":   u.TotalTokens,
		"request_bytes":  u.RequestBytes,
		"response_bytes": u.ResponseBytes,
		"duration_ms":    u.DurationMs,
		"energy_kwh":     u.EnergyKWh,
		"cost":           u.Cost,
		"cost_known":     u.CostKnown,
		"currency":       u.Currency,
	}
	return out
}

// EOF: "pricing.go"
