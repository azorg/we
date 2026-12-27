// File: "ext_voice_context_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestLuaVoiceContextTUI checks the integration without audio or a remote model.
func TestLuaVoiceContextTUI(t *testing.T) {
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_SESSION_DIR", filepath.Join(home, "sessions"))
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Chdir(ws)
	writeExtFiles(t, filepath.Join(home, "ext"), "speechprobe", `name: speechprobe
version: 1.0.0
api-version: '1'
runtime: lua
entry: main.lua
description: Speech context probe
permissions:
  request-append: [context]
  fs: {write: [heard.json]}
provides:
  hooks: [agent_start, message_end, agent_settled]
`, `
local enabled, pending, heard = false, nil, {}
registerCommand("probe-toggle", {handler=function()
  enabled = not enabled
  return enabled and "enabled" or "disabled"
end})
function request_append(stage, data)
  if enabled and stage == "context" then return {append="VOICE_FORMAT_PROBE"} end
end
function event(name, p)
  if name == "agent_start" then pending = nil end
  if name == "message_end" and p.role == "assistant" and not p.partial and p.tool_calls == 0 then
    pending = p.text
  end
  if name == "agent_settled" then
    if enabled and p.reason == "completed" and pending then
      heard[#heard+1] = pending
      we.fs.write("heard.json", json.encode(heard))
    end
    pending = nil
  end
end`)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		n := calls.Add(1)
		data, err := io.ReadAll(io.LimitReader(req.Body, 1<<20))
		if err != nil {
			t.Error(err)
		}
		count := bytes.Count(data, []byte("VOICE_FORMAT_PROBE"))
		if n == 2 && count != 1 || n != 2 && count != 0 {
			t.Errorf("request %d: unexpected number of transient instructions: %d", n, count)
		}
		w.Header().Set("Content-Type", "application/json")
		if n == 2 {
			_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Пример ответа"},"finish_reason":"stop"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"silent"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	models := "default-model: mock/m\nproviders:\n  mock:\n    api: openai-completions\n    base-url: " + server.URL + "\n    models: {m: {}}\n"
	if err := os.WriteFile(filepath.Join(home, "models.yaml"), []byte(models), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var out, errs bytes.Buffer
	input := strings.NewReader("one\n/probe-toggle\ntwo\n/probe-toggle\nthree\n/quit\n")
	code := (tuiApp{}).Run(ctx, IO{Stdin: input, Stdout: &out, Stderr: &errs}, []string{"--approve", "--no-mcp", "--session-id", "speech-probe"})
	if code != 0 || calls.Load() != 3 || !strings.Contains(out.String(), "Пример ответа") || strings.Contains(out.String(), "VOICE_FORMAT_PROBE") {
		t.Fatalf("exit=%d requests=%d; expected three turns and a visible reply without the transient instruction", code, calls.Load())
	}
	data, err := os.ReadFile(filepath.Join(ws, "heard.json"))
	if err != nil {
		t.Fatal(err)
	}
	var heard []string
	if err := json.Unmarshal(data, &heard); err != nil || len(heard) != 1 || heard[0] != "Пример ответа" {
		t.Fatalf("unexpected settled response: count=%d error=%v", len(heard), err)
	}
}

// EOF: "ext_voice_context_test.go"
