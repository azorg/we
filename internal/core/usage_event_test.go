// File: "usage_event_test.go"

package core

import (
	"context"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestAgentEmitsUsageEventPerProviderCall(t *testing.T) {
	fc := &fakeClient{responses: []*llm.Response{{
		Content: []llm.ContentBlock{{Type: "text", Text: "ok"}},
		Usage:   map[string]any{"input_tokens": 1000, "output_tokens": 500, "total_tokens": 1500},
	}}}
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir: t.TempDir(), Model: "m1", Client: fc,
		Pricing: Pricing{InputCost: 1, OutputCost: 2, Currency: "USD"},
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "hi")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Usage.TotalTokens != 1500 || !res.Usage.CostKnown {
		t.Fatalf("result usage = %+v", res.Usage)
	}
	var usageEvents []Event
	for _, ev := range events {
		if ev.Type == EventUsage {
			usageEvents = append(usageEvents, ev)
		}
	}
	if len(usageEvents) != 1 {
		t.Fatalf("usage events = %d, want 1: %+v", len(usageEvents), events)
	}
	ev := usageEvents[0]
	if !ev.Usage.CostKnown || ev.Usage.TotalTokens != 1500 || ev.Usage.Cost != 0.002 {
		t.Fatalf("usage event = %+v, want cost 0.002", ev.Usage)
	}
}

// EOF: "usage_event_test.go"
