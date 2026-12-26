// File: "ext_guard_host_test.go"

package cmd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/azorg/we/internal/tools"
)

// guardRepoDir resolves the real checked-in guard extension directory and
// verifies both source files exist.
func guardRepoDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "extensions", "guard"))
	if err != nil {
		t.Fatalf("guard extension dir: %v", err)
	}
	for _, name := range []string{"manifest.yaml", "main.lua"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("guard extension %s: %v", name, err)
		}
	}
	return dir
}

// guardCopyFiles copies the real guard manifest and Lua source from src into a
// fresh temporary extension directory, so the tests run exactly the checked-in
// code without touching the repository.
func guardCopyFiles(t *testing.T, src string) string {
	t.Helper()
	manifest, err := os.ReadFile(filepath.Join(src, "manifest.yaml"))
	if err != nil {
		t.Fatalf("guard manifest: %v", err)
	}
	script, err := os.ReadFile(filepath.Join(src, "main.lua"))
	if err != nil {
		t.Fatalf("guard main.lua: %v", err)
	}
	if !strings.Contains(string(script), "function tool_call_before(") {
		t.Fatalf("guard main.lua lost its tool_call_before filter")
	}
	if !strings.Contains(string(manifest), "tool_call_before") {
		t.Fatalf("guard manifest lost its tool_call_before hook")
	}
	return writeExtFiles(t, t.TempDir(), "guard", string(manifest), string(script))
}

// TestGuardExtensionRegistersHostToolFilter loads the real extensions/guard
// through the full host loader and asserts the hook is exposed as a single
// named tool filter whose decisions match the guard rules for the exact
// resource strings the host passes for write/edit/bash tool calls.
func TestGuardExtensionRegistersHostToolFilter(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	repoDir := guardRepoDir(t)
	res, err := registerExtensionToolsFullHost(tools.NewBuiltins(), ws, false, []string{repoDir}, true, DefaultExtensionTimeout, nil)
	if err != nil {
		t.Fatalf("register guard: %v", err)
	}
	defer res.cleanup()
	if len(res.warnings) > 0 {
		t.Fatalf("guard load warnings: %v", res.warnings)
	}
	if len(res.filters) != 1 || res.filters[0].Name != "guard" {
		t.Fatalf("filters = %+v, want exactly one guard filter", res.filters)
	}
	check := res.filters[0].Check
	ctx := context.Background()
	cases := []struct {
		tool     string
		resource string
		want     string
	}{
		{"write", "secret/.env", "block"},
		{"write", ".env.local", "block"},
		{"edit", "config/credentials.json", "block"},
		{"write", ".env.example", "pass"},
		{"write", "notes/ok.txt", "pass"},
		{"read", "secret/.env", "pass"},
		{"bash", "rm -rf /", "block"},
		{"bash", "git push --force origin main", "block"},
		{"bash", "echo ok", "pass"},
	}
	for _, tc := range cases {
		if got := check(ctx, "call-1", tc.tool, tc.resource); got != tc.want {
			t.Errorf("guard filter(%q, %q) = %q, want %q", tc.tool, tc.resource, got, tc.want)
		}
	}
}

// guardShimHome prepares a temporary HOME whose .bash_profile puts a fake rm
// first in PATH, and verifies with the same login shell the bash tool uses
// that `rm` really resolves to the shim. Without that proof the guarded
// `rm -rf /` probe is skipped instead of risking execution of the real rm.
func guardShimHome(t *testing.T) (home, marker string, ok bool) {
	t.Helper()
	home = t.TempDir()
	shimDir := filepath.Join(home, "bin")
	marker = filepath.Join(home, "rm-invoked")
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shim := "#!/bin/sh\nprintf 'rm %s\\n' \"$*\" >> '" + marker + "'\nexit 0\n"
	if err := os.WriteFile(filepath.Join(shimDir, "rm"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	profile := fmt.Sprintf("PATH='%s':\"$PATH\"\nexport PATH\n", shimDir)
	if err := os.WriteFile(filepath.Join(home, ".bash_profile"), []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	probe := exec.Command("bash", "-lc", "command -v rm")
	probe.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "LANG=C"}
	out, err := probe.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != filepath.Join(shimDir, "rm") {
		t.Logf("rm shim not active in login shell (err=%v, out=%q): skipping scenario", err, strings.TrimSpace(string(out)))
		return home, marker, false
	}
	return home, marker, true
}

// TestGuardBlocksRealToolCallsInRun drives `we run` with a mock LLM against
// the real guard extension: the host must pass the tool resource to
// tool_call_before and the call must be denied before the tool handler runs.
func TestGuardBlocksRealToolCallsInRun(t *testing.T) {
	repoDir := guardRepoDir(t)
	cases := []struct {
		name    string
		tool    string
		input   string
		blocked bool

		// needsShim guards scenarios that would be destructive if the filter
		// failed to block them.
		needsShim bool
		verify    func(t *testing.T, ws, home, reqBody string)
	}{
		{
			name:    "write_env_blocked",
			tool:    "write",
			input:   `{"path":"secret/.env","content":"guarded"}`,
			blocked: true,
			verify: func(t *testing.T, ws, home, reqBody string) {
				if _, err := os.Stat(filepath.Join(ws, "secret", ".env")); !os.IsNotExist(err) {
					t.Fatalf("guarded path secret/.env was written: %v", err)
				}
				if _, err := os.Stat(filepath.Join(ws, "secret")); !os.IsNotExist(err) {
					t.Fatalf("guarded write created secret/ directory: %v", err)
				}
			},
		},
		{
			name:  "write_notes_allowed",
			tool:  "write",
			input: `{"path":"notes/ok.txt","content":"ok"}`,
			verify: func(t *testing.T, ws, home, reqBody string) {
				b, err := os.ReadFile(filepath.Join(ws, "notes", "ok.txt"))
				if err != nil || string(b) != "ok" {
					t.Fatalf("allowed write notes/ok.txt = %q err=%v", b, err)
				}
			},
		},
		{
			name:      "bash_rm_rf_root_blocked",
			tool:      "bash",
			input:     `{"command":"rm -rf /"}`,
			blocked:   true,
			needsShim: true,
			verify: func(t *testing.T, ws, home, reqBody string) {
				if _, err := os.Stat(filepath.Join(home, "rm-invoked")); !os.IsNotExist(err) {
					t.Fatalf("guarded rm command reached the rm shim: %v", err)
				}
			},
		},
		{
			name:  "bash_echo_allowed",
			tool:  "bash",
			input: `{"command":"echo bash-ok-$((1+1))"}`,
			verify: func(t *testing.T, ws, home, reqBody string) {
				if !strings.Contains(reqBody, "bash-ok-2") {
					t.Fatalf("allowed bash command did not run: tool_result body = %s", reqBody)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			t.Chdir(ws)
			home := t.TempDir()
			markerPath := ""
			if tc.needsShim {
				var ok bool
				home, markerPath, ok = guardShimHome(t)
				if !ok {
					t.Skip("login shell does not honour the rm shim; refusing to run a destructive probe")
				}
			}
			t.Setenv("HOME", home)
			t.Setenv("WE_AGENT_DIR", t.TempDir())
			guardDir := guardCopyFiles(t, repoDir)

			var mu sync.Mutex
			var bodies []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				mu.Lock()
				bodies = append(bodies, string(raw))
				call := len(bodies)
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if call == 1 {
					_, _ = fmt.Fprintf(w, `{"id":"m1","type":"message","role":"assistant","content":[{"type":"tool_use","id":"c1","name":%q,"input":%s}],"stop_reason":"tool_use"}`, tc.tool, tc.input)
					return
				}
				_, _ = fmt.Fprint(w, `{"id":"m2","type":"message","role":"assistant","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`)
			}))
			defer srv.Close()

			var out, diagnostics bytes.Buffer
			args := []string{"we", "run", "--auto", "--priv-guard-off", "--no-session", "--no-mcp", "--extension", guardDir,
				"--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", srv.URL, "hi"}
			if code := Main(args, IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &diagnostics}); code != 0 {
				t.Fatalf("run exit %d: %s %s", code, out.String(), diagnostics.String())
			}
			if !strings.Contains(out.String(), "done") {
				t.Fatalf("assistant text missing: stdout=%q stderr=%q", out.String(), diagnostics.String())
			}
			mu.Lock()
			got := append([]string(nil), bodies...)
			mu.Unlock()
			if len(got) != 2 {
				t.Fatalf("llm calls = %d, want 2 (tool call then final answer): %v", len(got), got)
			}
			reqBody := got[1]
			blocked := strings.Contains(reqBody, "filter_blocked")
			if blocked != tc.blocked {
				t.Fatalf("guard block = %v, want %v: tool_result body = %s", blocked, tc.blocked, reqBody)
			}
			if tc.blocked && !strings.Contains(reqBody, "permission denied") {
				t.Fatalf("blocked tool_result lacks denial text: %s", reqBody)
			}
			tc.verify(t, ws, home, reqBody)
			if tc.needsShim {
				if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
					t.Fatalf("guarded command executed despite the guard filter: %v", err)
				}
			}
		})
	}
}

// guardDirSnapshot hashes every file of the checked-in guard extension so a
// test can prove loading it directly from the repository left it untouched.
func guardDirSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		sum := sha256.Sum256(data)
		out[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return out
}

// TestGuardLoadLeavesExtensionDirUnchanged loads the real extensions/guard
// directly from the repository path and asserts the load neither creates nor
// rewrites any file of the extension directory.
func TestGuardLoadLeavesExtensionDirUnchanged(t *testing.T) {
	repoDir := guardRepoDir(t)
	before := guardDirSnapshot(t, repoDir)
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	res, err := registerExtensionToolsFullHost(tools.NewBuiltins(), ws, false, []string{repoDir}, true, DefaultExtensionTimeout, nil)
	if err != nil {
		t.Fatalf("register guard: %v", err)
	}
	if got := res.filters[0].Check(context.Background(), "c1", "write", "secret/.env"); got != "block" {
		t.Fatalf("guard filter(write, secret/.env) = %q, want block", got)
	}
	res.cleanup()
	after := guardDirSnapshot(t, repoDir)
	if len(before) != len(after) {
		t.Fatalf("guard extension file count changed: %d -> %d (%v vs %v)", len(before), len(after), before, after)
	}
	for name, sum := range before {
		if after[name] != sum {
			t.Fatalf("guard extension file %s changed: %s -> %s", name, sum, after[name])
		}
	}
}

// EOF: "ext_guard_host_test.go"
