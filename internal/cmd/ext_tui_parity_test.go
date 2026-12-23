// File: "ext_tui_parity_test.go"

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/ext"
)

const extTUIparityManifest = `name: demo
version: 1.0.0
api_version: "1"
runtime: lua
entry: main.lua
description: Parity test
permissions: {}
`

func runTUIWithInput(t *testing.T, input string) string {
	t.Helper()
	var out, diag bytes.Buffer
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp"},
		IO{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui input %q: code=%d out=%q err=%q", input, code, out.String(), diag.String())
	}
	return out.String()
}

// TestTUIExtensionManagementParity is the BUG 0101 regression: /ext in the
// TUI must manage extensions with the same state and messages as we ext
// list/enable/disable/uninstall.
func TestTUIExtensionManagementParity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(t.TempDir())
	writeKeylessLocalModels(t, home)
	extDir := filepath.Join(home, "ext")
	extPath := writeExtFiles(t, extDir, "demo", extTUIparityManifest, `function register() return {} end`)

	out := runTUIWithInput(t, "/ext list\n/ext disable demo\n/quit\n")
	if !strings.Contains(out, "demo") || !strings.Contains(out, extPath) || !strings.Contains(out, "lua") || !strings.Contains(out, "ok") {
		t.Fatalf("/ext list output missing extension row: %q", out)
	}
	if !strings.Contains(out, "extension disabled: demo") {
		t.Fatalf("/ext disable output missing success message: %q", out)
	}
	st, err := ext.LoadState(home)
	if err != nil {
		t.Fatal(err)
	}
	if enabled, ok := st.Extensions["demo"]; !ok || enabled {
		t.Fatalf("extensions state after disable = %+v, want demo=false", st.Extensions)
	}

	out = runTUIWithInput(t, "/ext enable demo\n/quit\n")
	if !strings.Contains(out, "extension enabled: demo") {
		t.Fatalf("/ext enable output missing success message: %q", out)
	}
	st, err = ext.LoadState(home)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Extensions["demo"] {
		t.Fatalf("extensions state after enable = %+v, want demo=true", st.Extensions)
	}

	out = runTUIWithInput(t, "/ext uninstall demo\n/quit\n")
	if !strings.Contains(out, "confirm: run `/ext uninstall demo --yes`") {
		t.Fatalf("/ext uninstall without --yes output missing confirmation: %q", out)
	}
	if _, err := os.Stat(extPath); err != nil {
		t.Fatalf("/ext uninstall without --yes removed the extension: %v", err)
	}

	out = runTUIWithInput(t, "/ext uninstall demo --yes\n/quit\n")
	if !strings.Contains(out, "extension uninstalled: demo") {
		t.Fatalf("/ext uninstall output missing success message: %q", out)
	}
	if _, err := os.Stat(extPath); !os.IsNotExist(err) {
		t.Fatalf("/ext uninstall left extension directory: %v", err)
	}
	st, err = ext.LoadState(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Extensions["demo"]; ok {
		t.Fatalf("extensions state after uninstall still has demo: %+v", st.Extensions)
	}
}

// TestTUIExtensionCommandErrors checks fail-closed argument handling in /ext
// without touching the real extension directory.
func TestTUIExtensionCommandErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(t.TempDir())
	writeKeylessLocalModels(t, home)
	out := runTUIWithInput(t, "/ext uninstall\n/ext disable\n/ext bogus\n/quit\n")
	for _, want := range []string{
		"usage: /ext uninstall <name> --yes",
		"error:",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("/ext errors output missing %q: %q", want, out)
		}
	}
}

// EOF: "ext_tui_parity_test.go"
