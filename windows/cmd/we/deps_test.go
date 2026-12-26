// File: "deps_test.go"

package main

import (
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestCommandDependencies checks the platform boundary and shared CLI entry point.
func TestCommandDependencies(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("dependency checks run only on Linux hosts")
	}
	deps := func(goos, pkg string) []string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", pkg)
		cmd.Dir = "../../.."
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s go list -deps %s: %v", goos, pkg, err)
		}
		graph := strings.Fields(string(out))
		if len(graph) == 0 {
			t.Fatalf("%s go list -deps %s: empty dependency graph", goos, pkg)
		}
		return graph
	}

	const windows = "github.com/azorg/we/windows"
	for _, pkg := range []string{"./cmd/we", "./cmd/redact"} {
		for _, dep := range deps("linux", pkg) {
			if dep == windows || strings.HasPrefix(dep, windows+"/") {
				t.Errorf("Linux %s depends on %s", pkg, dep)
			}
		}
	}
	if !slices.Contains(deps("windows", "./windows/cmd/we"), "github.com/azorg/we/internal/cmd") {
		t.Error("Windows we does not depend on the shared internal/cmd package")
	}
	// Link all commands as well: go list cannot detect a missing main function.
	build := exec.CommandContext(t.Context(), "go", "build", "./cmd/...", "./windows/cmd/...")
	build.Dir = "../../.."
	build.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("Windows command build: %v\n%s", err, out)
	}
}

// EOF: "deps_test.go"
