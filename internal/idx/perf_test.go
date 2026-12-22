// File: "perf_test.go"

package idx

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// writePerfFixture generates a workspace with about 200k lines: 100 Go
// files (1000 lines each) and 20 Markdown documents (5000 lines each).
func writePerfFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/perf\n\ngo 1.27.0\n")
	genDir := filepath.Join(root, "pkg", "gen")
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for f := 0; f < 100; f++ {
		var b strings.Builder
		b.WriteString("package gen\n\n")
		for fn := 0; fn < 10; fn++ {
			fmt.Fprintf(&b, "// F%d_%d computes a value.\n", f, fn)
			fmt.Fprintf(&b, "func F%d_%d() int {\n", f, fn)
			b.WriteString("\tx := 0\n")
			for i := 0; i < 95; i++ {
				b.WriteString("\tx++\n")
			}
			b.WriteString("\treturn x\n}\n\n")
		}
		name := filepath.Join(genDir, fmt.Sprintf("f%03d.go", f))
		if err := os.WriteFile(name, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	docsDir := filepath.Join(root, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for d := 0; d < 20; d++ {
		var b strings.Builder
		fmt.Fprintf(&b, "# Document %d\n\n## Section %d\n\n", d, d)
		for i := 0; i < 4990; i++ {
			fmt.Fprintf(&b, "line %d of document %d\n", i, d)
		}
		name := filepath.Join(docsDir, fmt.Sprintf("doc%02d.md", d))
		if err := os.WriteFile(name, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestPerformanceGuards measures build time, cache size and query latency
// on a 200k-line fixture with generous CI-friendly bounds. Exact numbers are
// reported through t.Logf for the QA protocol.
func TestPerformanceGuards(t *testing.T) {
	root := writePerfFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	start := time.Now()
	idx, err := Build(root)
	buildDur := time.Since(start)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	lines := 0
	for _, f := range idx.Files {
		lines += f.Lines
	}
	t.Logf("perf: files=%d lines=%d decls=%d docs=%d build=%s",
		len(idx.Files), lines, len(idx.Decls), len(idx.Docs), buildDur.Round(time.Millisecond))
	if lines < 200000 {
		t.Fatalf("fixture lines = %d, want >= 200000", lines)
	}
	if buildDur > 10*time.Second {
		t.Errorf("build took %s, want <= 10s (CI-friendly guard; target <= 2s)", buildDur)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cache)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("perf: cache_bytes=%d", info.Size())
	if info.Size() > 5*1024*1024 {
		t.Errorf("cache size %d exceeds 5 MiB", info.Size())
	}
	queries := [][2]string{
		{"search", "F0_1"}, {"sym", "F50_5"}, {"refs", "x++"}, {"file", "f050.go"},
		{"map", "pkg/gen"}, {"docs", "Document"}, {"search", "Document 1"},
		{"sym", "F99_9"}, {"refs", "F0_0"}, {"file", "doc05.md"}, {"map", "docs"},
		{"search", "F10"}, {"sym", "F10_1"}, {"refs", "F20_2"}, {"file", "f001.go"},
		{"map", "gen"}, {"docs", "doc1"}, {"search", "F99"}, {"sym", "F99"},
		{"refs", "F99_9"},
	}
	durations := make([]time.Duration, 0, len(queries))
	for _, q := range queries {
		t0 := time.Now()
		if _, err := Run(root, q[0], q[1], 200); err != nil {
			t.Fatalf("Run %s %q: %v", q[0], q[1], err)
		}
		durations = append(durations, time.Since(t0))
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	median := durations[len(durations)/2]
	p95 := durations[(len(durations)*95)/100-1]
	maxDur := durations[len(durations)-1]
	t.Logf("perf: query_median=%s query_p95=%s query_max=%s",
		median.Round(time.Microsecond), p95.Round(time.Microsecond), maxDur.Round(time.Microsecond))
	if p95 > 500*time.Millisecond {
		t.Errorf("query p95 %s exceeds 500ms (CI-friendly guard; target <= 50ms)", p95)
	}
}

// EOF: "perf_test.go"
