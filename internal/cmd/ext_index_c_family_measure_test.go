// File: "ext_index_c_family_measure_test.go"

package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/idxsvc"
)

// measureIndexRun logs one measured facade action with its duration, counts
// and provider outcomes.
func measureIndexRun(t *testing.T, label string, reg *idxsvc.Registry, req idxsvc.Request) idxsvc.Result {
	t.Helper()
	start := time.Now()
	res, err := reg.Run(context.Background(), req)
	duration := time.Since(start)
	var files, records int
	var dbBytes int64
	var statuses []string
	for _, st := range res.Providers {
		files += int(st.Files)
		records += int(st.Records)
		dbBytes += st.DBBytes
		statuses = append(statuses, fmt.Sprintf("%s=%s/%s", st.ID, st.Status, st.State))
	}
	fmt.Printf("MEASURE %s action=%s duration=%s hits=%d providers=[%s] files=%d records=%d db_bytes=%d partial=%v err=%v\n",
		label, req.Action, duration.Round(time.Millisecond), len(res.Records), strings.Join(statuses, ","),
		files, records, dbBytes, res.Partial, err)
	if res.Text != "" && len(res.Text) > 400 {
		fmt.Printf("MEASURE %s text_head=%q\n", label, res.Text[:400])
	} else if res.Text != "" {
		fmt.Printf("MEASURE %s text=%q\n", label, res.Text)
	}
	return res
}

// TestExtIndexCFamilyMeasureLinux is a manual measurement harness for the
// C-family reference provider over a large workspace tree. It is skipped
// unless WE_IDX_MEASURE_ROOT points at the workspace root.
func TestExtIndexCFamilyMeasureLinux(t *testing.T) {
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
	dir := copyIndexCFamilyExtension(t, filepath.Join(agentDir, "ext"))
	res, _ := loadIndexTestExtensions(t, root, dir)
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
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "sym", Query: "sched_init", Limit: 20})
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "search", Query: "nvme", Limit: 20})
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "file", Query: "kernel/sched/core.c", Limit: 20})
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "refs", Query: "EXPORT_SYMBOL", Limit: 20})
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 5})
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "search", Query: "imx53_pinfunc", Limit: 5})
	measureIndexRun(t, label, reg, idxsvc.Request{Action: "file", Query: "kernel/bpf/verifier.c", Limit: 5})
}

// EOF: "ext_index_c_family_measure_test.go"
