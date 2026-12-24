// File: "request_append_test.go"

package cmd

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLuaRequestAppendFrontends(t *testing.T) {
	for _, mode := range []string{"preview", "run", "rpc", "tui"} {
		t.Run(mode, func(t *testing.T) {
			t.Chdir(t.TempDir())
			home := t.TempDir()
			t.Setenv("WE_AGENT_DIR", home)
			t.Setenv("ANTHROPIC_API_KEY", "k")
			path := writeExtFiles(t, home, "extra", `name: extra
version: 1.0.0
runtime: lua
entry: main.lua
description: Request additions
api_version: "1"
permissions:
  request-append: [input, context]
`, `function request_append(stage,data)
 if stage == "input" and data.prompt == "hello" then return {append="INPUT-EXTRA"} end
 if stage == "context" and data.step == 0 then return {append="STEP-EXTRA"} end
 error("bad stage")
end`)
			bodies := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				select {
				case bodies <- string(data):
				default:
					t.Error("unexpected retry")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, `{"id":"m1","type":"message","role":"assistant","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`)
			}))
			defer srv.Close()
			models := "default-model: mock/m1\nproviders:\n  mock:\n    api: anthropic-messages\n    base-url: " + srv.URL + "\n    models:\n      m1: {}\n"
			if err := os.WriteFile(filepath.Join(home, "models.yaml"), []byte(models), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"we", "run", "--no-session", "--no-mcp", "--extension", path}
			stdin := ""
			switch mode {
			case "preview":
				args = append(args, "--preview-request", "hello")
			case "run":
				args = append(args, "hello")
			case "rpc":
				args = append(args, "--mode", "rpc")
				stdin = `{"id":1,"method":"prompt","params":{"prompt":"hello"}}` + "\n"
			case "tui":
				args[1] = "tui"
				stdin = "hello\n/quit\n"
			}
			var out, diag bytes.Buffer
			if code := Main(args, IO{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &diag}); code != 0 {
				t.Fatalf("exit %d: %s", code, diag.String())
			}
			body := out.String()
			if mode == "preview" {
				if len(bodies) != 0 {
					t.Fatal("preview sent request")
				}
			} else {
				select {
				case body = <-bodies:
				default:
					t.Fatalf("no request: %s %s", body, diag.String())
				}
			}
			for _, token := range []string{"INPUT-EXTRA", "STEP-EXTRA"} {
				if strings.Count(body, token) != 1 {
					t.Errorf("expected one %s", token)
				}
			}
		})
	}
}

// EOF: "request_append_test.go"
