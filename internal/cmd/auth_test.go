// File: "auth_test.go"

package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func Test_Main_AuthSurface(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	code, out, errOut := runMainWithIO(t, "", "config", "models", "provider", "add", "anthropic", "--api", "anthropic-messages", "--api-key-env", "ANTHROPIC_API_KEY")
	if code != 0 {
		t.Fatalf("provider add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "anthropic", "claude-test")
	if code != 0 {
		t.Fatalf("model add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "auth", "check", "--json")
	if code != 1 {
		t.Fatalf("check missing: code=%d out=%q err=%q", code, out, errOut)
	}
	var report struct {
		OK        bool `json:"ok"`
		Providers []struct {
			Provider   string `json:"provider"`
			Credential bool   `json:"credential"`
			Required   bool   `json:"required"`
		} `json:"providers"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || report.OK || len(report.Providers) == 0 {
		t.Fatalf("check json = %q err=%v", out, err)
	}
	// login stores a key from stdin without leaking it in output.
	code, out, errOut = runMainWithIO(t, "secret-anthropic\n", "config", "auth", "login", "--provider", "anthropic", "--api-key-stdin")
	if code != 0 || strings.Contains(out, "secret-anthropic") || strings.Contains(errOut, "secret-anthropic") {
		t.Fatalf("login: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "auth", "check", "--json")
	if code != 0 || !strings.Contains(out, `"ok": true`) || strings.Contains(out, "secret-anthropic") {
		t.Fatalf("check after login: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "auth", "status", "--provider", "anthropic")
	if code != 0 || !strings.Contains(out, "stored: yes") || strings.Contains(out, "secret-anthropic") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "auth", "print-api-key", "--provider", "anthropic")
	if code != 0 || strings.TrimSpace(out) != "secret-anthropic" {
		t.Fatalf("print-api-key: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "auth", "print-bearer-token", "--provider", "anthropic")
	if code != 0 || strings.TrimSpace(out) != "secret-anthropic" {
		t.Fatalf("print-bearer-token: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "auth", "logout", "--provider", "anthropic")
	if code != 0 {
		t.Fatalf("logout: code=%d err=%q", code, errOut)
	}
	code, _, _ = runMainWithIO(t, "", "config", "auth", "print-api-key", "--provider", "anthropic")
	if code != 1 {
		t.Fatalf("print after logout code=%d, want 1", code)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "auth", "check", "--provider", "missing")
	if code != 1 || !strings.Contains(errOut, "unknown provider") {
		t.Fatalf("check unknown: code=%d err=%q", code, errOut)
	}
}
