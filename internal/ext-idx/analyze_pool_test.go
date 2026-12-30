// File: "analyze_pool_test.go"

package idxlua

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

// TestEmbeddedAnalyzerStateIsolation checks that an embedded analyzer returns
// the same replies whether its states are reused or fresh.
func TestEmbeddedAnalyzerStateIsolation(t *testing.T) {
	for _, tc := range []struct {
		language, source string
		create           func() (*Script, error)
	}{
		{"bash", "example() { :; }\nif true; then\n", NewBash},
		{"c", "static int probe(void) { return 0; }\n", func() (*Script, error) { return NewCFamily("c") }},
		{"cpp", "template <typename T> T probe(T v) { return v; }\n", func() (*Script, error) { return NewCFamily("cpp") }},
		{"csharp", "class Probe { void Run() {} }\n", NewCSharp},
		{"js", "function probe() { return 1; }\n", NewJavaScript},
		{"ts", "interface Probe { value: number }\n", NewTypeScript},
		{"lua", "function probe() return 1 end\n", NewLua},
		{"python", "def probe():\n    return 1\n", NewPython},
		{"rust", "fn probe() -> i32 { 1 }\n", NewRust},
	} {
		t.Run(tc.language, func(t *testing.T) {
			script, err := tc.create()
			if err != nil {
				t.Fatal(err)
			}
			fresh, err := tc.create()
			if err != nil {
				t.Fatal(err)
			}
			var want []byte
			for i := 0; i < 3; i++ {
				raw, err := script.Analyze(t.Context(), tc.source)
				if err != nil {
					t.Fatalf("call %d: %v", i, err)
				}
				if i == 0 {
					want = raw
					continue
				}
				if string(raw) != string(want) {
					t.Fatalf("call %d differs: %s vs %s", i, raw, want)
				}
			}
			// A fresh analyzer returns the same reply.
			raw, err := fresh.Analyze(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != string(want) {
				t.Fatalf("fresh differs: %s vs %s", raw, want)
			}
			// A partial reply discards the state: the next call is unaffected.
			if _, err := script.Analyze(t.Context(), "unfinished() { :; }\nclass {"); err != nil {
				t.Fatal(err)
			}
			raw, err = script.Analyze(t.Context(), tc.source)
			if err != nil || string(raw) != string(want) {
				t.Fatalf("after partial: %s, %v", raw, err)
			}
			// A failed call discards the state.
			if _, err := script.Analyze(t.Context(), "bad\x00text"); err == nil {
				t.Fatal("accepted invalid input")
			}
			raw, err = script.Analyze(t.Context(), tc.source)
			if err != nil || string(raw) != string(want) {
				t.Fatalf("after failure: %s, %v", raw, err)
			}
		})
	}
}

// TestEmbeddedAnalyzerPoolDiscard checks the pool contract for errors, limits
// and cancellation, and that clean calls return their state to the pool.
func TestEmbeddedAnalyzerPoolDiscard(t *testing.T) {
	clean, err := loadEmbedded(poolProbeSource, "idx-probe.lua", "probe")
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := clean.Analyze(t.Context(), "ok"); err != nil || !strings.Contains(string(raw), `"complete"`) {
		t.Fatalf("ok: %s, %v", raw, err)
	}
	if got := len(clean.free); got != 1 {
		t.Fatalf("clean call returned %d idle states, want 1", got)
	}
	// A clean call reuses the idle state.
	if _, err := clean.Analyze(t.Context(), "ok"); err != nil {
		t.Fatal(err)
	}
	if got := len(clean.free); got != 1 {
		t.Fatalf("reused state left %d idle states, want 1", got)
	}
	// A limit error discards the state and is not carried to the next call.
	if _, err := clean.Analyze(t.Context(), "fail"); err == nil || !strings.Contains(err.Error(), "row count limit") {
		t.Fatalf("limit: %v", err)
	}
	if got := len(clean.free); got != 0 {
		t.Fatalf("failed call kept %d idle states, want 0", got)
	}
	if raw, err := clean.Analyze(t.Context(), "ok"); err != nil || !strings.Contains(string(raw), `"complete"`) {
		t.Fatalf("after limit: %s, %v", raw, err)
	}
	if got := len(clean.free); got != 1 {
		t.Fatalf("next clean call returned %d idle states, want 1", got)
	}
	// A partial reply discards the state.
	if raw, err := clean.Analyze(t.Context(), "partial"); err != nil || !strings.Contains(string(raw), `"partial"`) {
		t.Fatalf("partial: %s, %v", raw, err)
	}
	if got := len(clean.free); got != 0 {
		t.Fatalf("partial call kept %d idle states, want 0", got)
	}
	// Cancellation discards the state.
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		cancel()
	}()
	_, err = clean.Analyze(ctx, "cancel")
	<-done
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if got := len(clean.free); got != 0 {
		t.Fatalf("cancelled call kept %d idle states, want 0", got)
	}
	// A legacy chunk (no descriptor) never pools its state.
	legacy, err := compile(`return function(src, max) return "complete", {} end`, "test-legacy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Analyze(t.Context(), "ok"); err != nil {
		t.Fatal(err)
	}
	if got := len(legacy.free); got != 0 {
		t.Fatalf("legacy chunk pooled %d states, want 0", got)
	}
}

// TestEmbeddedAnalyzerPoolConcurrent checks concurrent calls share the pool
// without mixing replies.
func TestEmbeddedAnalyzerPoolConcurrent(t *testing.T) {
	script, err := NewBash()
	if err != nil {
		t.Fatal(err)
	}
	sources := []string{"a() { :; }\n", "b() { :; }\nc() { :; }\n", "d() { :; }\n"}
	want := make([]string, len(sources))
	for i, src := range sources {
		raw, err := script.Analyze(t.Context(), src)
		if err != nil {
			t.Fatal(err)
		}
		want[i] = string(raw)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				k := (g + i) % len(sources)
				raw, err := script.Analyze(t.Context(), sources[k])
				if err != nil {
					t.Errorf("call %d: %v", i, err)
					return
				}
				if string(raw) != want[k] {
					t.Errorf("call %d differs: %s vs %s", k, raw, want[k])
					return
				}
			}
		}(g)
	}
	wg.Wait()
	if got := len(script.free); got > maxIdleAnalyzerRuns {
		t.Fatalf("pool holds %d states, want at most %d", got, maxIdleAnalyzerRuns)
	}
}

const poolProbeSource = `local function analyze(language, src, max_rows)
  local rows = {}
  rows[1] = {"func", "Probe", "", 1, 1}
  if src == "fail" then error("limit:rows") end
  if src == "cancel" then while true do end end
  if src == "partial" then return "partial", rows end
  return "complete", rows
end

return {
  contract = 1,
  id = "probe",
  version = 1,
  languages = {
    probe = {
      extensions = { "probe" },
      kinds = { "func" },
    },
  },
  analyze = analyze,
}
`

// EOF: "analyze_pool_test.go"
