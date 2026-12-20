// File: "pack_surface_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/ext"
)

func Test_Main_PackListInstallRemoveAliases(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)

	extDir, err := ext.New(filepath.Join(agentDir, "ext"), "pkgdemo", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	packPath := filepath.Join(ws, "pkgdemo.we-pack")
	code, out, errOut := runMain(t, "pack", extDir, packPath)
	if code != 0 || !strings.Contains(out, "extension packed") {
		t.Fatalf("we pack: code=%d out=%q err=%q", code, out, errOut)
	}
	if info, err := os.Stat(packPath); err != nil || info.Size() == 0 {
		t.Fatalf("pack not created: %v", err)
	}
	exportPath := filepath.Join(ws, "pkgdemo-export.we-pack")
	code, out, errOut = runMain(t, "pack", "export", extDir, exportPath)
	if code != 0 || !strings.Contains(out, "extension packed") {
		t.Fatalf("we pack export: code=%d out=%q err=%q", code, out, errOut)
	}
	if info, err := os.Stat(exportPath); err != nil || info.Size() == 0 {
		t.Fatalf("exported pack not created: %v", err)
	}

	code, out, errOut = runMain(t, "list")
	if code != 0 || !strings.Contains(out, "pkgdemo") {
		t.Fatalf("we list: code=%d out=%q err=%q", code, out, errOut)
	}

	installRoot := t.TempDir()
	code, out, errOut = runMain(t, "install", packPath, "--yes", "--dir", installRoot)
	if code != 0 || !strings.Contains(out, "extension installed: pkgdemo") {
		t.Fatalf("we install: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(installRoot, "pkgdemo", "manifest.yaml")); err != nil {
		t.Fatalf("installed extension missing: %v", err)
	}
	code, out, errOut = runMain(t, "remove", "pkgdemo", "--dir", installRoot)
	if code != 2 || !strings.Contains(errOut, "--yes") {
		t.Fatalf("we remove without --yes: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "remove", "pkgdemo", "--yes", "--dir", installRoot)
	if code != 0 || !strings.Contains(out, "extension uninstalled: pkgdemo") {
		t.Fatalf("we remove: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(installRoot, "pkgdemo")); !os.IsNotExist(err) {
		t.Fatalf("removed extension still exists: %v", err)
	}

	importRoot := t.TempDir()
	code, out, errOut = runMain(t, "pack", "import", packPath, "--yes", "--dir", importRoot)
	if code != 0 || !strings.Contains(out, "extension installed: pkgdemo") {
		t.Fatalf("we pack import: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "uninstall", "pkgdemo", "--yes", "--dir", importRoot)
	if code != 0 || !strings.Contains(out, "extension uninstalled: pkgdemo") {
		t.Fatalf("we uninstall: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_UpdateFailsClosedAndHelp(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	code, out, errOut := runMain(t, "update", "--all", "--force")
	if code != 1 || out != "" || !strings.Contains(errOut, "no update channel configured") {
		t.Fatalf("we update: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "update", "--bogus")
	if code != 2 || !strings.Contains(errOut, "flag provided but not defined") {
		t.Fatalf("we update bogus: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, args := range [][]string{
		{"pack", "--help"}, {"list", "--help"}, {"install", "-h"},
		{"remove", "--help"}, {"uninstall", "-h"}, {"update", "--help"},
		{"help"}, {"--help"},
	} {
		code, out, errOut = runMain(t, args...)
		if code != 0 || errOut != "" {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errOut)
			continue
		}
		if args[0] == "help" || args[0] == "--help" {
			for _, cmdName := range []string{"pack", "list", "install", "remove", "uninstall", "update"} {
				if !strings.Contains(out, cmdName) {
					t.Errorf("top help missing command %q", cmdName)
				}
			}
		}
	}
}

// EOF: "pack_surface_test.go"
