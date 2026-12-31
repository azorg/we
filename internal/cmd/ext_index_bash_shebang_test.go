// File: "ext_index_bash_shebang_test.go"

package cmd

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// setupBashShebangFixture prepares a hermetic agent dir, workspace and store
// with an extensionless shell script and a plain extensionless file.
func setupBashShebangFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	indexLangWriteFile(t, ws, "scripts/hook", "#!/bin/sh\nhelper() { echo ok; }\nProbe() { helper; }\n")
	indexLangWriteFile(t, ws, "scripts/envtool", "#!/usr/bin/env bash\nEnvProbe() { echo ok; }\n")
	indexLangWriteFile(t, ws, "scripts/plain", "just text without shebang\n")
	indexLangWriteFile(t, ws, "Makefile", "all:\n\techo ok\n")
	indexLangWriteFile(t, ws, "scripts/run.sh", "ShProbe() { echo ok; }\n")
	return home, ws
}

// TestExtIndexBashShebang builds the Bash provider over extensionless shebang
// scripts: they are indexed, plain extensionless files and Makefile are not,
// and freshness survives unchanged scans.
func TestExtIndexBashShebang(t *testing.T) {
	home, ws := setupBashShebangFixture(t)
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-bash")
	res := indexLangLoad(t, ws, dir, "bash")

	buildOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err != nil {
		t.Fatalf("build with extensionless shebang scripts: %v warnings=%v", err, res.warnings)
	}
	build := indexLangSummary(t, buildOut)
	if buildOut.Partial || build.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("build providers = %+v partial=%t", build.Providers, buildOut.Partial)
	}
	if build.Files != 3 {
		t.Fatalf("build files = %d, want 3 (hook, envtool, run.sh)", build.Files)
	}

	sym := indexLangRun(t, res, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 20})
	if !indexLangHasRecord(sym.Records, "scripts/hook", "Probe", "func") {
		t.Fatalf("sym Probe = %+v, want scripts/hook record", sym.Records)
	}
	env := indexLangRun(t, res, idxsvc.Request{Action: "sym", Query: "EnvProbe", Limit: 20})
	if !indexLangHasRecord(env.Records, "scripts/envtool", "EnvProbe", "func") {
		t.Fatalf("sym EnvProbe = %+v, want scripts/envtool record", env.Records)
	}
	file := indexLangRun(t, res, idxsvc.Request{Action: "file", Path: "scripts/run.sh", Limit: 20})
	if !indexLangHasRecord(file.Records, "scripts/run.sh", "ShProbe", "func") {
		t.Fatalf("file scripts/run.sh = %+v", file.Records)
	}
	refs := indexLangRun(t, res, idxsvc.Request{Action: "refs", Query: "helper", Limit: 20})
	found := false
	for _, rec := range refs.Records {
		if rec.Path == "scripts/hook" && rec.Line == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("refs helper = %+v, want scripts/hook:3", refs.Records)
	}
	for _, rec := range sym.Records {
		if rec.Path == "Makefile" || rec.Path == "scripts/plain" {
			t.Fatalf("non-shebang file indexed: %+v", rec)
		}
	}

	check := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: "check"}))
	if check.Stale || check.Files != 3 {
		t.Fatalf("check after build = %+v, want fresh with 3 files", check)
	}

	// A shebang change to another language makes the file unclassifiable and
	// removes it from the index on the next sync.
	indexLangWriteFile(t, ws, "scripts/hook", "#!/usr/bin/env python3\nprint('no')\n")
	if got := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: "check"})); !got.Stale {
		t.Fatalf("check after shebang change = %+v, want stale", got)
	}
	after := indexLangRun(t, res, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 20})
	for _, rec := range after.Records {
		if rec.Path == "scripts/hook" {
			t.Fatalf("former shebang script still indexed: %+v", rec)
		}
	}
	if got := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: "stats"})); got.Files != 2 {
		t.Fatalf("stats after shebang change files = %d, want 2", got.Files)
	}

	// Deleting an extensionless script removes its records.
	if err := os.Remove(filepath.Join(ws, "scripts", "envtool")); err != nil {
		t.Fatal(err)
	}
	deleted := indexLangRun(t, res, idxsvc.Request{Action: "sym", Query: "EnvProbe", Limit: 20})
	if len(deleted.Records) != 0 {
		t.Fatalf("sym EnvProbe after delete = %+v, want none", deleted.Records)
	}
}

// EOF: "ext_index_bash_shebang_test.go"
