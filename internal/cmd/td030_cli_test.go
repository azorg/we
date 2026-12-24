// File: "td030_cli_test.go"

package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func assertCLIResult(t *testing.T, code int, out, stderr string, wantCode int, wantOut, wantErr string) {
	t.Helper()
	if code != wantCode || out != wantOut || stderr != wantErr {
		t.Fatalf("got (%d, %q, %q), want (%d, %q, %q)", code, out, stderr, wantCode, wantOut, wantErr)
	}
}

type cliFault struct{ err error }

func (f cliFault) Read([]byte) (int, error)  { return 0, f.err }
func (f cliFault) Write([]byte) (int, error) { return 0, f.err }

func writeCLIFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSessionCLILifecycle(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_SESSION_DIR", dir)
	store := session.NewFileStore(dir)
	run := func(wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", append([]string{"session"}, args...)...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	run(0, "no sessions\n", "", "list")
	const stamp = "2025-01-02T03:04:05Z"
	original := &session.Session{
		Header:   session.Header{ID: "original", Name: "Before", Cwd: dir, Model: "local/demo", Created: stamp},
		Messages: []llm.Message{{Role: "user", Content: "Remember the blue notebook."}},
	}
	if err := store.Save(ctx, original); err != nil {
		t.Fatal(err)
	}
	updated, err := time.Parse(time.RFC3339Nano, original.Header.Updated)
	if err != nil {
		t.Fatal(err)
	}
	run(0, fmt.Sprintf("id: original\nname: Before\ncwd: %s\nmodel: local/demo\nmessages: 1\ncreated: %s\nupdated: %s\n", dir, stamp, original.Header.Updated), "", "show", "original")
	run(0, fmt.Sprintf("original  %s  model=local/demo  messages=1  cwd=%s  name=Before\n", updated.Format(time.RFC3339), dir), "", "list")
	run(0, "session renamed: original (After editing)\n", "", "rename", "original", "After", "editing")
	renamed, err := store.Load(ctx, "original")
	if err != nil || renamed.Header.Name != "After editing" || !reflect.DeepEqual(renamed.Messages, original.Messages) {
		t.Fatalf("renamed session = %#v, %v", renamed, err)
	}
	code, out, stderr := runMainWithIO(t, "", "session", "fork", "original", "--name", "Branch")
	forkID, ok := strings.CutPrefix(strings.TrimSuffix(out, "\n"), "session forked: ")
	if code != 0 || stderr != "" || !ok || forkID == "" || forkID == "original" || out != "session forked: "+forkID+"\n" {
		t.Fatalf("fork = %d, %q, %q", code, out, stderr)
	}
	fork, err := store.Load(ctx, forkID)
	if err != nil || fork.Header.ID != forkID || fork.Header.Name != "Branch" || fork.Header.Cwd != dir || fork.Header.Model != "local/demo" || !reflect.DeepEqual(fork.Messages, original.Messages) {
		t.Fatalf("forked session = %#v, %v", fork, err)
	}
	export := filepath.Join(t.TempDir(), "copy.jsonl")
	run(0, "session exported: "+export+"\n", "", "export", "original", export)
	run(0, "session deleted: original\n", "", "rm", "original")
	if _, err := os.Stat(filepath.Join(dir, "original.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file stat: %v", err)
	}
	run(0, "session imported: original\n", "", "import", export)
	restored, err := store.Load(ctx, "original")
	if err != nil || restored.Header.ID != "original" || restored.Header.Name != "After editing" || restored.Header.Created != stamp || !reflect.DeepEqual(restored.Messages, original.Messages) {
		t.Fatalf("restored session = %#v, %v", restored, err)
	}
}

func TestSessionCLIRejectedArguments(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	dir := t.TempDir()
	t.Setenv("WE_SESSION_DIR", dir)
	for _, tc := range []struct{ sub, argument, diagnostic string }{
		{"show", "", "session id is required"}, {"export", "", "session id is required"},
		{"import", "", "file path is required"}, {"delete", "", "session id is required"},
		{"fork", "", "session id is required"}, {"rename", "id", "usage: we session rename <id> <name>"},
	} {
		t.Run(tc.sub, func(t *testing.T) {
			args := []string{"session", tc.sub}
			if tc.argument != "" {
				args = append(args, tc.argument)
			}
			code, out, stderr := runMainWithIO(t, "", args...)
			assertCLIResult(t, code, out, stderr, 2, "", "we session "+tc.sub+": "+tc.diagnostic+"\n")
		})
	}
	for _, sub := range []string{"list", "show", "export", "import", "delete", "fork", "rename"} {
		t.Run(sub+"-flag", func(t *testing.T) {
			code, out, stderr := runMainWithIO(t, "", "session", sub, "--not-a-session-option")
			assertCLIResult(t, code, out, stderr, 2, "", "we session "+sub+": flag provided but not defined: -not-a-session-option\n")
		})
	}
	for _, sub := range []string{"show", "export", "fork", "rename", "delete", "import"} {
		t.Run(sub+"-missing", func(t *testing.T) {
			args := []string{"session", sub, "missing"}
			if sub == "rename" {
				args = append(args, "New name")
			}
			code, out, stderr := runMainWithIO(t, "", args...)
			path := filepath.Join(dir, "missing.jsonl")
			op, prefix := "open", "session: open: "
			if sub == "delete" {
				op, prefix = "remove", "session: delete: "
			}
			_, fileErr := os.Open(path)
			var pe *os.PathError
			if !errors.As(fileErr, &pe) {
				t.Fatalf("missing fixture stat: %v", fileErr)
			}
			assertCLIResult(t, code, out, stderr, 1, "", fmt.Sprintf("we session %s: %s%v\n", sub, prefix, &os.PathError{Op: op, Path: path, Err: pe.Err}))
		})
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("rejected commands changed store: %v, %v", entries, err)
	}
}

func TestAuthCLIExplicitProviderAndInput(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("WE_TEST_AUTH_VALUE", "")
	writeCLIFixture(t, filepath.Join(dir, "models.yaml"), "default-model: demo/m\nproviders:\n  demo:\n    api: anthropic-messages\n    api-key-env: WE_TEST_AUTH_VALUE\n    auth-ref: demo\n    models:\n      m: {}\n")
	run := func(in string, wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, in, append([]string{"auth"}, args...)...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	run("", 2, "", "we auth status: --provider is required\n", "status")
	run("", 2, "", "we auth status: unexpected argument \"demo\"\n", "status", "demo")
	run("", 2, "", "we auth status: flag provided but not defined: -wat\n", "status", "--wat")
	run("", 2, "", "we auth: unknown path \"auth:unknown\": config: unknown auth path \"unknown\"\n", "unknown", "--provider", "demo")
	run("", 1, "{\n  \"error\": \"unknown provider \\\"missing\\\"\",\n  \"ok\": false\n}\n", "we auth check: unknown provider \"missing\"\n", "check", "--json", "--provider", "missing")
	run("", 1, "demo\tapi=anthropic-messages\tcredential=false\trequired=true\tenv=false\tstored=false\n", "auth check: one or more required provider credentials are missing\n", "check", "--provider", "demo")
	run(" \n", 2, "", "we auth set: empty API key (use --api-key-stdin or --api-key)\n", "set", "--provider", "demo", "--api-key-stdin")
	var out, stderr bytes.Buffer
	code := (authApp{}).Run(t.Context(), IO{Stdin: cliFault{errors.New("input unavailable")}, Stdout: &out, Stderr: &stderr}, []string{"set", "--provider", "demo", "--api-key-stdin"})
	assertCLIResult(t, code, out.String(), stderr.String(), 1, "", "we auth set: read stdin: input unavailable\n")
	run("  dummy-file-value \n", 0, "{\n  \"provider\": \"demo\",\n  \"saved\": true\n}\n", "", "set", "--provider", "demo", "--api-key-stdin", "--json")
	t.Setenv("WE_TEST_AUTH_VALUE", " dummy-environment-value ")
	run("", 0, "provider: demo\nenv: yes\nstored: yes\ncredential: yes\n", "", "status", "--provider", "demo")
	run("", 0, "dummy-environment-value\n", "", "print-api-key", "--provider", "demo")
	run("", 0, "{\n  \"provider\": \"demo\",\n  \"removed\": true\n}\n", "", "logout", "--provider", "demo", "--json")
	run("", 0, "provider: demo\nenv: yes\nstored: no\ncredential: yes\n", "", "status", "--provider", "demo")
	run("", 0, "{\n  \"env\": false,\n  \"provider\": \"unconfigured\",\n  \"stored\": false\n}\n", "", "status", "--provider", "unconfigured", "--json")
	run("", 0, "provider: unconfigured\nenv: no\nstored: no\n", "", "status", "--provider", "unconfigured")
	out.Reset()
	stderr.Reset()
	code = (authApp{}).Run(t.Context(), IO{Stdin: strings.NewReader(""), Stdout: cliFault{io.ErrClosedPipe}, Stderr: &stderr}, []string{"check", "--json", "--provider", "demo"})
	assertCLIResult(t, code, out.String(), stderr.String(), 1, "", "we: write JSON: io: read/write on closed pipe\n")
}

// EOF: "td030_cli_test.go"
