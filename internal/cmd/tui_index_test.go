// File: "tui_index_test.go"

package cmd

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// TestTUIIndexOperationFacade runs /idx subcommands through the same CLI
// applet and facade used by the TUI host (AC-IDX-010).
func TestTUIIndexOperationFacade(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)

	out, err := runTUIIndexOperation(context.Background(), []string{"build", "--root", ws})
	if err != nil {
		t.Fatalf("idx build error: %v", err)
	}
	if !strings.Contains(out, "build: providers=2 files=") || !strings.Contains(out, "go: status=complete") {
		t.Fatalf("idx build output = %q", out)
	}

	out, err = runTUIIndexOperation(context.Background(), []string{"stats", "--root", ws})
	if err != nil {
		t.Fatalf("idx stats error: %v", err)
	}
	if !strings.Contains(out, "go") || !strings.Contains(out, "docs") {
		t.Fatalf("idx stats output = %q", out)
	}

	// A usage error (exit 2) surfaces with its diagnostic text.
	_, err = runTUIIndexOperation(context.Background(), []string{"--bad-flag"})
	if err == nil || !strings.Contains(err.Error(), `unknown subcommand "--bad-flag"`) {
		t.Fatalf("idx --bad-flag error = %v", err)
	}
	_, err = runTUIIndexOperation(context.Background(), []string{"build", "--bad-flag", "--root", ws})
	if err == nil || !strings.Contains(err.Error(), "bad-flag") {
		t.Fatalf("idx build --bad-flag error = %v", err)
	}
}

// TestTUIIndexOperationNoProvider checks the explicit no-provider diagnostic
// with an empty agent directory (no index provider installed).
func TestTUIIndexOperationNoProvider(t *testing.T) {
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))

	_, err := runTUIIndexOperation(context.Background(), []string{"stats", "--root", ws})
	if err == nil || !strings.Contains(err.Error(), "no index provider available") {
		t.Fatalf("idx stats without provider error = %v", err)
	}
}

// EOF: "tui_index_test.go"
