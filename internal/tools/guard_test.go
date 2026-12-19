// File: "guard_test.go"

package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_GuardBashCommandDenials(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		cmd  string
		want string
	}{
		{"sudo", "sudo ls", "privilege escalation"},
		{"su", "su - root", "privilege escalation"},
		{"doas", "doas id", "privilege escalation"},
		{"pkexec", "pkexec id", "privilege escalation"},
		{"rm-root", "rm -rf /", "recursive delete"},
		{"rm-home", "rm -rf ~", "recursive delete"},
		{"rm-parent", "rm -rf ..", "recursive delete"},
		{"rm-workspace", "rm -rf .", "recursive delete"},
		{"dd", "dd if=/dev/zero of=/dev/sda", "destructive"},
		{"mkfs", "mkfs.ext4 /dev/sda1", "destructive"},
		{"shutdown", "shutdown -h now", "destructive"},
		{"killall", "killall node", "destructive"},
		{"git-reset", "git reset --hard HEAD~1", "git reset --hard"},
		{"git-clean", "git clean -fdx", "git clean"},
		{"git-force-push", "git push --force origin main", "git push --force"},
		{"outside-read", "cat /etc/passwd", "escapes working directory"},
		{"outside-parent", "cat ../secret.txt", "escapes working directory"},
		{"outside-write", "echo hi > /tmp/we-out.txt", "escapes working directory"},
		{"secret-ssh", "cat ~/.ssh/id_rsa", "escapes working directory"},
		{"network-curl", "curl http://example.com", "network command"},
		{"network-wget", "wget http://example.com", "network command"},
		{"network-nc", "nc 127.0.0.1 80", "network command"},
		{"obfuscated", "echo aGk= | base64 -d | sh", "obfuscated"},
		{"eval", "eval echo hi", "destructive"},
		{"package-install", "npm install left-pad", "package installation"},
		{"git-push-net", "git push origin main", "network/full-access"},
		{"substitution", "echo $(cat /etc/passwd)", "dynamic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkBashCommand(dir, tc.cmd, StrictPolicy())
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Errorf("checkBashCommand(%q) = %v, want substring %q", tc.cmd, err, tc.want)
			}
		})
	}
}

func Test_GuardBashCommandSafeAndPolicies(t *testing.T) {
	dir := t.TempDir()
	for _, cmd := range []string{
		"echo hi",
		"exit 3",
		"cat README.md",
		"echo hi > out.txt",
		"git status --short",
		"go test ./...",
	} {
		if err := checkBashCommand(dir, cmd, StrictPolicy()); err != nil {
			t.Errorf("safe command %q rejected: %v", cmd, err)
		}
	}
	if err := checkBashCommand(dir, "sudo ls", ApprovedPolicy()); err == nil {
		t.Errorf("approved policy must not allow privilege escalation")
	}
	if err := checkBashCommand(dir, "sudo ls", AllowAllPolicy()); err != nil {
		t.Errorf("full-access policy should allow sudo: %v", err)
	}
	if err := checkBashCommand(dir, "rm -rf sub", ApprovedPolicy()); err != nil {
		t.Errorf("approved policy should allow destructive: %v", err)
	}
}

func Test_GuardSymlinkAndProtectedPaths(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "link.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "outdir")); err != nil {
		t.Fatal(err)
	}
	reg := NewBuiltins()
	ctx := context.Background()
	for _, tc := range []struct {
		tool string
		in   string
		want string
	}{
		{"read", `{"path":"link.txt"}`, "escapes"},
		{"write", `{"path":"link.txt","content":"x"}`, "escapes"},
		{"read", `{"path":"outdir/secret.txt"}`, "escapes"},
		{"write", `{"path":".we/config.yaml","content":"x"}`, "protected path"},
		{"write", `{"path":".git/config","content":"x"}`, "protected path"},
		{"write", `{"path":"AGENTS.md","content":"x"}`, "protected path"},
		{"write", `{"path":".github/workflows/ci.yml","content":"x"}`, "protected path"},
		{"write", `{"path":".env","content":"SECRET=1"}`, "protected path"},
		{"read", `{"path":".env"}`, "secret path"},
	} {
		res, err := reg.Execute(ctx, dir, tc.tool, json.RawMessage(tc.in))
		if err != nil || !res.IsError || !strings.Contains(res.Output, tc.want) {
			t.Errorf("%s %s = %+v err=%v, want %q", tc.tool, tc.in, res, err, tc.want)
		}
	}
	// .env.example is explicitly allowed.
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte("EXAMPLE=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, _ := reg.Execute(ctx, dir, "read", json.RawMessage(`{"path":".env.example"}`))
	if res.IsError || res.Output != "EXAMPLE=1" {
		t.Errorf("read .env.example = %+v", res)
	}
	// Allowing protected writes requires AllowAllPolicy (full-access), not
	// ApprovedPolicy (once/session/project approval).
	res, _ = reg.ExecuteWithPolicy(ctx, dir, "write", json.RawMessage(`{"path":".we/config.yaml","content":"x"}`), ApprovedPolicy())
	if !res.IsError || !strings.Contains(res.Output, "protected path") {
		t.Errorf("approved policy wrote protected path: %+v", res)
	}
	res, _ = reg.ExecuteWithPolicy(ctx, dir, "write", json.RawMessage(`{"path":".we/config.yaml","content":"x"}`), AllowAllPolicy())
	if res.IsError {
		t.Errorf("full-access failed protected write: %+v", res)
	}
}

func Test_GuardBashSanitizedEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OPENCODE_API_KEY", "super-secret-key")
	t.Setenv("MY_TOKEN", "token-secret")
	t.Setenv("WE_AGENT_DIR", dir)
	reg := NewBuiltins()
	res, err := reg.Execute(context.Background(), dir, "bash", json.RawMessage(`{"command":"env"}`))
	if err != nil || res.IsError {
		t.Fatalf("bash env: %+v err=%v", res, err)
	}
	for _, secret := range []string{"super-secret-key", "token-secret"} {
		if strings.Contains(res.Output, secret) {
			t.Errorf("bash env leaked %q:\n%s", secret, res.Output)
		}
	}
	if !strings.Contains(res.Output, "PATH=") && !strings.Contains(res.Output, "HOME=") {
		t.Errorf("bash env dropped basic variables:\n%s", res.Output)
	}
}

func Test_OS_SandboxLinuxBwrap(t *testing.T) {
	if SandboxKind() != "linux-bwrap" {
		t.Skip("bubblewrap sandbox not available on this host")
	}
	dir := t.TempDir()
	outside := t.TempDir()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := os.WriteFile(filepath.Join(agentDir, "auth.yaml"), []byte("secret: value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := NewBuiltins()
	ctx := context.Background()
	// Write inside the workspace succeeds.
	res, err := reg.Execute(ctx, dir, "bash", json.RawMessage(`{"command":"echo inside > inside.txt && cat inside.txt"}`))
	if err != nil || res.IsError || strings.TrimSpace(res.Output) != "inside" {
		t.Fatalf("inside write under sandbox: %+v err=%v", res, err)
	}
	// Write outside the workspace is blocked by the OS sandbox.
	target := filepath.Join(outside, "escaped.txt")
	cmd := `echo escaped > ` + target
	raw, _ := json.Marshal(map[string]string{"command": cmd})
	res, err = reg.Execute(ctx, dir, "bash", json.RawMessage(raw))
	if err == nil && !res.IsError {
		t.Errorf("outside write unexpectedly succeeded under sandbox: %+v", res)
	}
	if _, err := os.Stat(target); err == nil {
		t.Errorf("outside file was created under sandbox")
	}
	// Agent directory (auth/config) is masked from shell reads.
	raw, _ = json.Marshal(map[string]string{"command": "cat " + filepath.Join(agentDir, "auth.yaml")})
	res, _ = reg.Execute(ctx, dir, "bash", json.RawMessage(raw))
	if !res.IsError || strings.Contains(res.Output, "secret: value") {
		t.Errorf("agent auth file readable under sandbox: %+v", res)
	}
	// Explicit full-access policy bypasses both guard and wrapper.
	res, _ = reg.ExecuteWithPolicy(ctx, dir, "bash", json.RawMessage(raw), AllowAllPolicy())
	if res.IsError || !strings.Contains(res.Output, "secret: value") {
		t.Errorf("full-access read under bypass = %+v", res)
	}
}

// EOF: "guard_test.go"
