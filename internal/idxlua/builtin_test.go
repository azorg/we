// File: "builtin_test.go"

package idxlua

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

func decodeBuiltinReply(t *testing.T, raw []byte) (string, int) {
	t.Helper()
	var reply struct {
		Version int      `json:"version"`
		Status  string   `json:"status"`
		Rows    [][5]any `json:"rows"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Version != 1 || reply.Rows == nil {
		t.Fatalf("invalid builtin reply %q: %v", raw, err)
	}
	return reply.Status, len(reply.Rows)
}

func TestBuiltinAnalyze(t *testing.T) {
	builtin := NewBuiltin()
	for _, tc := range []struct {
		name, language, source, status string
		rows                           int
	}{
		{"bash", "bash", "Probe() { :; }\n", "complete", 1},
		{"lua", "lua", "function Probe() end\n", "complete", 1},
		{"python", "python", "def Probe(): pass\n", "complete", 1},
		{"rust", "rust", "pub fn Probe() {}\n", "complete", 1},
		{"c", "c", "int Probe(void) { return 0; }\n", "complete", 1},
		{"cpp", "cpp", "int Probe() { return 0; }\n", "complete", 1},
		{"c-family", "c-family", "int Probe();\n", "complete", 1},
		{"csharp", "csharp", "class C { void Probe() {} }\n", "complete", 2},
		{"js", "js", "function Probe() {}\n", "complete", 1},
		{"ts", "ts", "function Probe(): void {}\n", "complete", 1},
		{"partial", "python", "def Probe(value", "partial", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := builtin.Analyze(t.Context(), tc.language, tc.source)
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			status, rows := decodeBuiltinReply(t, raw)
			if status != tc.status || rows != tc.rows {
				t.Fatalf("status=%s rows=%d, want %s/%d", status, rows, tc.status, tc.rows)
			}
		})
	}
	if raw, err := builtin.Analyze(t.Context(), "unknown", "x"); err == nil || len(raw) != 0 {
		t.Fatalf("unsupported language accepted: %q, %v", raw, err)
	}
	var nilBuiltin *Builtin
	if raw, err := nilBuiltin.Analyze(t.Context(), "python", "def f(): pass"); err == nil || len(raw) != 0 {
		t.Fatalf("nil builtin accepted input: %q, %v", raw, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := builtin.Analyze(ctx, "python", "def f(): pass"); !errors.Is(err, context.Canceled) || len(raw) != 0 {
		t.Fatalf("canceled analyze returned %q, %v", raw, err)
	}
}

func TestBuiltinConcurrentAnalyze(t *testing.T) {
	builtin := NewBuiltin()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			source := "def Probe(): pass\n"
			if index%2 == 1 {
				source = "int Probe(void) { return 0; }\n"
			}
			language := "python"
			if index%2 == 1 {
				language = "c"
			}
			raw, err := builtin.Analyze(context.Background(), language, source)
			if err != nil {
				errs <- err
				return
			}
			status, rows := decodeBuiltinReply(t, raw)
			if status != "complete" || rows != 1 {
				errs <- errors.New("unexpected concurrent reply")
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// EOF: "builtin_test.go"
