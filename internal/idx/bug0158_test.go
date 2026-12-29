// File: "bug0158_test.go"
package idx

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/ext-idx"
)

// TestMeasurePlan checks the full-build budget across 20 measurement series.
func TestMeasurePlan(t *testing.T) {
	if os.Getenv("WEIDX_BUG0158") != "1" {
		t.Skip("set WEIDX_BUG0158=1 to run the latency probe")
	}
	if os.Getenv("WE_IDX_ANALYZERS_DIR") == "" {
		t.Setenv("WE_IDX_ANALYZERS_DIR", t.TempDir())
	}
	previous := currentSourceAnalyzer()
	SetSourceAnalyzer(idxlua.NewBuiltin())
	t.Cleanup(func() { SetSourceAnalyzer(previous) })
	root, write := writeBUG0158Corpus(t, os.Getenv("LARGE") != "", os.Getenv("MIX") != "")
	qs := strings.Fields("sym:Probe0 search:Probe refs:Absent file:f00000 map:demo docs:Probe sym:Absent search:Absent refs:Probe file:f00001 map:Absent docs:Absent sym:Probe11 search:Probe1 refs:Probe0 file:f00002 map:demo docs:Probe1 sym:Probe2 refs:Missing")
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	for r := 0; r < 20; r++ {
		if err := os.Remove(cache); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		start := time.Now()
		ix, err := Build(root)
		if err != nil {
			t.Fatal(err)
		}
		build := time.Since(start)
		if build > 2*time.Second {
			t.Errorf("series %d: full build took %v, want at most %v", r, build, 2*time.Second)
		}
		st, err := os.Stat(cache)
		if err != nil {
			t.Fatal(err)
		}
		ds := []int64{}
		for _, q := range qs {
			a, b, _ := strings.Cut(q, ":")
			start = time.Now()
			resp, err := Run(root, a, b, 200)
			elapsed := time.Since(start).Microseconds()
			if err != nil {
				t.Fatal(err)
			}
			if a == "refs" {
				want := map[string]int{"Absent": 0, "Missing": 0, "Probe": 200, "Probe0": 1}[b]
				if resp.Count != want || (want == 0 && resp.Text() != "no matches") {
					t.Fatalf("refs %q: got %d hits, want %d", b, resp.Count, want)
				}
				fmt.Println("REFS", r, b, elapsed, resp.Count)
			}
			ds = append(ds, elapsed)
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
		write(0, 1+r%2)
		start = time.Now()
		if _, err := LoadFresh(root); err != nil {
			t.Fatal(err)
		}
		inc := time.Since(start)
		fmt.Println("ROW", r, len(ix.Files), st.Size(), build.Microseconds(), ds[18], inc.Microseconds())
	}
}

// TestParts measures the phases of the BUG-0158 workload separately.
func TestParts(t *testing.T) {
	if os.Getenv("WEIDX_BUG0158") != "1" {
		t.Skip("set WEIDX_BUG0158=1 to run the latency probe")
	}
	root, _ := writeBUG0158Corpus(t, os.Getenv("LARGE") != "", os.Getenv("MIX") != "")
	ix, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	var total [5]int64
	for r := 0; r < 20; r++ {
		start := time.Now()
		if _, err := loadIndex(cache); err != nil {
			t.Fatal(err)
		}
		total[0] += time.Since(start).Microseconds()
		start = time.Now()
		if !idxFresh(t.Context(), root, ix) {
			t.Fatal("stale")
		}
		total[1] += time.Since(start).Microseconds()
		start = time.Now()
		if len(Sym(ix, "Probe0", 200)) != 1 {
			t.Fatal("symbol")
		}
		total[2] += time.Since(start).Microseconds()
		start = time.Now()
		if _, err := Refs(root, ix, "Absent", 200); err != nil {
			t.Fatal(err)
		}
		total[3] += time.Since(start).Microseconds()
		start = time.Now()
		if _, err := Run(root, "sym", "Probe0", 200); err != nil {
			t.Fatal(err)
		}
		total[4] += time.Since(start).Microseconds()
	}
	fmt.Println("TOTAL", total)
}

// BenchmarkBUG0158 times live scans separately from refresh.
func BenchmarkBUG0158(b *testing.B) {
	root, _ := writeBUG0158Corpus(b, true, false)
	ix, err := Build(root)
	if err != nil {
		b.Fatal(err)
	}
	for _, q := range []struct {
		name string
		want int
	}{{"Absent", 0}, {"Probe0", 1}, {"Probe", 200}} {
		b.Run(q.name, func(b *testing.B) {
			for b.Loop() {
				hits, err := Refs(root, ix, q.name, 200)
				if err != nil || len(hits) != q.want {
					b.Fatalf("refs %s: %d hits, err %v", q.name, len(hits), err)
				}
			}
		})
	}
}

func writeBUG0158Corpus(tb testing.TB, large, mixed bool) (string, func(int, int)) {
	tb.Helper()
	root := tb.TempDir()
	tb.Setenv("WEIDX_CACHE", tb.TempDir())
	n, lines := 1000, 100
	if large {
		n, lines = 10000, 20
	}
	names := []string{"go", "c", "cpp", "rs", "lua", "cs", "js", "ts", "sh", "py", "md"}
	decl := []string{"package demo\nfunc Probe%d() {}", "void Probe%d(void) {}", "void Probe%d() {}", "fn Probe%d() {}", "function Probe%d() end", "class C%d { void Probe() {} }", "function Probe%d() {}", "function Probe%d() {}", "Probe%d() { :; }", "def Probe%d(): pass", "# Probe%d"}
	write := func(i, v int) {
		k := 0
		if mixed {
			k = i % len(names)
		}
		s := fmt.Sprintf(decl[k], i) + strings.Repeat(" ", v)
		s += strings.Repeat("\n", lines-strings.Count(s, "\n"))
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("f%05d.%s", i, names[k])), []byte(s), 0600); err != nil {
			tb.Fatal(err)
		}
	}
	for i := 0; i < n; i++ {
		write(i, 0)
	}
	return root, write
}

// EOF: "bug0158_test.go"
