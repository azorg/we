// File: "sandbox_symlink_test.go"

package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_OS_SandboxMaskSymlinkedAgentDir(t *testing.T) {
	if SandboxKind() != "linux-bwrap" {
		t.Skip("bubblewrap sandbox not available on this host")
	}
	// The fake home must live outside /tmp, which bwrap replaces with a tmpfs.
	home, err := os.MkdirTemp("/var/tmp", "we-sandbox-home-")
	if err != nil {
		t.Skipf("no /var/tmp for symlinked home fixture: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	realAgent := filepath.Join(home, "real-we")
	if err := os.MkdirAll(realAgent, 0o700); err != nil {
		t.Fatal(err)
	}
	linkAgent := filepath.Join(home, ".we")
	if err := os.Symlink(realAgent, linkAgent); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realAgent, "auth.yaml"), []byte("secret: value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("WE_AGENT_DIR", linkAgent)
	dir := t.TempDir()
	reg := NewBuiltins()
	ctx := context.Background()
	res, err := reg.Execute(ctx, dir, "bash", json.RawMessage(`{"command":"echo sandbox-ok"}`))
	if err != nil || res.IsError || strings.TrimSpace(res.Output) != "sandbox-ok" {
		t.Fatalf("bash under sandbox with symlinked agent dir: %+v err=%v", res, err)
	}
	raw, _ := json.Marshal(map[string]string{"command": "cat " + filepath.Join(linkAgent, "auth.yaml")})
	res, _ = reg.Execute(ctx, dir, "bash", json.RawMessage(raw))
	if res.Output != "" && strings.Contains(res.Output, "secret: value") {
		t.Errorf("symlinked agent auth file readable under sandbox: %+v", res)
	}
}

// EOF: "sandbox_symlink_test.go"
