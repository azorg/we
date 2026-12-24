// File: "main_test.go"

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/version"
)

const entrypointEnv = "WE_TEST_WE_MAIN"

func TestMain(m *testing.M) {
	// Re-execute the instrumented binary to exercise main's real os.Exit.
	if os.Getenv(entrypointEnv) == "1" {
		main()
		panic("we main returned without exiting")
	}
	os.Exit(m.Run())
}

func TestEntrypoint(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "invalid.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{entrypointEnv + "=1", "WE_SESSION_DIR=" + filepath.Join(dir, "sessions")}
	// Send child counters to the same directory that go test reads.
	if testing.CoverMode() != "" {
		coverDir := os.Getenv("GOCOVERDIR")
		if coverDir == "" {
			coverDir = t.TempDir()
		}
		env = append(env, "GOCOVERDIR="+coverDir)
	}
	cases := []struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{name: "no arguments with redirected streams"},
		{name: "version", args: []string{"--version"}, stdout: "we " + version.BuildInfo() + "\n"},
		{name: "usage error", args: []string{"--resume"}, code: 2, stderr: "we: --resume requires a session id\n"},
		{name: "export failure", args: []string{"--export", "invalid.jsonl", "-"}, code: 1, stderr: "we --export: session: invalid header\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, tc.args...)
			cmd.Dir = dir
			cmd.Env = env
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			code := 0
			if err := cmd.Run(); err != nil {
				var exit *exec.ExitError
				if ctx.Err() != nil || !errors.As(err, &exit) {
					t.Fatalf("run we %v: %v (context: %v)", tc.args, err, ctx.Err())
				}
				code = exit.ExitCode()
			}
			if code != tc.code || stderr.String() != tc.stderr {
				t.Fatalf("(exit, stderr) = (%d, %q), want (%d, %q); stdout = %q", code, stderr.String(), tc.code, tc.stderr, stdout.String())
			}
			if len(tc.args) == 0 {
				for _, section := range []string{"\nUsage:\n  we ", "\nCommands:\n", "\nExamples:\n"} {
					if !strings.Contains(stdout.String(), section) {
						t.Errorf("help missing %q: %q", section, stdout.String())
					}
				}
			} else if stdout.String() != tc.stdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tc.stdout)
			}
		})
	}
}

// EOF: "main_test.go"
