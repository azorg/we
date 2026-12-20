// File: "cmd_test.go"

package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func runMain(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, err bytes.Buffer
	code := Main(append([]string{"we"}, args...), IO{Stdout: &out, Stderr: &err})
	return code, out.String(), err.String()
}

func Test_Main_VersionFlag(t *testing.T) {
	code, out, errOut := runMain(t, "--version")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut)
	}
	if !strings.HasPrefix(out, "we ") {
		t.Errorf("stdout = %q, want prefix %q", out, "we ")
	}
	if !strings.Contains(out, "0.0.0") && !strings.Contains(out, "0.0.1") {
		t.Errorf("stdout = %q, want version number", out)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want empty", errOut)
	}
}

func Test_Main_VersionCommand(t *testing.T) {
	code, out, _ := runMain(t, "version")
	if code != 0 || !strings.HasPrefix(out, "we ") {
		t.Fatalf("version command: code=%d out=%q", code, out)
	}
	code, out, _ = runMain(t, "-v")
	if code != 0 || !strings.HasPrefix(out, "we ") {
		t.Fatalf("-v: code=%d out=%q", code, out)
	}
}

func Test_Main_Help(t *testing.T) {
	for _, arg := range []string{"--help", "-h", "help"} {
		code, out, errOut := runMain(t, arg)
		if code != 0 {
			t.Fatalf("%s: code=%d want 0 (stderr=%q)", arg, code, errOut)
		}
		if !strings.Contains(out, "Usage:") || !strings.Contains(out, "version") {
			t.Errorf("%s: stdout missing usage/version: %q", arg, out)
		}
	}
}

func Test_Main_NoArgsShowsUsage(t *testing.T) {
	code, out, errOut := runMain(t)
	if code != 0 || errOut != "" {
		t.Fatalf("no args: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(out, "Usage:") {
		t.Errorf("no args stdout missing Usage: %q", out)
	}
}

func Test_Main_Errors(t *testing.T) {
	code, out, errOut := runMain(t, "--bogus")
	if code != 2 || out != "" || !strings.Contains(errOut, "flag provided but not defined") {
		t.Errorf("--bogus: code=%d out=%q err=%q", code, out, errOut)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	code, out, errOut = runMain(t, "--bogus-run-flag")
	if code != 2 || out != "" || !strings.Contains(errOut, "flag provided but not defined") {
		t.Errorf("--bogus-run-flag: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "hello")
	if code != 2 || !strings.Contains(errOut, "no model configured") {
		t.Errorf("default prompt: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "version", "extra")
	if code != 2 || out != "" || !strings.Contains(errOut, "unexpected argument") {
		t.Errorf("version extra: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_AppInterface(t *testing.T) {
	var app App = versionApp{}
	if app.Name() != "version" || app.Description() == "" {
		t.Errorf("versionApp metadata = %q / %q", app.Name(), app.Description())
	}
	var c App = component{}
	if c.Name() != "we" {
		t.Errorf("component.Name() = %q", c.Name())
	}
}

// EOF: "cmd_test.go"

func Test_Main_GlobalAgentDir(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	code, out, errOut := runMain(t, "--agent-dir", dir1, "config", "path")
	if code != 0 || strings.TrimSpace(out) != filepath.Join(dir1, "config.yaml") {
		t.Fatalf("global --agent-dir config path: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "--agent-dir="+dir2, "config", "path")
	if code != 0 || strings.TrimSpace(out) != filepath.Join(dir2, "config.yaml") {
		t.Fatalf("global --agent-dir= config path: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "--agent-dir")
	if code != 2 || out != "" || !strings.Contains(errOut, "requires a directory") {
		t.Fatalf("missing --agent-dir value: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "--agent-dir=", "version")
	if code != 2 || !strings.Contains(errOut, "requires a directory") {
		t.Fatalf("empty --agent-dir=: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "--agent-dir", dir1, "--version")
	if code != 0 || !strings.HasPrefix(out, "we ") {
		t.Fatalf("global --agent-dir version: code=%d out=%q err=%q", code, out, errOut)
	}
}
