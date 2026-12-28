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
	early  bool
}

func (w *voiceOutputProbe) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(data)
	if !w.first && bytes.Contains(w.buf.Bytes(), []byte("first second")) {
		w.first = true
		_, err := os.Stat(filepath.Join(filepath.Dir(w.path), "presented.json"))
		w.early = err == nil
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
  fs: {write: [settled.json, presented.json]}
provides:
  hooks: [agent_start, message_end, agent_settled, response_presented]
`, `
local presented={}
registerMessageRenderer("assistant_markdown", {handler=function(args)
 return "Visible: " .. args.input.text
end})
local pending, active, runs = nil, false, {}
function register()
 return {tools={{name="probe_noop",description="noop",schema={type="object"}}}}
end
function invoke() return {ok=true} end
function event(name, p)
 if name=="response_presented" then
  presented[#presented+1]=p
  we.fs.write("presented.json",json.encode(presented))
 end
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
	if out.early {
		t.Fatal("presentation hook fired before writer returned")
	}
	data, err := os.ReadFile(filepath.Join(ws, "presented.json"))
	if err != nil {
		t.Fatal(err)
	}
	var shown []map[string]any
	if err = json.Unmarshal(data, &shown); err != nil || len(shown) != 3 {
		t.Fatalf("presentation count=%d error=%v", len(shown), err)
	}
	seen := map[string]bool{}
	for i, want := range []string{"first second", "after tool", "recovered"} {
		p := shown[i]
		id, _ := p["turn_id"].(string)
		if id == "" || seen[id] || p["session_id"] != "final-probe" || p["reason"] != "completed" || p["text"] != want || p["display_text"] != "Visible: "+want || !strings.Contains(out.buf.String(), "Visible: "+want) {
			t.Errorf("unexpected presentation %d: %v", i, p)
		}
		seen[id] = true
	}
	for i, want := range []string{"first second", "after tool", "", "recovered"} {
		if runs[i].Text != want || want != "" && !strings.Contains(out.buf.String(), want) {
			t.Errorf("turn %d: got %q want %q", i, runs[i].Text, want)
		}
	}
	if runs[0].Continuations != 1 || runs[1].Tools != 1 || runs[2].Reason == "completed" {
		t.Errorf("unexpected outcomes: %+v", runs)
	}
}

type shortPresentationWriter struct{}

func (shortPresentationWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

func TestPresentationCLI(t *testing.T) {
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_SESSION_DIR", filepath.Join(home, "sessions"))
	t.Chdir(ws)
	writeExtFiles(t, filepath.Join(home, "ext"), "cliprobe", `name: cliprobe
version: 1.0.0
api-version: '1'
runtime: lua
entry: main.lua
description: Presentation fixture
permissions:
  fs: {write: [present.txt]}
provides:
  hooks: [response_presented]
`, `function event(name,p)
 if name=="response_presented" then we.fs.write("present.txt", p.frontend..":"..p.text) end
end`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	for _, tc := range []struct {
		out  io.Writer
		want bool
	}{{shortPresentationWriter{}, false}, {&bytes.Buffer{}, true}} {
		var errs bytes.Buffer
		code := Main([]string{"we", "run", "--auto", "--no-session", "--provider", "openai-completions", "--model", "m", "--base-url", srv.URL, "hi"}, IO{Stdout: tc.out, Stderr: &errs})
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errs.String())
		}
		data, err := os.ReadFile(filepath.Join(ws, "present.txt"))
		if tc.want && (err != nil || string(data) != "cli:done") || !tc.want && !os.IsNotExist(err) {
			t.Fatalf("unexpected CLI delivery: %q %v", data, err)
		}
	}
	if err := new(extHost).enqueueEvent("response_presented", nil); err == nil {
		t.Fatal("reserved event accepted")
	}
}

// EOF: "ext_voice_context_test.go"
