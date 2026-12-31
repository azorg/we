// File: "ext_index_measure_test.go"

package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/idxsvc"
)

// copyIndexMeasureExtension installs one repository extension by directory
// name into root.
func copyIndexMeasureExtension(t *testing.T, root, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "extensions", name)
	dst := filepath.Join(root, name)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"manifest.yaml", "main.lua"} {
		data, err := os.ReadFile(filepath.Join(src, file))
		if err != nil {
			t.Fatalf("read %s/%s: %v", name, file, err)
		}
		if err := os.WriteFile(filepath.Join(dst, file), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// measureQuerySpec is one "action:text" pair from WE_IDX_MEASURE_LIST.
func measureQuerySpec(t *testing.T, spec string) idxsvc.Request {
	t.Helper()
	action, query, _ := strings.Cut(spec, ":")
	req := idxsvc.Request{Action: strings.TrimSpace(action), Limit: 20}
	switch req.Action {
	case "search", "sym", "refs", "map", "docs":
		req.Query = strings.TrimSpace(query)
	case "file":
		req.Path = strings.TrimSpace(query)
	}
	return req
}

// TestExtIndexMeasure is a manual multi-provider measurement harness. It is
// skipped unless WE_IDX_MEASURE_ROOT points at a workspace root. Providers
// come from WE_IDX_MEASURE_EXTENSIONS (comma-separated extension directory
// names, default index-c-family); actions go through the facade and log one
// MEASURE line per call.
func TestExtIndexMeasure(t *testing.T) {
	root := strings.TrimSpace(os.Getenv("WE_IDX_MEASURE_ROOT"))
	if root == "" {
		t.Skip("WE_IDX_MEASURE_ROOT not set")
	}
	agentDir := strings.TrimSpace(os.Getenv("WE_IDX_MEASURE_AGENT"))
	if agentDir == "" {
		agentDir = t.TempDir()
	}
	storeDir := strings.TrimSpace(os.Getenv("WEIDX_STORE_DIR"))
	if storeDir == "" {
		storeDir = t.TempDir()
	}
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(agentDir, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", storeDir)
	names := strings.Split(strings.TrimSpace(os.Getenv("WE_IDX_MEASURE_EXTENSIONS")), ",")
	if len(names) == 0 || strings.TrimSpace(names[0]) == "" {
		names = []string{"index-c-family"}
	}
	var dirs []string
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		dirs = append(dirs, copyIndexMeasureExtension(t, filepath.Join(agentDir, "ext"), name))
	}
	res, _ := loadIndexTestExtensions(t, root, dirs...)
	reg := res.indexRegistry
	if reg == nil || !reg.HasActive() {
		t.Fatalf("provider not active: warnings=%v", res.warnings)
	}
	label := strings.TrimSpace(os.Getenv("WE_IDX_MEASURE_LABEL"))
	if label == "" {
		label = "run"
	}
	built := measureIndexRun(t, label, reg, idxsvc.Request{Action: "build"})
	if len(built.Diagnostics) > 0 {
		fmt.Printf("MEASURE %s diagnostics=%v\n", label, built.Diagnostics)
	}
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "check"})
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "stats"})
	for _, spec := range strings.Split(strings.TrimSpace(os.Getenv("WE_IDX_MEASURE_LIST")), ",") {
		spec = strings.TrimSpace(spec)
		if spec == "" {
			continue
		}
		measureIndexRun(t, label, reg, measureQuerySpec(t, spec))
	}
	// Optional 20-query latency series for REQ-IDX-006 (p95 in-process).
	if terms := strings.TrimSpace(os.Getenv("WE_IDX_MEASURE_P95_TERMS")); terms != "" {
		var durations []time.Duration
		for _, term := range strings.Split(terms, ",") {
			term = strings.TrimSpace(term)
			if term == "" {
				continue
			}
			start := time.Now()
			_, err := reg.Run(context.Background(), idxsvc.Request{Action: "search", Query: term, Limit: 20})
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("p95 search %q: %v", term, err)
			}
			durations = append(durations, elapsed)
		}
		sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
		if len(durations) > 0 {
			idx := (len(durations)*95 + 99) / 100
			if idx > len(durations) {
				idx = len(durations)
			}
			fmt.Printf("MEASURE %s p95 count=%d p95=%s median=%s max=%s\n", label, len(durations),
				durations[idx-1].Round(time.Millisecond), durations[len(durations)/2].Round(time.Millisecond),
				durations[len(durations)-1].Round(time.Millisecond))
		}
	}
}

// EOF: "ext_index_measure_test.go"

// writeIndexPerfFixture generates a workspace with about 200k lines: 100 Go
// files (1000 lines each) and 20 Markdown documents (5000 lines each).
func writeIndexPerfFixture(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/perf\n\ngo 1.27.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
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
		if err := os.WriteFile(filepath.Join(genDir, fmt.Sprintf("f%03d.go", f)), []byte(b.String()), 0o600); err != nil {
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
		if err := os.WriteFile(filepath.Join(docsDir, fmt.Sprintf("doc%02d.md", d)), []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// indexPerfQueries is the 20-query mix for REQ-IDX-006 p95 measurements.
var indexPerfQueries = []idxsvc.Request{
	{Action: "search", Query: "F0_1"}, {Action: "sym", Query: "F50_5"},
	{Action: "refs", Query: "x++"}, {Action: "file", Path: "f050.go"},
	{Action: "map", Query: "pkg/gen"}, {Action: "docs", Query: "Document"},
	{Action: "search", Query: "Document 1"}, {Action: "sym", Query: "F99_9"},
	{Action: "refs", Query: "F0_0"}, {Action: "file", Path: "doc05.md"},
	{Action: "map", Query: "docs"}, {Action: "search", Query: "F10"},
	{Action: "sym", Query: "F10_1"}, {Action: "refs", Query: "F20_2"},
	{Action: "file", Path: "f001.go"}, {Action: "map", Query: "gen"},
	{Action: "docs", Query: "doc1"}, {Action: "search", Query: "F99"},
	{Action: "sym", Query: "F99"}, {Action: "refs", Query: "F99_9"},
}

// TestExtIndexMeasurePerf is a manual REQ-IDX-006 measurement on a 200k-line
// fixture (100 Go files, 20 Markdown documents). It is skipped unless
// WE_IDX_MEASURE_PERF=1.
func TestExtIndexMeasurePerf(t *testing.T) {
	if strings.TrimSpace(os.Getenv("WE_IDX_MEASURE_PERF")) != "1" {
		t.Skip("WE_IDX_MEASURE_PERF not set")
	}
	root := t.TempDir()
	writeIndexPerfFixture(t, root)
	agentDir := t.TempDir()
	storeDir := filepath.Join(t.TempDir(), "store")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(storeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(agentDir, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", storeDir)
	var dirs []string
	for _, name := range []string{"index-go", "index-docs"} {
		dirs = append(dirs, copyIndexMeasureExtension(t, filepath.Join(agentDir, "ext"), name))
	}
	res, _ := loadIndexTestExtensions(t, root, dirs...)
	reg := res.indexRegistry
	if reg == nil || !reg.HasActive() {
		t.Fatalf("provider not active: %v", res.warnings)
	}
	start := time.Now()
	build, err := reg.Run(context.Background(), idxsvc.Request{Action: "build"})
	buildDur := time.Since(start)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var files, records int
	var dbBytes int64
	for _, st := range build.Providers {
		files += st.Files
		records += st.Records
		dbBytes += st.DBBytes
	}
	durations := make([]time.Duration, 0, len(indexPerfQueries))
	for _, req := range indexPerfQueries {
		req.Limit = 200
		q0 := time.Now()
		if _, qerr := reg.Run(context.Background(), req); qerr != nil {
			t.Fatalf("%s %q: %v", req.Action, req.Query, qerr)
		}
		durations = append(durations, time.Since(q0))
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p95 := durations[(len(durations)*95)/100-1]
	fmt.Printf("MEASURE perf action=build duration=%s files=%d records=%d db_bytes=%d partial=%v\n",
		buildDur.Round(time.Millisecond), files, records, dbBytes, build.Partial)
	fmt.Printf("MEASURE perf query_median=%s query_p95=%s query_max=%s\n",
		durations[len(durations)/2].Round(time.Millisecond), p95.Round(time.Millisecond), durations[len(durations)-1].Round(time.Millisecond))
}
