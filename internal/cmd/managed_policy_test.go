// File: "managed_policy_test.go"

package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedPolicyCLI(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_SESSION_DIR", t.TempDir())
	policyPath := filepath.Join(t.TempDir(), "policy.yaml")
	if err := os.WriteFile(policyPath, []byte("version: 1\npermission-mode: ask\ndeny-tools: [write]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_MANAGED_POLICY", policyPath)
	old, _ := os.Getwd()
	if err := os.Chdir(ws); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	// Managed cap rejects raising the configured mode above ask.
	if code, _, errOut := runMainWithIO(t, "", "permissions", "mode", "full-access"); code == 0 || !strings.Contains(errOut, "managed policy caps") {
		t.Fatalf("permissions mode full-access: code=%d err=%q", code, errOut)
	}
	calls := 0
	var secondBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","content":[{"type":"tool_use","id":"t1","name":"write","input":{"path":"x.txt","content":"x"}}],"stop_reason":"tool_use"}`))
			return
		}
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		secondBody = string(buf[:n])
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","content":[{"type":"text","text":"done"}]}`))
	}))
	defer srv.Close()
	code, out, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--auto", "write x")
	if code != 0 || strings.TrimSpace(out) != "done" {
		t.Fatalf("run: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "managed policy caps permission-mode to ask") {
		t.Errorf("missing managed cap warning: %q", errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "x.txt")); err == nil {
		t.Errorf("managed policy deny-tools write was bypassed")
	}
	if !strings.Contains(secondBody, "managed policy") {
		t.Errorf("tool result did not report managed denial: %s", secondBody)
	}
	// Invalid policy fails closed before running.
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_MANAGED_POLICY", bad)
	if code, _, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "x"); code == 0 || !strings.Contains(errOut, "unsupported version") {
		t.Errorf("invalid managed policy: code=%d err=%q", code, errOut)
	}
}

// EOF: "managed_policy_test.go"
