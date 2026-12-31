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
