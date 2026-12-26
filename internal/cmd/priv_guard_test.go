// File: "priv_guard_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestPrivGuardTUIStartupAndReset(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_LANG", "en")
	t.Chdir(t.TempDir())
	writeKeylessLocalModels(t, agentDir)
	base := []string{"--no-approve", "--no-session", "--no-mcp"}
	for _, args := range [][]string{{"--priv-guard-off=oops", "tui"}, {"tui", "--priv-guard-off=oops"}} {
		if code, _, errOut := runMainWithIO(t, "", args...); code != 2 || !strings.Contains(errOut, "priv-guard-off") {
			t.Fatalf("invalid flag %v: code=%d err=%q", args, code, errOut)
		}
	}
	for _, flags := range [][]string{{"--priv-guard-off", "tui"}, {"tui", "--priv-guard-off"}, {"--priv-guard-off=true", "tui"}} {
		args := append(append([]string(nil), flags...), base...)
		code, out, errOut := runMainWithIO(t, "/priv-guard\n/priv-guard-on\n/priv-guard\n/quit\n", args...)
		if code != 0 || !strings.Contains(errOut, "warning: priv-guard is OFF") || !strings.Contains(out, "priv-guard: OFF") || strings.Count(out, "priv-guard: ON") != 2 {
			t.Fatalf("%v: code=%d out=%q err=%q", flags, code, out, errOut)
		}
	}
	code, out, errOut := runMainWithIO(t, "/priv-guard\n/quit\n", append([]string{"--priv-guard-off=false", "tui", "--full-access"}, base...)...)
	if code != 0 || !strings.Contains(out, "priv-guard: ON") || strings.Contains(errOut, "priv-guard is OFF") {
		t.Fatalf("fresh process: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestPrivGuardRejectsConfig(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(t.TempDir())
	if err := os.WriteFile(filepath.Join(agentDir, "config.yaml"), []byte("strict-config: true\npriv-guard-off: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runMainWithIO(t, "", "tui", "--no-approve")
	if code == 0 || !strings.Contains(errOut, "priv-guard-off") {
		t.Fatalf("config option accepted: code=%d err=%q", code, errOut)
	}
}

func TestPrivGuardTUIUserShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell fixture")
	}
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_LANG", "en")
	dir := t.TempDir()
	t.Chdir(dir)
	writeKeylessLocalModels(t, agentDir)
	fake := filepath.Join(dir, "sudo")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf fake-sudo-result\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	command := "!" + strconv.Quote(fake) + " true\n"
	input := command + "/priv-guard-off\n" + command + "/priv-guard-on\n" + command + "/quit\n"
	code, out, errOut := runMainWithIO(t, input, "tui", "--no-approve", "--no-session", "--no-mcp")
	if code != 0 || strings.Count(out, "denied by priv-guard") != 2 || strings.Count(out, "fake-sudo-result") != 1 {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestPrivGuardRunModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell fixture")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	dir := t.TempDir()
	t.Chdir(dir)
	fake := filepath.Join(dir, "sudo")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf fake-sudo-result\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		last, _ := json.Marshal(req.Messages[len(req.Messages)-1])
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		if strings.Contains(string(last), "tool_result") {
			_ = enc.Encode(map[string]any{"stop_reason": "end_turn", "content": []map[string]any{{"type": "text", "text": string(last)}}})
			return
		}
		_ = enc.Encode(map[string]any{"stop_reason": "tool_use", "content": []map[string]any{{
			"type": "tool_use", "id": "fake", "name": "bash", "input": map[string]string{"command": strconv.Quote(fake) + " true"},
		}}})
	}))
	defer server.Close()
	base := []string{"--provider", "anthropic-messages", "--model", "m1", "--api-key", "k", "--base-url", server.URL, "--no-session", "--no-approve", "--no-mcp"}
	for _, tc := range []struct {
		name, mode string
		prefix     []string
		full, off  bool
		want       string
	}{
		{"text-default", "text", []string{"run"}, true, false, "denied by priv-guard"},
		{"text-off", "text", []string{"run", "--priv-guard-off"}, true, true, "fake-sudo-result"},
		{"json-off", "json", []string{"--priv-guard-off", "-p"}, true, true, "fake-sudo-result"},
		{"rpc-off", "rpc", []string{"--priv-guard-off", "run"}, true, true, "fake-sudo-result"},
		{"off-without-approval", "text", []string{"-p", "--priv-guard-off"}, false, true, "requires explicit approval"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append(append([]string(nil), tc.prefix...), base...)
			args = append(args, "--mode", tc.mode)
			if tc.full {
				args = append(args, "--full-access")
			}
			var stdin string
			if tc.mode == "rpc" {
				stdin = "{\"method\":\"prompt\",\"prompt\":\"test\"}\n"
			} else {
				args = append(args, "test")
			}
			code, out, errOut := runMainWithIO(t, stdin, args...)
			if code != 0 || !strings.Contains(out, tc.want) || strings.Contains(errOut, "warning: priv-guard is OFF") != tc.off {
				t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
			}
		})
	}
}

// EOF: "priv_guard_test.go"
