// File: "td030_local_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idx"
)

func TestIndexCLIMapsAndCacheState(t *testing.T) {
	root := writeCmdIdxFixture(t)
	t.Chdir(root)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	check := func(wantCode int, wantFresh bool, wantMessage string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", "idx", "check", "--json")
		var report struct {
			Fresh   bool
			Message string
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil || code != wantCode || stderr != "" || report.Fresh != wantFresh || !strings.HasPrefix(report.Message, wantMessage) {
			t.Fatalf("check = %d, %q, %q (%v)", code, out, stderr, err)
		}
	}
	check(1, false, "index missing")
	code, out, stderr := runMainWithIO(t, "", "idx", "build", "--maps")
	cache, err := idx.CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	maps := filepath.Join(root, "doc", "ai", "index")
	if code != 0 || stderr != "" || !strings.HasSuffix(out, ">>> cache: "+cache+"\n>>> maps: "+maps+"\n") {
		t.Fatalf("build = %d, %q, %q", code, out, stderr)
	}
	for _, f := range []string{"PACKAGES.txt", "DOCS.txt", "README.txt"} {
		raw, err := os.ReadFile(filepath.Join(maps, f))
		if err != nil || len(raw) == 0 {
			t.Fatalf("generated %s: %q, %v", f, raw, err)
		}
	}
	check(0, true, "index ok")
	code, out, stderr = runMainWithIO(t, "", "idx", "sym", "DoesNotExist", "--limit", "0", "--json")
	var q idx.Response
	if err := json.Unmarshal([]byte(out), &q); err != nil || code != 1 || stderr != "" || q.Action != "sym" || q.Query != "DoesNotExist" || q.Count != 0 || len(q.Hits) != 0 {
		t.Fatalf("empty query result = %d, %q, %q (%v)", code, out, stderr, err)
	}
	writeCLIFixture(t, "fresh.go", "package cmdfixture\n\nfunc Fresh() {}\n")
	check(1, false, "index stale")
	for _, sub := range []string{"build", "check", "stats", "mcp"} {
		code, out, stderr := runMainWithIO(t, "", "idx", sub, "extra")
		assertCLIResult(t, code, out, stderr, 2, "", "we idx "+sub+": unexpected argument \"extra\"\n")
		code, out, stderr = runMainWithIO(t, "", "idx", sub, "--bad")
		assertCLIResult(t, code, out, stderr, 2, "", "we idx "+sub+": flag provided but not defined: -bad\n")
	}
}

func TestAuditCLIEmptyAndExportFailuresAreAtomic(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_AUDIT_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	run := func(wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", append([]string{"audit"}, args...)...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	run(0, "[]\n", "", "list", "--json")
	run(0, "no audit entries\n", "", "list", "--kind", "permission")
	run(0, "[]\n", "", "export", "--format", " JSON ")
	run(0, "", "", "export")
	run(2, "", "we audit list: flag provided but not defined: -bad\n", "list", "--bad")
	run(2, "", "we audit list: unexpected argument \"extra\"\n", "list", "extra")
	run(2, "", "we audit export: flag provided but not defined: -bad\n", "export", "--bad")
	run(2, "", "we audit export: unexpected argument \"extra\"\n", "export", "first", "extra")
	run(2, "", "we audit export: unsupported format \"csv\" (jsonl|json)\n", "export", "--format", "csv")
	var stderr bytes.Buffer
	code := runAuditExport(IO{Stdout: cliFault{errors.New("output unavailable")}, Stderr: &stderr}, nil)
	assertCLIResult(t, code, "", stderr.String(), 1, "", "we audit export: output unavailable\n")
	export := filepath.Join(t.TempDir(), "nested", "audit.json")
	run(0, "exported 0 entries to "+export+"\n", "", "export", "--format", "json", export)
	raw, err := os.ReadFile(export)
	if err != nil || string(raw) != "[]\n" {
		t.Fatalf("exported file = %q, %v", raw, err)
	}
	blocked := filepath.Join(t.TempDir(), "destination")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	writeCLIFixture(t, filepath.Join(blocked, "keep"), "unchanged")
	code, out, errOut := runMainWithIO(t, "", "audit", "export", blocked)
	if code != 1 || out != "" || !strings.HasPrefix(errOut, fmt.Sprintf("we audit export: rename %s.tmp %s: ", blocked, blocked)) {
		t.Fatalf("export to directory = %d, %q, %q", code, out, errOut)
	}
	raw, err = os.ReadFile(filepath.Join(blocked, "keep"))
	if err != nil || string(raw) != "unchanged" {
		t.Fatalf("destination changed: %q, %v", raw, err)
	}
	if _, err := os.Stat(blocked + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary export left behind: %v", err)
	}
	for _, path := range []string{filepath.Join(export, "child.json"), blocked + "-temp-file"} {
		if path == blocked+"-temp-file" {
			if err := os.Mkdir(path+".tmp", 0o700); err != nil {
				t.Fatal(err)
			}
		}
		code, out, stderr := runMainWithIO(t, "", "audit", "export", path)
		if code != 1 || out != "" || !strings.HasPrefix(stderr, "we audit export: ") || !strings.Contains(stderr, filepath.Dir(path)) {
			t.Fatalf("export to blocked path = %d, %q, %q", code, out, stderr)
		}
	}
	raw, err = os.ReadFile(export)
	if err != nil || string(raw) != "[]\n" {
		t.Fatalf("earlier export changed: %q, %v", raw, err)
	}
}

func TestDiagnosticReportIncludesLocalInventory(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_AUDIT_DIR", t.TempDir())
	t.Setenv("WE_TEST_DIAG_TOKEN", "fixture-value")
	t.Chdir(t.TempDir())
	writeCLIFixture(t, filepath.Join(agent, "models.yaml"), "default-model: demo/m\nproviders:\n  demo:\n    api: anthropic-messages\n    api-key-env: WE_TEST_DIAG_TOKEN\n    models:\n      m: {}\n")
	writeCLIFixture(t, filepath.Join(agent, "mcp.yaml"), "servers:\n  local:\n    command: example\n    enabled: false\n  remote:\n    url: http://localhost:1/mcp\n")
	code, out, stderr := runMainWithIO(t, "", "permissions", "deny", "write", "private.txt")
	if code != 0 || !strings.HasPrefix(out, "rule added: [project] deny write \"private.txt\" id=") || stderr != "" {
		t.Fatalf("setup rule = %d, %q, %q", code, out, stderr)
	}
	rep := buildDiagReport()
	if rep.Mode != "chat" || rep.Rules != 1 || rep.AuditCount != 1 || !reflect.DeepEqual(rep.Providers, []diagProvider{{Name: "demo", API: "anthropic-messages", Models: 1, Credential: true}}) || !reflect.DeepEqual(rep.MCP, []diagMCP{{Name: "local", Transport: "stdio", Enabled: false}, {Name: "remote", Transport: "http", Enabled: true}}) {
		t.Fatalf("diagnostic summary = %#v", rep)
	}
	code, out, stderr = runMainWithIO(t, "", "diag", "--bad")
	assertCLIResult(t, code, out, stderr, 2, "", "we diag: flag provided but not defined: -bad\n")
	code, out, stderr = runMainWithIO(t, "", "diag", "extra")
	assertCLIResult(t, code, out, stderr, 2, "", "we diag: unexpected argument \"extra\"\n")
	target := filepath.Join(t.TempDir(), "bundle")
	writeCLIFixture(t, target, "not a directory")
	err := writeDiagArchive(filepath.Join(target, "diag.tar.gz"), map[string][]byte{"README.txt": []byte("fixture")})
	var pe *os.PathError
	if !errors.As(err, &pe) || pe.Op != "mkdir" || pe.Path != target {
		t.Fatalf("archive parent error = %v", err)
	}
	raw, err := os.ReadFile(target)
	if err != nil || string(raw) != "not a directory" {
		t.Fatalf("archive path overwritten: %q, %v", raw, err)
	}
}

func TestSnapshotCLIListsCreationAndRejectsUnknownRestore(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	root := filepath.Join(agent, "snapshots")
	run := func(wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", append([]string{"snapshot"}, args...)...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	run(0, "no snapshots\n", "")
	run(0, "[]\n", "", "--json")
	run(2, "", "we snapshot list: flag provided but not defined: -bad\n", "--bad")
	run(2, "", "we snapshot restore: usage: we snapshot restore <id>\n", "restore")
	writeCLIFixture(t, root, "unrelated file")
	_, statErr := os.ReadDir(root)
	if statErr == nil {
		t.Fatal("fixture must not be a directory")
	}
	run(1, "", "we snapshot list: "+statErr.Error()+"\n", "list")
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, stamp, name string
		existed         bool
	}{
		{"before", "2025-01-01T00:00:00Z", "old.txt", true},
		{"after", "2025-01-02T00:00:00Z", "new.txt", false},
	} {
		path := filepath.Join(root, tc.id)
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		writeCLIFixture(t, filepath.Join(path, "meta.json"), fmt.Sprintf(`{"id":%q,"path":%q,"time":%q,"existed":%t}`, tc.id, filepath.Join(agent, tc.name), tc.stamp, tc.existed))
	}
	want := fmt.Sprintf("after\t2025-01-02T00:00:00Z\tcreated\t%s\nbefore\t2025-01-01T00:00:00Z\texisted\t%s\n", filepath.Join(agent, "new.txt"), filepath.Join(agent, "old.txt"))
	run(0, want, "", "ls")
	_, openErr := os.Stat(filepath.Join(root, "missing", "meta.json"))
	var pe *os.PathError
	if !errors.As(openErr, &pe) {
		t.Fatalf("missing path: %v", openErr)
	}
	run(1, "", "we snapshot restore: snapshot missing: "+(&os.PathError{Op: "open", Path: pe.Path, Err: pe.Err}).Error()+"\n", "restore", "missing")
	run(0, want, "", "list")
}

// EOF: "td030_local_test.go"
