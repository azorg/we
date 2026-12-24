// File: "main_test.go"

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/version"
)

const entrypointEnv = "WE_TEST_REDACT_MAIN"

func TestMain(m *testing.M) {
	// Re-execute the instrumented binary to exercise main's real os.Exit.
	if os.Getenv(entrypointEnv) == "1" {
		main()
		panic("redact main returned without exiting")
	}
	os.Exit(m.Run())
}

func TestEntrypoint(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const known = "__WE_" + "1234_MARKED_1__"
	const unknown = "__WE_" + "abcd_MARKED_2__"
	const source = "sample value"
	fixture := `{"version":1,"entries":[{"source":"` + source + `","token":"` + known + `","kind":"MARKED"}]}`
	if err := os.WriteFile(filepath.Join(dir, "map.json"), []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{entrypointEnv + "=1", "LOG_FORMAT=json"}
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
		stdin  string
		code   int
		stdout string
		msg    string
		detail string
		count  int
	}{
		{name: "version", args: []string{"--version"}, stdout: "redact " + version.BuildInfo() + "\n"},
		{
			name: "restore from stdin", args: []string{"restore", "-d", "map.json"},
			stdin: "Known: " + known + "\r\n", stdout: "Known: " + source + "\r\n",
		},
		{
			name: "unresolved token", args: []string{"restore", "-d", "map.json", "-"},
			stdin: known + " " + unknown + "\n", code: 1, stdout: source + " " + unknown + "\n",
			msg: "unresolved placeholder tokens preserved", count: 1,
		},
		{
			name: "strict rejects unresolved token", args: []string{"restore", "--strict", "-d", "map.json"},
			stdin: known + " " + unknown + "\n", code: 2,
			msg: "redact failed", detail: "unresolved placeholder tokens remain (--strict)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, tc.args...)
			cmd.Dir = dir
			cmd.Env = env
			cmd.Stdin = strings.NewReader(tc.stdin)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			code := 0
			if err := cmd.Run(); err != nil {
				var exit *exec.ExitError
				if ctx.Err() != nil || !errors.As(err, &exit) {
					t.Fatalf("run redact %v: %v (context: %v)", tc.args, err, ctx.Err())
				}
				code = exit.ExitCode()
			}
			if code != tc.code || stdout.String() != tc.stdout {
				t.Fatalf("(exit, stdout) = (%d, %q), want (%d, %q); stderr = %q", code, stdout.String(), tc.code, tc.stdout, stderr.String())
			}
			if tc.msg == "" {
				if stderr.Len() != 0 {
					t.Fatalf("stderr = %q, want empty", stderr.String())
				}
				return
			}
			var record struct {
				Level string `json:"level"`
				Msg   string `json:"msg"`
				Error string `json:"error"`
				Count int    `json:"count"`
			}
			if err := json.Unmarshal(stderr.Bytes(), &record); err != nil {
				t.Fatalf("stderr is not a single JSON diagnostic: %v; got %q", err, stderr.String())
			}
			if record.Level != "ERROR" || record.Msg != tc.msg || record.Error != tc.detail || record.Count != tc.count {
				t.Errorf("diagnostic = %+v, want level ERROR, message %q, error %q, count %d", record, tc.msg, tc.detail, tc.count)
			}
			for _, value := range []string{known, unknown, source} {
				if strings.Contains(stderr.String(), value) {
					t.Errorf("stderr exposed input data: %q", stderr.String())
				}
			}
		})
	}
}

// EOF: "main_test.go"
