// File: "security_test.go"

package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGuardSecretContentAndGitEnv(t *testing.T) {
	dir := t.TempDir()
	secret := "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n"
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "normal.txt"), []byte("hello normal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := NewBuiltins()
	res, err := reg.ExecuteWithPolicy(context.Background(), dir, "read", json.RawMessage(`{"path":"notes.txt"}`), StrictPolicy())
	if err != nil || !res.IsError || !strings.Contains(res.Output, "secret content") {
		t.Fatalf("read secret content = %+v err=%v", res, err)
	}
	res, err = reg.ExecuteWithPolicy(context.Background(), dir, "read", json.RawMessage(`{"path":"notes.txt"}`), AllowAllPolicy())
	if err != nil || res.IsError || !strings.Contains(res.Output, "PRIVATE KEY") {
		t.Fatalf("full-access read secret content = %+v err=%v", res, err)
	}
	res, err = reg.ExecuteWithPolicy(context.Background(), dir, "grep", json.RawMessage(`{"pattern":"PRIVATE"}`), StrictPolicy())
	if err != nil || strings.Contains(res.Output, "PRIVATE") {
		t.Fatalf("grep leaked secret content = %+v err=%v", res, err)
	}
	res, err = reg.ExecuteWithPolicy(context.Background(), dir, "grep", json.RawMessage(`{"pattern":"normal"}`), StrictPolicy())
	if err != nil || !strings.Contains(res.Output, "normal.txt") {
		t.Fatalf("grep normal = %+v err=%v", res, err)
	}
	res, err = reg.ExecuteWithPolicy(context.Background(), dir, "bash", json.RawMessage(`{"command":"env"}`), StrictPolicy())
	if err != nil || res.IsError {
		t.Fatalf("bash env = %+v err=%v", res, err)
	}
	for _, want := range []string{"GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_2=explicit", "GIT_TERMINAL_PROMPT=0"} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("bash env missing safe git setting %q", want)
		}
	}
}

func TestGuardBashProcessGroupTimeout(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	start := time.Now()
	res, err := reg.ExecuteWithPolicy(context.Background(), dir, "bash", json.RawMessage(`{"command":"sleep 30 & echo started; wait","timeout_ms":100}`), StrictPolicy())
	if err != nil || !res.IsError || !strings.Contains(res.Output, "timed out") {
		t.Fatalf("background timeout = %+v err=%v", res, err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("process-group timeout took %s", elapsed)
	}
}

// EOF: "security_test.go"
