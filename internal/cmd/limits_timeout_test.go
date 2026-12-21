// File: "limits_timeout_test.go"

package cmd

import (
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

func TestNewProviderClientWiresTimeoutBudgets(t *testing.T) {
	cfg := config.Config{
		Timeout: config.TimeoutConfig{RequestMs: 1500, ConnectMs: 200, IdleMs: 300},
	}
	c, err := newProviderClient(cfg, llm.ProviderSpec{API: llm.APIOpenAICompletions, APIKey: "k"}, "m1")
	if err != nil {
		t.Fatalf("newProviderClient: %v", err)
	}
	rc, ok := c.(*llm.RetryClient)
	if !ok {
		t.Fatalf("client type = %T", c)
	}
	oc, ok := rc.Inner.(*llm.OpenAIClient)
	if !ok {
		t.Fatalf("inner type = %T", rc.Inner)
	}
	if oc.HTTPClient == nil || oc.HTTPClient.Timeout != 1500*time.Millisecond {
		t.Fatalf("request timeout not applied: %+v", oc.HTTPClient)
	}
	if oc.ConnectTimeout != 200*time.Millisecond {
		t.Fatalf("connect timeout = %v", oc.ConnectTimeout)
	}
	if oc.IdleTimeout != 300*time.Millisecond {
		t.Fatalf("idle timeout = %v", oc.IdleTimeout)
	}

	defaults, err := newProviderClient(config.Config{}, llm.ProviderSpec{API: llm.APIOpenAICompletions, APIKey: "k"}, "m1")
	if err != nil {
		t.Fatalf("newProviderClient defaults: %v", err)
	}
	doc := defaults.(*llm.RetryClient).Inner.(*llm.OpenAIClient)
	if doc.HTTPClient == nil || doc.HTTPClient.Timeout != time.Duration(config.DefaultLLMTimeoutSeconds)*time.Second {
		t.Fatalf("default request timeout = %+v", doc.HTTPClient)
	}
	if doc.ConnectTimeout != 0 || doc.IdleTimeout != 0 {
		t.Fatalf("unexpected default connect/idle budgets: %v/%v", doc.ConnectTimeout, doc.IdleTimeout)
	}
}

// EOF: "limits_timeout_test.go"
