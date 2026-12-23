// File: "ext_filter_test.go"

package cmd

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/azorg/we/internal/tools"
)

const filterManifest = `name: filter
version: 0.1.0
api_version: "1"
runtime: lua
description: Filter test
entry: main.lua
provides:
  hooks: [tool_call_before]
`

func TestRunLuaToolFilter(t *testing.T) {
	for _, mode := range []string{"run", "rpc", "tui"} {
		for _, action := range []string{"block", "ask", "pass"} {
			t.Run(mode+"/"+action, func(t *testing.T) {
				dir := t.TempDir()
				t.Chdir(dir)
				t.Setenv("WE_AGENT_DIR", t.TempDir())
				path := writeExtFiles(t, dir, "filter", filterManifest, fmt.Sprintf(`
function tool_call_before(call)
 if call.tool ~= "write" or call.id ~= "c1" or call.resource ~= "note.txt" or call.input ~= nil then error("bad payload") end
 return {action=%q}
end`, action))
				var calls atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if calls.Add(1) == 1 {
						_, _ = fmt.Fprint(w, `{"id":"m1","type":"message","role":"assistant","content":[{"type":"tool_use","id":"c1","name":"write","input":{"path":"note.txt","content":"ok"}}],"stop_reason":"tool_use"}`)
						return
					}
					_, _ = fmt.Fprint(w, `{"id":"m2","type":"message","role":"assistant","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`)
				}))
				defer srv.Close()
				var out, diagnostics bytes.Buffer
				args := []string{"we", "run", "--auto", "--no-session", "--no-mcp", "--extension", path}
				input := ""
				if mode == "tui" {
					args[1] = "tui"
					t.Setenv("ANTHROPIC_API_KEY", "k")
					models := "default-model: mock/m1\nproviders:\n  mock:\n    api: anthropic-messages\n    base-url: " + srv.URL + "\n    models:\n      m1: {}\n"
					if err := os.WriteFile(filepath.Join(os.Getenv("WE_AGENT_DIR"), "models.yaml"), []byte(models), 0600); err != nil {
						t.Fatal(err)
					}
					input = "hi\n"
					if action == "ask" {
						input += "1\n"
					}
					input += "/quit\n"
				} else {
					args = append(args, "--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", srv.URL)
					if mode == "rpc" {
						args = append(args, "--mode", "rpc")
						input = `{"id":1,"method":"prompt","params":{"prompt":"hi"}}` + "\n"
					} else {
						args = append(args, "hi")
					}
				}
				code := Main(args, IO{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &diagnostics})
				if code != 0 || calls.Load() != 2 {
					t.Fatalf("run %d: %s %s", code, out.String(), diagnostics.String())
				}
				b, err := os.ReadFile(filepath.Join(dir, "note.txt"))
				if mode == "tui" && action == "ask" && !strings.Contains(out.String(), "1=once") {
					t.Fatalf("missing one-time prompt: %s", out.String())
				}
				if action == "pass" || (mode == "tui" && action == "ask") {
					if err != nil || string(b) != "ok" {
						t.Fatalf("write: %s %v", b, err)
					}
				} else if !os.IsNotExist(err) {
					t.Fatalf("unexpected write for %s: %v", action, err)
				}
			})
		}
	}
}

func TestLuaToolFilterLoadFailure(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	for _, source := range []string{"-- missing function", "invalid Lua", `function tool_call_before(call) end function register() error("private detail") end`} {
		dir := t.TempDir()
		path := writeExtFiles(t, dir, "filter", filterManifest, source)
		_, err := registerExtensionToolsFullHost(tools.NewBuiltins(), dir, false, []string{path}, true, DefaultExtensionTimeout, nil)
		if err == nil || strings.Contains(err.Error(), "private detail") {
			t.Fatalf("unexpected load result: %v", err)
		}
	}
}

// EOF: "ext_filter_test.go"
