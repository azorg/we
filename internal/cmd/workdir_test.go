// File: "workdir_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/perm"
)

// restoreWorkdir restores the process working directory after Main -C runs.
func restoreWorkdir(t *testing.T) string {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
	return orig
}

func parseTrustStatusWorkspace(t *testing.T, out string) string {
	t.Helper()
	var doc struct {
		Workspace string `json:"workspace"`
		Decision  string `json:"decision"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("trust status json %q: %v", out, err)
	}
	return doc.Workspace
}

func Test_Main_WorkdirFlagAndTilde(t *testing.T) {
	orig := restoreWorkdir(t)
	agentDir := t.TempDir()
	home := t.TempDir()
	ws := t.TempDir()
	proj := filepath.Join(home, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("HOME", home)
	canonWS, err := perm.CanonicalWorkspace(ws)
	if err != nil {
		t.Fatal(err)
	}
	canonProj, err := perm.CanonicalWorkspace(proj)
	if err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runMain(t, "-C", ws, "trust", "status", "--json")
	if code != 0 {
		t.Fatalf("-C trust status: code=%d err=%q", code, errOut)
	}
	if got := parseTrustStatusWorkspace(t, out); got != canonWS {
		t.Fatalf("-C workspace = %q, want %q", got, canonWS)
	}
	if err := os.Chdir(orig); err != nil {
		t.Fatal(err)
	}

	code, out, errOut = runMain(t, "--workdir", "~/proj", "trust", "status", "--json")
	if code != 0 {
		t.Fatalf("--workdir ~ trust status: code=%d err=%q", code, errOut)
	}
	if got := parseTrustStatusWorkspace(t, out); got != canonProj {
		t.Fatalf("--workdir ~/proj = %q, want %q", got, canonProj)
	}
	if err := os.Chdir(orig); err != nil {
		t.Fatal(err)
	}

	code, out, errOut = runMain(t, "--workdir="+proj, "trust", "status", "--json")
	if code != 0 {
		t.Fatalf("--workdir=DIR trust status: code=%d err=%q", code, errOut)
	}
	if got := parseTrustStatusWorkspace(t, out); got != canonProj {
		t.Fatalf("--workdir=DIR workspace = %q, want %q", got, canonProj)
	}
}

func Test_Main_WorkdirFlagErrors(t *testing.T) {
	restoreWorkdir(t)
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing value", []string{"-C"}, "--workdir requires a directory"},
		{"empty value", []string{"--workdir=", "version"}, "--workdir requires a directory"},
		{"missing dir", []string{"-C", "missing-dir", "version"}, "no such file or directory"},
		{"file", []string{"--workdir", file, "version"}, "not a directory"},
		{"tilde user", []string{"-C", "~user", "version"}, "~username syntax is not supported"},
	}
	for _, tc := range cases {
		code, _, errOut := runMain(t, tc.args...)
		if code != 2 || !strings.Contains(errOut, tc.want) {
			t.Errorf("%s: code=%d err=%q, want 2 and %q", tc.name, code, errOut, tc.want)
		}
		got, gerr := os.Getwd()
		if gerr != nil {
			t.Fatal(gerr)
		}
		if got != orig {
			t.Errorf("%s changed cwd to %q, want %q", tc.name, got, orig)
		}
	}
}

// EOF: "workdir_test.go"
