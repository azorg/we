// File: "boundary_test.go"

package mcpbrowser

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNotLinkedIntoWeBinary guards REQ-MCP-002/REQ-MCP-003: the shared
// browser MCP code must not be part of the we executable dependency graph.
func TestNotLinkedIntoWeBinary(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain unavailable")
	}
	cmd := exec.Command(goBin, "list", "-deps", "./cmd/we")
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps ./cmd/we: %v", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		pkg := strings.TrimSpace(line)
		if pkg == "" {
			continue
		}
		if strings.HasSuffix(pkg, "/pkg/mcpbrowser") {
			t.Fatalf("we executable depends on %s: shared browser MCP code must stay external", pkg)
		}
	}
}

// EOF: "boundary_test.go"
