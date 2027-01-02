// File: "navigation_regression_test.go"

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNavigationGrepBudget(t *testing.T) {
	work := t.TempDir()
	tail := filepath.Join(work, "tail")
	for _, dir := range []string{tail, filepath.Join(work, "vendor")} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeToolFixture(t, filepath.Join(work, "a.txt"), "match alpha\nmatch beta\n")
	writeToolFixture(t, filepath.Join(work, "b.txt"), "match binary\x00")
	writeToolFixture(t, filepath.Join(work, "c.txt"), "match protected\n-----BEGIN TEST PRIVATE KEY-----\n")
	writeToolFixture(t, filepath.Join(work, "vendor", "skip.txt"), "match skipped\n")
	writeToolFixture(t, filepath.Join(tail, "d.txt"), "match gamma\nmatch delta\n")
	reg := NewDefaultBuiltins()
	first := "a.txt:1:match alpha\na.txt:2:match beta"
	tailPath := filepath.Join("tail", "d.txt")
	all := first + "\n" + tailPath + ":1:match gamma\n" + tailPath + ":2:match delta"
	for _, tc := range []struct {
		name, input, want string
		limit             int
	}{
		{"zero", `{"pattern":"^absent"}`, "no matches", 2},
		{"below", `{"pattern":"^match alpha$"}`, "a.txt:1:match alpha", 2},
		{"exact with filtered matches", `{"pattern":"^match (alpha|beta|binary|protected|skipped)$"}`, first, 2},
		{"one extra across directories", `{"pattern":"^match (alpha|beta|gamma)$"}`, first + "\n...[truncated]", 2},
		{"many files", `{"pattern":"^match "}`, first + "\n...[truncated]", 2},
		{"full", `{"pattern":"^match "}`, all, 4},
		{"subdirectory", `{"pattern":"^match ","path":"tail"}`, tailPath + ":1:match gamma\n" + tailPath + ":2:match delta", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithLimits(context.Background(), Limits{MaxSearchLines: tc.limit})
			checkBuiltinResult(t, reg, ctx, work, "grep", tc.input, Result{Output: tc.want})
		})
	}
	checkBuiltinResult(t, reg, context.Background(), work, "find", `{"pattern":"*.txt"}`,
		Result{Output: "a.txt\nb.txt\nc.txt\n" + tailPath})
}

func TestNavigationGrepDefaultBudget(t *testing.T) {
	work := t.TempDir()
	writeToolFixture(t, filepath.Join(work, "a.txt"), strings.Repeat("match alpha\n", 120))
	writeToolFixture(t, filepath.Join(work, "b.txt"), strings.Repeat("match beta\n", 81))
	var want []string
	for i := 1; i <= 120; i++ {
		want = append(want, fmt.Sprintf("a.txt:%d:match alpha", i))
	}
	for i := 1; i <= 80; i++ {
		want = append(want, fmt.Sprintf("b.txt:%d:match beta", i))
	}
	want = append(want, "...[truncated]")
	got, err := NewDefaultBuiltins().Execute(context.Background(), work, "grep", json.RawMessage(`{"pattern":"^match "}`))
	if err != nil || got.IsError || got.Output != strings.Join(want, "\n") {
		t.Fatal("default grep budget did not return the first 200 matches plus a marker")
	}
}

func TestNavigationGrepInaccessibleMatch(t *testing.T) {
	work := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeToolFixture(t, outside, "match outside\n")
	writeToolFixture(t, filepath.Join(work, "a.txt"), "match allowed\n")
	if err := os.Symlink(outside, filepath.Join(work, "b.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	ctx := WithLimits(context.Background(), Limits{MaxSearchLines: 1})
	checkBuiltinResult(t, NewDefaultBuiltins(), ctx, work, "grep", `{"pattern":"^match "}`,
		Result{Output: "a.txt:1:match allowed"})
}

func TestNavigationGrepWalkStops(t *testing.T) {
	work := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeToolFixture(t, filepath.Join(work, name), "match\n")
	}
	var visited []string
	walkFiles(work, func(path string) bool {
		visited = append(visited, filepath.Base(path))
		return len(visited) < 2
	})
	if got := strings.Join(visited, ","); got != "a.txt,b.txt" {
		t.Fatalf("visited %q; want stop after second file", got)
	}
}

func TestNavigationGrepWalkBudget(t *testing.T) {
	work := t.TempDir()
	writeToolFixture(t, filepath.Join(work, "a.txt"), "match alpha\n")
	// Root, first match and these directories leave one slot in the walk.
	for i := 0; i < 4997; i++ {
		if err := os.Mkdir(filepath.Join(work, fmt.Sprintf("m%04d", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	last := filepath.Join(work, "y.txt")
	writeToolFixture(t, last, "unmatched\n")
	writeToolFixture(t, filepath.Join(work, "z.txt"), "match beyond limit\n")
	ctx := WithLimits(context.Background(), Limits{MaxSearchLines: 1})
	reg := NewDefaultBuiltins()
	const input = `{"pattern":"^match "}`
	checkBuiltinResult(t, reg, ctx, work, "grep", input, Result{Output: "a.txt:1:match alpha"})
	writeToolFixture(t, last, "match within limit\n")
	checkBuiltinResult(t, reg, ctx, work, "grep", input, Result{Output: "a.txt:1:match alpha\n...[truncated]"})
}

func TestNavigationReadRange(t *testing.T) {
	work := t.TempDir()
	reg := NewDefaultBuiltins()
	writeToolFixture(t, filepath.Join(work, "long.txt"), strings.Repeat("abcdefg\n", 32767)+"edge-prefix\nlate-one\nlate-two\n")
	writeToolFixture(t, filepath.Join(work, "unicode.txt"), "first\nA界B\néclair\nlast")
	writeToolFixture(t, filepath.Join(work, "wide.txt"), strings.Repeat("界", 100000)+"\nend")
	for _, tc := range []struct {
		name, path, want      string
		offset, count, budget int
	}{
		{"early", "long.txt", "abcdefg", 32767, 1, 0},
		{"straddles old cut", "long.txt", "edge-prefix\nlate-one", 32768, 2, 0},
		{"late", "long.txt", "late-two", 32770, 1, 0},
		{"EOF", "long.txt", "", 32772, 1, 0},
		{"huge offset", "long.txt", "", math.MaxInt, math.MaxInt, 0},
		{"huge count", "unicode.txt", "A界B\néclair\nlast", 2, math.MaxInt, 0},
		{"negative offset", "unicode.txt", "first", math.MinInt, 1, 0},
		{"negative count", "unicode.txt", "last", 4, -1, 0},
		{"exact byte budget", "unicode.txt", "A界B", 2, 1, 5},
		{"cuts inside rune", "unicode.txt", "A\n...[truncated]", 2, 1, 3},
		{"cuts across selected lines", "unicode.txt", "A界B\n\n...[truncated]", 2, 2, 7},
		{"does not split first rune", "unicode.txt", "...[truncated]", 3, 1, 1},
		{"oversized line", "wide.txt", "界界\n...[truncated]", 1, 1, 8},
		{"after oversized line", "wide.txt", "end", 2, 1, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithLimits(context.Background(), Limits{MaxReadBytes: tc.budget})
			input := fmt.Sprintf(`{"path":%q,"offset":%d,"limit":%d}`, tc.path, tc.offset, tc.count)
			checkBuiltinResult(t, reg, ctx, work, "read", input, Result{Output: tc.want})
		})
	}
}

func TestNavigationReadValidation(t *testing.T) {
	work := t.TempDir()
	reg := NewDefaultBuiltins()
	const floor = 16 << 20
	const input = `{"path":"large.txt","limit":1}`
	path := filepath.Join(work, "large.txt")
	for _, budget := range []int{32, floor + 4096} {
		t.Run(fmt.Sprint(budget), func(t *testing.T) {
			ceiling := max(floor, budget)
			ctx := WithLimits(context.Background(), Limits{MaxReadBytes: budget})
			writeToolFixture(t, path, "first\n"+strings.Repeat("x", ceiling-len("first\n")))
			checkBuiltinResult(t, reg, ctx, work, "read", input, Result{Output: "first"})
			if err := os.Truncate(path, int64(ceiling)+1); err != nil {
				t.Fatal(err)
			}
			got, err := reg.ExecuteWithPolicy(ctx, work, "read", json.RawMessage(input), StrictPolicy())
			if err != nil || !got.IsError || !strings.Contains(got.Output, "limit") || strings.Contains(got.Output, "first") {
				t.Fatal("oversized file did not return a limit error without file content")
			}
		})
	}
	ctx := WithLimits(context.Background(), Limits{MaxReadBytes: 32})
	writeToolFixture(t, path, "first\n"+strings.Repeat("x", 100)+"\n-----BEGIN TEST PRIVATE KEY-----\n")
	got, err := reg.ExecuteWithPolicy(ctx, work, "read", json.RawMessage(input), StrictPolicy())
	if err != nil || !got.IsError || !strings.Contains(got.Output, "secret content detected") || strings.Contains(got.Output, "first") {
		t.Fatal("secret outside selected lines did not deny the whole read")
	}
	got, err = reg.ExecuteWithPolicy(ctx, work, "read", json.RawMessage(`{"path":"../outside.txt"}`), StrictPolicy())
	if err != nil || !got.IsError || !strings.Contains(got.Output, "path escapes working directory") {
		t.Fatal("out-of-workspace read was not denied")
	}
}

// EOF: "navigation_regression_test.go"
