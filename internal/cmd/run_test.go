// File: "run_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func Test_Main_RunCommand(t *testing.T) {
	var gotPath string
	var gotReq llm.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("x-api-key = %q", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("x-opencode-session") == "" {
			t.Errorf("missing x-opencode-session")
		}
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"Привет!"}]}`))
	}))
	defer srv.Close()

	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--api-key", "test-key", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "привет"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != "Привет!" {
		t.Errorf("stdout = %q, want Привет!", out.String())
	}
	if gotPath != "/v1/messages" || gotReq.Model != "m1" || len(gotReq.Messages) != 1 {
		t.Errorf("request: path=%q req=%+v", gotPath, gotReq)
	}
}

func Test_Main_PrintAlias(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_API_KEY", "env-key")
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "-p", "--provider", "anthropic-messages", "--model", "m1", "--base-url", srv.URL, "привет"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "ok" {
		t.Fatalf("-p: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func Test_Main_RunMissingKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("WE_PROVIDER", "anthropic-messages")
	t.Setenv("WE_MODEL", "m1")
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "привет"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "missing API key") {
		t.Errorf("missing key: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func Test_Main_RunUsageErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "missing prompt") {
		t.Errorf("no prompt: code=%d err=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "run", "hi"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "no model configured") {
		t.Errorf("run hi: code=%d err=%q", code, errOut.String())
	}
}

func Test_Main_RunStepCheckpointAutoContinuesAndSavesSession(t *testing.T) {
	agentDir := t.TempDir()
	sessionDir := filepath.Join(agentDir, "sessions")
	t.Setenv("WE_AGENT_DIR", agentDir)
	var requests int
	var finalReq llm.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if requests == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"tool_1","name":"ls","input":{"path":"."}}],"stop_reason":"tool_use"}`))
			return
		}
		finalReq = req
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"final status"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	code := Main([]string{
		"we", "run", "--provider", "anthropic-messages", "--model", "m1",
		"--api-key", "k", "--base-url", srv.URL,
		"--full-access", "--max-steps", "1", "--session-dir", sessionDir,
		"--session-id", "partial-step-limit", "start work",
	}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.Contains(errOut.String(), "step limit") {
		t.Fatalf("run: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if strings.TrimSpace(out.String()) != "final status" {
		t.Errorf("stdout = %q, want final status", out.String())
	}
	if requests != 2 {
		t.Errorf("provider requests = %d, want 2 (tool step + continued window)", requests)
	}
	if len(finalReq.Tools) == 0 {
		t.Errorf("continued window exposed no tools")
	}
	data, err := os.ReadFile(filepath.Join(sessionDir, "partial-step-limit.jsonl"))
	if err != nil {
		t.Fatalf("partial session not saved: %v", err)
	}
	text := string(data)
	for _, want := range []string{"start work", `"type":"tool_use"`, "final status", `"customType":"run-outcome"`, `"reason":"completed"`, `"windows":2`} {
		if !strings.Contains(text, want) {
			t.Errorf("serialized session missing %q:\n%s", want, text)
		}
	}
}

// EOF: "run_test.go"

func Test_Main_RunSessionContinue(t *testing.T) {
	var requests [][]llm.Message
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		requests = append(requests, req.Messages)
		text := "first"
		if len(requests) > 1 {
			text = "second"
		}
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"` + text + `"}]}`))
	}))
	defer srv.Close()

	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", srv.URL, "--session-id", "test-session-1", "hi"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "first" {
		t.Fatalf("first run: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "run", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", srv.URL, "--continue", "again"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "second" {
		t.Fatalf("second run: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if len(requests[1]) < 3 {
		t.Errorf("continued request messages = %d, want >= 3", len(requests[1]))
	}
	if got := requests[1][0].Role; got != "user" {
		t.Errorf("first continued role = %q", got)
	}
}

func Test_Main_DefaultPromptCommand(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"default-ok"}]}`))
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Setenv("WE_PROVIDER", "anthropic-messages")
	t.Setenv("WE_MODEL", "m1")
	t.Setenv("WE_BASE_URL", srv.URL)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "--no-session", "--", "-leading-dash prompt"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.TrimSpace(out.String()) != "default-ok" {
		t.Fatalf("default prompt: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(body, "-leading-dash prompt") {
		t.Errorf("request body = %q, want prompt text", body)
	}
}

func Test_Main_RunListModels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code := Main([]string{"we", "config", "models", "provider", "add", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:11434"}, IO{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if code != 0 {
		t.Fatalf("provider add code=%d", code)
	}
	code = Main([]string{"we", "config", "models", "model", "add", "local", "llama3.1", "--tools"}, IO{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if code != 0 {
		t.Fatalf("model add code=%d", code)
	}
	var out, errOut bytes.Buffer
	code = Main([]string{"we", "--list-models", "llama"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || !strings.Contains(out.String(), "local/llama3.1") || strings.Contains(out.String(), "other") {
		t.Fatalf("list models: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "run", "--list-models", "--provider", "missing"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.Contains(out.String(), "local/llama3.1") {
		t.Fatalf("list models provider filter: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func Test_Main_RunMissingSetupHints(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "run", "hello"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "no model configured") || !strings.Contains(errOut.String(), "we config models") || !strings.Contains(errOut.String(), "we tui") {
		t.Fatalf("missing setup hints: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}
