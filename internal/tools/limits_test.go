// File: "limits_test.go"

package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestToolLimitsApplyToReadBashGrep(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), []byte(strings.Repeat("line\n", 100)), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := WithLimits(context.Background(), Limits{
		BashTimeout:    80 * time.Millisecond,
		MaxOutputBytes: 32,
		MaxReadBytes:   16,
		MaxSearchLines: 2,
	})
	reg := NewBuiltins()
	res, err := reg.ExecuteWithPolicy(ctx, dir, "read", json.RawMessage(`{"path":"big.txt"}`), StrictPolicy())
	if err != nil || !strings.Contains(res.Output, "[truncated]") || len(res.Output) > 64 {
		t.Fatalf("read limit result = %+v err=%v", res, err)
	}
	res, err = reg.ExecuteWithPolicy(ctx, dir, "grep", json.RawMessage(`{"pattern":"line"}`), StrictPolicy())
	if err != nil || res.IsError || res.Output != "big.txt:1:line\nbig.txt:2:line\n...[truncated]" {
		t.Fatalf("grep limit result = %q err=%v", res.Output, err)
	}
	res, err = reg.ExecuteWithPolicy(ctx, dir, "bash", json.RawMessage(`{"command":"echo 1234567890123456789012345678901234567890"}`), StrictPolicy())
	if err != nil || !strings.Contains(res.Output, "[truncated]") {
		t.Fatalf("bash output limit result = %+v err=%v", res, err)
	}
	start := time.Now()
	res, err = reg.ExecuteWithPolicy(ctx, dir, "bash", json.RawMessage(`{"command":"sleep 3"}`), StrictPolicy())
	if err != nil || !res.IsError || !strings.Contains(res.Output, "timed out") {
		t.Fatalf("bash timeout result = %+v err=%v", res, err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("bash timeout limit not honored: %s", time.Since(start))
	}
	// Resource caps (memory/process/file size) are applied via ulimit.
	ctx2 := WithLimits(context.Background(), Limits{MemoryMB: 64, ProcessMax: 128, FileSizeMB: 1})
	res, err = reg.ExecuteWithPolicy(ctx2, dir, "bash", json.RawMessage(`{"command":"ulimit -v; ulimit -u; ulimit -f"}`), StrictPolicy())
	if err != nil || res.IsError || !strings.Contains(res.Output, "65536") || !strings.Contains(res.Output, "128") || !strings.Contains(res.Output, "2048") {
		t.Fatalf("bash ulimit caps = %+v err=%v", res, err)
	}
}

// TestToolLimitHelpers covers the exported limit and truncation helpers used
// by facade-backed tools.
func TestToolLimitHelpers(t *testing.T) {
	if got := SearchLines(context.Background()); got != DefaultMaxSearchLines {
		t.Errorf("default SearchLines = %d, want %d", got, DefaultMaxSearchLines)
	}
	if got := OutputBytes(context.Background()); got != DefaultMaxOutputBytes {
		t.Errorf("default OutputBytes = %d, want %d", got, DefaultMaxOutputBytes)
	}
	ctx := WithLimits(context.Background(), Limits{MaxSearchLines: 7, MaxOutputBytes: 5})
	if got := SearchLines(ctx); got != 7 {
		t.Errorf("SearchLines = %d, want 7", got)
	}
	if got := OutputBytes(ctx); got != 5 {
		t.Errorf("OutputBytes = %d, want 5", got)
	}
	if got := TruncateOutput("abcdefghij", 4); got != "abcd\n...[truncated]" {
		t.Errorf("TruncateOutput = %q", got)
	}
	if got := TruncateOutput("short", 10); got != "short" {
		t.Errorf("TruncateOutput short = %q", got)
	}
	if got := TruncateOutput("short", 0); got != "short" {
		t.Errorf("TruncateOutput zero max = %q", got)
	}
}

// EOF: "limits_test.go"
