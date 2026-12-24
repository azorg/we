// File: "availability_test.go"

package tools

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

// TestRegistryAvailabilityFilterFollowsSwitch covers the per-call tool set of
// a registry bound to a mutable switch (TD-014): names, lookups and execution
// all reflect the current switch state, and a disabled tool fails closed with
// a clear error instead of "unknown tool".
func TestRegistryAvailabilityFilterFollowsSwitch(t *testing.T) {
	sw := NewWebToolsSwitch(false)
	reg := NewBuiltins()
	reg.SetAvailability(func(name string) (bool, string) {
		for _, optional := range OptionalBuiltinNames() {
			if optional == name {
				if sw.Enabled() {
					return true, ""
				}
				return false, "web tools are off; use /web on"
			}
		}
		return true, ""
	})
	ctx := context.Background()
	dir := t.TempDir()

	assertWeb := func(want bool, step string) {
		t.Helper()
		names := strings.Join(reg.SortedNames(), ",")
		hasWeb := strings.Contains(names, WebSearchToolName) && strings.Contains(names, WebFetchToolName)
		if hasWeb != want {
			t.Fatalf("%s: SortedNames = %s, web tools present = %v, want %v", step, names, hasWeb, want)
		}
		_, ok := reg.Get(WebSearchToolName)
		if ok != want {
			t.Fatalf("%s: Get(%s) ok = %v, want %v", step, WebSearchToolName, ok, want)
		}
	}
	assertWeb(false, "initial off")
	if _, ok := reg.Get("read"); !ok {
		t.Fatal("static tool read must stay available")
	}
	res, err := reg.Execute(ctx, dir, WebSearchToolName, json.RawMessage(`{"query":"x"}`))
	if err != nil {
		t.Fatalf("execute disabled web_search: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "tool disabled: web_search") ||
		!strings.Contains(res.Output, "web tools are off") {
		t.Fatalf("disabled web_search = %+v, want fail-closed tool disabled error", res)
	}

	sw.Set(true)
	assertWeb(true, "after switch on")

	sw.Set(false)
	assertWeb(false, "after switch off")
	if reason := reg.DisabledReason(WebSearchToolName); reason == "" {
		t.Fatal("DisabledReason for disabled web_search is empty")
	}
	if reason := reg.DisabledReason("missing"); reason != "" {
		t.Fatalf("DisabledReason for unregistered tool = %q, want empty", reason)
	}
	if reason := reg.DisabledReason("read"); reason != "" {
		t.Fatalf("DisabledReason for read = %q, want empty", reason)
	}
	// A registry without a filter keeps every registered tool.
	plain := NewBuiltins()
	if _, ok := plain.Get(WebSearchToolName); !ok {
		t.Fatal("registry without filter lost web_search")
	}
}

// TestRegistryAvailabilityFilterRaceFree toggles the switch from one goroutine
// while readers evaluate names and execute tools; -race must stay clean.
func TestRegistryAvailabilityFilterRaceFree(t *testing.T) {
	sw := NewWebToolsSwitch(false)
	reg := NewBuiltins()
	reg.SetAvailability(func(name string) (bool, string) {
		for _, optional := range OptionalBuiltinNames() {
			if optional == name {
				if sw.Enabled() {
					return true, ""
				}
				return false, "web tools are off; use /web on"
			}
		}
		return true, ""
	})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			sw.Set(i%2 == 0)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			_ = reg.SortedNames()
			_, _ = reg.Get(WebSearchToolName)
			_ = reg.DisabledReason(WebFetchToolName)
		}
	}()
	wg.Wait()
}

// TestWebToolsSwitchContext checks that a mutable switch carried by the
// context wins over the static WithWebTools value and that the executor sees
// later toggles through the same context (TD-014).
func TestWebToolsSwitchContext(t *testing.T) {
	var nilCtx context.Context
	if WebToolsEnabled(nilCtx) {
		t.Fatal("nil context must report web tools disabled")
	}
	if WebToolsSwitchFrom(context.Background()) != nil {
		t.Fatal("plain context must carry no switch")
	}
	sw := NewWebToolsSwitch(true)
	ctx := WithWebToolsSwitch(WithWebTools(context.Background(), false), sw)
	if !WebToolsEnabled(ctx) {
		t.Fatal("switch on must win over static false")
	}
	if got := WebToolsSwitchFrom(ctx); got != sw {
		t.Fatal("WebToolsSwitchFrom did not return the attached switch")
	}
	sw.Set(false)
	if WebToolsEnabled(ctx) {
		t.Fatal("switch off must be visible through the same context")
	}
	sw.Set(true)
	if !WebToolsEnabled(ctx) {
		t.Fatal("switch on must be visible through the same context")
	}
}

// EOF: "availability_test.go"
