// File: "init_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitCommandCreatesAgentsMD(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "project")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMainWithIO(t, "", "init", dir, "--yes")
	if code != 0 || errOut != "" {
		t.Fatalf("we init --yes: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "AGENTS.md") {
		t.Errorf("init output missing AGENTS.md: %q", out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	if !strings.Contains(string(data), "# Project instructions") {
		t.Errorf("AGENTS.md content = %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Errorf("CLAUDE.md created without --claude: %v", err)
	}
}

func TestInitCommandClaudeFlagAndSingleDash(t *testing.T) {
	dir := t.TempDir()
	code, out, errOut := runMainWithIO(t, "", "init", dir, "-yes", "-claude")
	if code != 0 || errOut != "" {
		t.Fatalf("we init -yes -claude: code=%d out=%q err=%q", code, out, errOut)
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s missing after --claude: %v (out=%q)", name, err, out)
		}
	}
}

func TestInitCommandExistingFileRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runMainWithIO(t, "", "init", dir, "--yes")
	if code != 1 || !strings.Contains(errOut, "we: init: AGENTS.md already exists") {
		t.Fatalf("existing AGENTS.md: code=%d err=%q", code, errOut)
	}
	if data, _ := os.ReadFile(path); string(data) != "mine\n" {
		t.Errorf("existing AGENTS.md overwritten: %q", data)
	}
}

func TestInitCommandRequiresConfirmation(t *testing.T) {
	dir := t.TempDir()
	code, _, errOut := runMainWithIO(t, "", "init", dir)
	if code != 2 || !strings.Contains(errOut, "--yes") {
		t.Fatalf("we init without --yes: code=%d err=%q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("AGENTS.md created without confirmation: %v", err)
	}
}

func TestInitCommandUsageErrorsAndTilde(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	code, _, errOut := runMainWithIO(t, "", "init", "~/sub", "--yes")
	if code != 1 || !strings.Contains(errOut, "we: init:") {
		t.Fatalf("missing tilde dir: code=%d err=%q", code, errOut)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runMainWithIO(t, "", "init", "~/sub", "--yes")
	if code != 0 || errOut != "" {
		t.Fatalf("tilde dir init: code=%d err=%q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub", "AGENTS.md")); err != nil {
		t.Errorf("tilde path AGENTS.md missing: %v", err)
	}
	code, _, errOut = runMainWithIO(t, "", "init", dir, "--yes", "extra")
	if code != 2 || !strings.Contains(errOut, "usage: we init") {
		t.Errorf("extra positional: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "init", "--bogus")
	if code != 2 || !strings.Contains(errOut, "unknown option") {
		t.Errorf("bogus option: code=%d err=%q", code, errOut)
	}
}

func TestInitHelpRegistered(t *testing.T) {
	code, out, errOut := runMainWithIO(t, "", "init", "--help")
	if code != 0 || errOut != "" {
		t.Fatalf("we init --help: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"we init [dir] [--yes] [--claude]", "--yes", "--claude", "AGENTS.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("init help missing %q:\n%s", want, out)
		}
	}
}

// EOF: "init_test.go"
