// File: "guard_test.go"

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
		{"pipe-sh", "echo aGk= | sh", "obfuscated"},
		{"pipe-sh-nospace", "echo aGk=|sh", "obfuscated"},
		{"pipe-shell-nospace", "cat script.txt |bash", "obfuscated"},
		{"pipe-bin-sh", "echo aGk= | /bin/sh -s", "obfuscated"},
		{"pipe-quoted-shell", `echo aGk= | "zsh"`, "obfuscated"},
		{"pipe-stderr-shell", "echo aGk= |& sh", "obfuscated"},
		{"pipe-or-shell", "false || sh", "obfuscated"},
		{"eval", "eval echo hi", "destructive"},
		{"package-install", "npm install left-pad", "package installation"},
		{"git-push-net", "git push origin main", "network/full-access"},
		{"substitution", "echo $(cat /etc/passwd)", "dynamic"},
		{"wrapper-env-sudo", "env FOO=1 sudo ls", "privilege escalation"},
		{"wrapper-env-unset-sudo", "env -u HOME sudo ls", "privilege escalation"},
		{"wrapper-timeout-sudo", "timeout 5 sudo ls", "privilege escalation"},
		{"wrapper-timeout-opts-sudo", "timeout -s KILL 5 sudo ls", "privilege escalation"},
		{"wrapper-time-sudo", "time -p sudo ls", "privilege escalation"},
		{"wrapper-nice-sudo", "nice -n 5 sudo ls", "privilege escalation"},
		{"wrapper-xargs-sudo", "xargs -I{} sudo ls", "privilege escalation"},
		{"grouped-sudo", "(sudo ls)", "privilege escalation"},
		{"negated-sudo", "! sudo ls", "privilege escalation"},
		{"compound-sudo", "echo ok; sudo ls", "privilege escalation"},
		{"shell-c-sudo", `bash -c "sudo ls"`, "privilege escalation"},
		{"shell-lc-sudo", `sh -lc "sudo ls"`, "privilege escalation"},
		{"shell-c-rm", `bash -c "rm -rf /"`, "recursive delete"},
		{"metadata-aws", "curl http://169.254.169.254/latest/meta-data/", "cloud metadata"},
		{"metadata-gcp", "wget http://metadata.google.internal/computeMetadata/v1/", "cloud metadata"},
		{"metadata-gcp-short", "curl -H Metadata-Flavor:Google http://metadata.goog/", "cloud metadata"},
		{"docker-socket", "cat /var/run/docker.sock", "privileged socket"},
		{"containerd-socket", "socat - UNIX-CONNECT:/run/containerd/containerd.sock", "privileged socket"},
		{"ssh-agent-var", "echo $SSH_AUTH_SOCK", "ssh agent"},
		{"ssh-agent-cmd", "ssh-add -l", "ssh agent"},
		{"credential-helper", "git config --get credential.helper", "credential helper"},
		{"hex-printf", `printf '\x68\x69'`, "obfuscated"},
		{"hex-printf-double", `printf "\x41\x42"`, "obfuscated"},
		{"hex-ansi-quote", `echo $'\x73\x75'`, "obfuscated"},
		{"xxd-revert", "xxd -r -p payload.hex", "obfuscated"},
		{"base64-extra-space", "echo aGk= | base64  -d", "obfuscated"},
		{"base64-long", "echo aGk= | base64 --decode", "obfuscated"},
		{"cd-bare", "cd && cat README.md", "escapes working directory"},
		{"cd-dash", "cd -", "previous directory"},
		{"cd-parent", "cd ..", "escapes working directory"},
		{"popd", "popd", "popd rejected"},
		{"redirect-protected", "echo x > .env", "protected path"},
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
		"go test ./internal/tools -count=1",
		"printf '%s\\n' hi",
		"echo aGk=",
		"env FOO=bar echo hi",
		"timeout 5 echo hi",
		"time -p echo hi",
		"nice -n 5 echo hi",
		"command -v go",
		`bash -c "echo hi"`,
		"cd sub && echo hi",
		"echo hello | grep hello",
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
	// ApprovedPolicy must not bypass hard-denied endpoints, sockets, or
	// dynamic obfuscation; only full-access does.
	for _, cmd := range []string{
		"curl http://169.254.169.254/latest/meta-data/",
		"cat /var/run/docker.sock",
		"echo $SSH_AUTH_SOCK",
		"echo aGk= | base64 -d | sh",
		`printf '\x68\x69'`,
	} {
		if err := checkBashCommand(dir, cmd, ApprovedPolicy()); err == nil {
			t.Errorf("approved policy unexpectedly allowed %q", cmd)
		}
		if err := checkBashCommand(dir, cmd, AllowAllPolicy()); err != nil {
			t.Errorf("full-access policy should allow %q: %v", cmd, err)
		}
	}
	// Wrapped commands are still inspected when destructive commands are
	// allowed but privilege escalation is not.
	pol := Policy{AllowDestructive: true, AllowNetwork: true, AllowOutsideWorkspace: true}
	if err := checkBashCommand(dir, "env FOO=1 sudo ls", pol); err == nil {
		t.Errorf("wrapper must not hide sudo")
	}
	if err := checkBashCommand(dir, `bash -c "sudo ls"`, pol); err == nil {
		t.Errorf("shell -c must not hide sudo")
	}
	if err := checkBashCommand(dir, `eval "sudo ls"`, pol); err == nil {
		t.Errorf("eval must not hide sudo")
	}
}

// Test_GuardBashQuotedPipeIsNotShellPipe covers BUG 0096: a pipe character
// inside a quoted or escaped argument (grep BRE alternation, awk program) is
// literal text, not a pipe into a shell interpreter, and must be allowed.
func Test_GuardBashQuotedPipeIsNotShellPipe(t *testing.T) {
	dir := t.TempDir()
	for _, cmd := range []string{
		`grep -n "func .*ProcessRuntime\|StartProcess\|Persistent\|shutdown\|Close\|exec.Command" pkg/ext/runtime.go`,
		`grep -n 'a|sh' README.md`,
		`grep -n "a|bash|b" README.md`,
		`grep -n a\|shutdown README.md`,
		`grep -n -e "x|sh" -e "y|zsh" README.md`,
		`grep -n "err|sh" README.md`,
	} {
		if err := checkBashCommand(dir, cmd, StrictPolicy()); err != nil {
			t.Errorf("quoted pipe command %q rejected: %v", cmd, err)
		}
	}
}

func Test_GuardBashTimeoutBounded(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	start := time.Now()
	res, err := reg.Execute(context.Background(), dir, "bash", json.RawMessage(`{"command":"sleep 4; echo late","timeout_ms":100}`))
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("bash timeout: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "timed out") {
		t.Errorf("bash timeout result = %+v", res)
	}
	if elapsed > 2500*time.Millisecond {
		t.Errorf("timeout took too long: %s", elapsed)
	}
}

func Test_GuardTildeHomeExpansion(t *testing.T) {
	reg := NewBuiltins()
	ctx := context.Background()
	dir := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)

	probe := "weprobe_tilde.txt"
	writeIn, _ := json.Marshal(map[string]string{
		"path":    "~/" + probe,
		"content": "ok",
	})
	readIn, _ := json.Marshal(map[string]string{"path": "~/" + probe})

	// With outside-workspace access, ~ expands to the real home directory
	// instead of creating a literal ~ directory inside the workspace.
	res, err := reg.ExecuteWithPolicy(ctx, dir, "write", writeIn, ApprovedPolicy())
	if err != nil || res.IsError {
		t.Fatalf("write tilde path: %+v err=%v", res, err)
	}
	if _, err := os.Stat(filepath.Join(home, probe)); err != nil {
		t.Errorf("file not found under home: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "~")); !os.IsNotExist(err) {
		t.Errorf("literal ~ directory created inside workspace: %v", err)
	}

	// read expands ~ the same way.
	res, _ = reg.ExecuteWithPolicy(ctx, dir, "read", readIn, ApprovedPolicy())
	if res.IsError || res.Output != "ok" {
		t.Errorf("read tilde path = %+v", res)
	}

	// Under the strict policy ~ points at home (outside the workspace) and
	// is denied as an escape rather than silently resolving inside workDir.
	res, _ = reg.Execute(ctx, dir, "write", writeIn)
	if !res.IsError || !strings.Contains(res.Output, "escapes") {
		t.Errorf("strict policy tilde write = %+v, want escape denial", res)
	}

	// tools.expandHome=false keeps ~ as a literal workspace path component.
	off := ApprovedPolicy()
	off.DisableExpandHome = true
	res, err = reg.ExecuteWithPolicy(ctx, dir, "write", writeIn, off)
	if err != nil || res.IsError {
		t.Fatalf("write literal tilde path: %+v err=%v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "~", probe)); err != nil {
		t.Errorf("literal ~ path not written inside workspace: %v", err)
	}

	// ~user syntax is rejected fail-closed when expansion is enabled.
	badIn, _ := json.Marshal(map[string]string{"path": "~nouser/" + probe, "content": "x"})
	res, _ = reg.ExecuteWithPolicy(ctx, dir, "write", badIn, ApprovedPolicy())
	if !res.IsError || !strings.Contains(res.Output, "~username") {
		t.Errorf("~user write = %+v, want ~username rejection", res)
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
	t.Setenv("ANTHROPIC_API_KEY", "super-secret-key")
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

func Test_GuardBashDynamicConstructsQuoteAware(t *testing.T) {
	dir := t.TempDir()
	safe := []string{
		"grep -nE '^\\| *`?(REQ|INV)-[A-Z]+' doc/SPEC/SPEC.md",
		"sed -i 's/`SIGN_KEY=...` herself/`SIGN_KEY=...` сама/' doc/file.md",
		"grep -n '^TestName$' internal/tui/example_test.go",
		"grep -n 'literal <(text) and $(text)' README.md",
		"cat <<\"EOF\"\nliteral $(cmd) and `tick`\nEOF\n",
		"cat <<-\"EOF\"\n\tliteral $(cmd) and `tick`\n\tEOF\n",
		"cat <<< 'literal $(cmd) and `tick`'",
		"echo \"literal $' anchor\"",
		"echo \\$(not-executed) \\`not-executed\\`",
		"# comment with `backtick` and $(substitution)",
		"cat >> file.md <<'EOF'\nliteral `tick`, $(cmd), <(sub), and $'\\x41'\nEOF\n",
		"cat <<\\EOF\nliteral $(cmd) and `tick`\nEOF\n",
	}
	for _, cmd := range safe {
		if err := checkBashCommand(dir, cmd, StrictPolicy()); err != nil {
			t.Errorf("literal dynamic-looking command %q rejected: %v", cmd, err)
		}
	}
	denied := []struct {
		cmd  string
		want string
	}{
		{"echo $(date)", "$("},
		{"echo \"$(date)\"", "$("},
		{"echo `date`", "`"},
		{"echo \"`date`\"", "`"},
		{"cat <(echo hi)", "<("},
		{"echo $'\\x41'", "$'"},
		{"cat <<EOF\n$(date)\nEOF\n", "$("},
		{"cat <<EOF\n`date`\nEOF\n", "`"},
		{"cat <<-EOF\n\t$(date)\n\tEOF\n", "$("},
		{"cat <<'EOF'\nliteral\nEOF\necho $(date)", "$("},
	}
	for _, tc := range denied {
		err := checkBashCommand(dir, tc.cmd, StrictPolicy())
		if err == nil || !strings.Contains(err.Error(), "dynamic/obfuscated") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("active construct command %q = %v, want dynamic denial containing %q", tc.cmd, err, tc.want)
		}
	}
}

func Test_GuardBashSearchPatternIsNotSecretPath(t *testing.T) {
	dir := t.TempDir()
	safe := []string{
		"grep -rn \"conf/itc\\|SIGN_KEY\\|itc.key\" scripts/",
		"grep -n \"auth.yaml\" README.md",
		"rg \"credentials\" internal/",
		"grep -e \"itc.key\" README.md",
		"grep --regexp=itc.key README.md",
		"grep -n -e \"auth.yaml\" -e \"itc.key\" README.md",
		"grep -rn \"itc.key\" -- README.md",
	}
	for _, cmd := range safe {
		if err := checkBashCommand(dir, cmd, StrictPolicy()); err != nil {
			t.Errorf("search pattern command %q rejected: %v", cmd, err)
		}
	}
	denied := []string{
		"grep -n \"pattern\" conf/itc.key",
		"grep -r \"pattern\" .env",
		"grep -f secrets.key README.md",
		"grep -f auth.yaml README.md",
		"grep --file=.env README.md",
		"rg \"pattern\" auth.yaml",
		"grep -e \"pattern\" credentials",
		"grep -rn \"itc.key\" conf/itc.key",
		"git ls-files conf/itc.key",
		"ls conf/itc.key",
	}
	for _, cmd := range denied {
		if err := checkBashCommand(dir, cmd, StrictPolicy()); err == nil || !strings.Contains(err.Error(), "secret path") {
			t.Errorf("secret path command %q = %v, want secret path denial", cmd, err)
		}
	}
}

// EOF: "guard_test.go"
