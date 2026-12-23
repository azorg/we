// File: "ext_plan_mode_test.go"

package cmd

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

const planModeMockFirst = `{"id":"m1","type":"message","role":"assistant","model":"m1","content":[` +
	`{"type":"tool_use","id":"t1","name":"write","input":{"path":"note.txt","content":"x"}},` +
	`{"type":"tool_use","id":"t2","name":"bash","input":{"command":"echo bad > bash.txt"}}],` +
	`"stop_reason":"tool_use"}`

const planModeMockDone = `{"id":"m2","type":"message","role":"assistant","model":"m1",` +
	`"content":[{"type":"text","text":"blocked"}],"stop_reason":"end_turn"}`

func planModeExtensionPath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "extensions", "plan-mode"))
	if err != nil {
		t.Fatalf("resolve plan-mode extension path: %v", err)
	}
	if _, err := os.Stat(filepath.Join(path, "manifest.yaml")); err != nil {
		t.Fatalf("plan-mode extension missing: %v", err)
	}
	return path
}

// TestRunPlanModeBlocksWriteTools checks that the real extension host wires
// the plan-mode tool filter so write and bash tool calls do not execute while
// plan mode is active, while the same calls succeed without plan mode.
func TestRunPlanModeBlocksWriteTools(t *testing.T) {
	extPath := planModeExtensionPath(t)
	for _, tc := range []struct {
		name       string
		planFlag   bool
		wantFiles  bool
		wantCalls  int32
		wantOutput string
	}{
		{"plan-blocks-write-and-bash", true, false, 2, "blocked"},
		{"normal-allows-write", false, true, 2, "blocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("WE_AGENT_DIR", t.TempDir())
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if calls.Add(1) == 1 {
					_, _ = fmt.Fprint(w, planModeMockFirst)
					return
				}
				_, _ = fmt.Fprint(w, planModeMockDone)
			}))
			defer srv.Close()
			args := []string{"we", "run", "--auto", "--no-session", "--extension", extPath,
				"--provider", "anthropic-messages", "--model", "m1", "--api-key", "k",
				"--base-url", srv.URL}
			if tc.planFlag {
				args = append(args, "--plan")
			}
			args = append(args, "hi")
			var out, errOut bytes.Buffer
			code := Main(args, IO{Stdout: &out, Stderr: &errOut})
			if code != 0 {
				t.Fatalf("run code=%d out=%q err=%q", code, out.String(), errOut.String())
			}
			if calls.Load() != tc.wantCalls {
				t.Fatalf("model calls = %d, want %d", calls.Load(), tc.wantCalls)
			}
			if got := out.String(); !bytes.Contains([]byte(got), []byte(tc.wantOutput)) {
				t.Errorf("output = %q, want %q", got, tc.wantOutput)
			}
			_, noteErr := os.Stat(filepath.Join(dir, "note.txt"))
			_, bashErr := os.Stat(filepath.Join(dir, "bash.txt"))
			if tc.wantFiles {
				if noteErr != nil {
					t.Fatalf("note.txt not written in normal mode: %v", noteErr)
				}
				if bashErr != nil {
					t.Fatalf("bash.txt not written in normal mode: %v", bashErr)
				}
			} else {
				if !os.IsNotExist(noteErr) {
					t.Fatalf("plan mode executed write (note.txt): %v", noteErr)
				}
				if !os.IsNotExist(bashErr) {
					t.Fatalf("plan mode executed bash (bash.txt): %v", bashErr)
				}
			}
		})
	}
}

// EOF: "ext_plan_mode_test.go"
