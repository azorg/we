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
	"sync"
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

// voiceOutputProbe checks the event log when a complete line reaches the writer.
type voiceOutputProbe struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	path   string
	first  bool
	before bool
}

func (w *voiceOutputProbe) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(data)
	if !w.first && bytes.Contains(w.buf.Bytes(), []byte("first second")) {
		w.first = true
		raw, readErr := os.ReadFile(w.path)
		w.before = readErr == nil && bytes.Contains(raw, []byte("first second"))
	}
	return n, err
}

// TestVoiceFinalEvents exercises the real TUI-to-Lua dispatcher without TTS.
func TestVoiceFinalEvents(t *testing.T) {
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_SESSION_DIR", filepath.Join(home, "sessions"))
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Chdir(ws)
	writeExtFiles(t, filepath.Join(home, "ext"), "finalprobe", `name: finalprobe
version: 1.0.0
api-version: '1'
runtime: lua
entry: main.lua
description: Final reply event fixture
permissions:
  fs: {write: [settled.json]}
provides:
  hooks: [agent_start, message_end, agent_settled]
`, `
local pending, active, runs = nil, false, {}
function register()
 return {tools={{name="probe_noop",description="noop",schema={type="object"}}}}
end
function invoke() return {ok=true} end
function event(name, p)
 if name=="agent_start" then active=true;pending=nil end
 if name=="message_end" and p.role=="assistant" then
  pending=nil
  if p.tool_calls==0 and not p.partial and type(p.text)=="string" then pending=p.text end
 end
 if name=="agent_settled" then
  local text=""
  if active and p.reason=="completed" and pending then text=pending end
  active=false;pending=nil
  runs[#runs+1]={text=text,reason=p.reason,continuations=p.token_continuations,tools=p.tool_calls}
  we.fs.write("settled.json",json.encode(runs))
 end
end`)
	replies := []string{
		`{"choices":[{"message":{"role":"assistant","content":"first "},"finish_reason":"length"}]}`,
		`{"choices":[{"message":{"role":"assistant","content":"second"},"finish_reason":"stop"}]}`,
		`{"choices":[{"message":{"role":"assistant","content":"do not read","tool_calls":[{"id":"probe1","type":"function","function":{"name":"probe_noop","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
		`{"choices":[{"message":{"role":"assistant","content":"after tool"},"finish_reason":"stop"}]}`,
		`{"choices":[{"message":{"role":"assistant","content":"partial"},"finish_reason":"length"}]}`,
		`{"choices":[{"message":{"role":"assistant","content":""},"finish_reason":"length"}]}`,
		`{"choices":[{"message":{"role":"assistant","content":"recovered"},"finish_reason":"stop"}]}`,
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		n := int(calls.Add(1)) - 1
		if n >= len(replies) {
			http.Error(w, "extra request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, replies[n])
	}))
	defer server.Close()
	models := "default-model: mock/m\nproviders:\n  mock:\n    api: openai-completions\n    base-url: " + server.URL + "\n    models: {m: {}}\n"
	if err := os.WriteFile(filepath.Join(home, "models.yaml"), []byte(models), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var errs bytes.Buffer
	out := voiceOutputProbe{path: filepath.Join(ws, "settled.json")}
	code := (tuiApp{}).Run(ctx, IO{Stdin: strings.NewReader("continue\ntool\n1\ntruncated\nagain\n/quit\n"), Stdout: &out, Stderr: &errs}, []string{"--approve", "--no-mcp", "--session-id", "final-probe"})
	if code != 0 || int(calls.Load()) != len(replies) {
		t.Fatalf("exit %d calls %d", code, calls.Load())
	}
	raw, err := os.ReadFile(filepath.Join(ws, "settled.json"))
	if err != nil {
		t.Fatal(err)
	}
	var runs []struct {
		Text, Reason         string
		Continuations, Tools int
	}
	if err = json.Unmarshal(raw, &runs); err != nil || len(runs) != 4 {
		t.Fatalf("runs %v: %v", runs, err)
	}
	t.Logf("settled before first complete line: %t", out.before)
	for i, want := range []string{"first second", "after tool", "", "recovered"} {
		if runs[i].Text != want || want != "" && !strings.Contains(out.buf.String(), want) {
			t.Errorf("turn %d: got %q want %q", i, runs[i].Text, want)
		}
	}
	if runs[0].Continuations != 1 || runs[1].Tools != 1 || runs[2].Reason == "completed" {
		t.Errorf("unexpected outcomes: %+v", runs)
	}
}

// EOF: "ext_voice_context_test.go"
