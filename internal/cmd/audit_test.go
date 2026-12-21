// File: "audit_test.go"

package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/audit"
)

func TestAuditCLIListExportAndConfigEvents(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_AUDIT_DIR", "")
	t.Setenv("WE_SESSION_DIR", t.TempDir())
	old, _ := os.Getwd()
	if err := os.Chdir(ws); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","content":[{"type":"tool_use","id":"t1","name":"write","input":{"path":"note.txt","content":"hello SECRETVALUE"}}],"stop_reason":"tool_use"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","content":[{"type":"text","text":"done"}]}`))
	}))
	defer srv.Close()
	code, out, errOut := runMainWithIO(t, ws, "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--auto", "write a file")
	if code != 0 || strings.TrimSpace(out) != "done" {
		t.Fatalf("run: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "note.txt")); err != nil {
		t.Fatalf("tool did not run: %v", err)
	}
	// Config and redaction toggles append non-tool audit entries.
	if code, _, errOut := runMainWithIO(t, ws, "config", "set", "config:theme", "dark"); code != 0 {
		t.Fatalf("config set: %s", errOut)
	}
	if code, _, errOut := runMainWithIO(t, ws, "config", "set", "config:redaction.policy", "send"); code != 0 {
		t.Fatalf("redaction off: %s", errOut)
	}
	code, out, errOut = runMainWithIO(t, ws, "audit", "list", "--json")
	if code != 0 {
		t.Fatalf("audit list: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{`"kind": "tool_call"`, `"tool": "write"`, `"decision": "ok"`, `"kind": "redaction"`, `"code": "redaction_policy_send"`} {
		if !strings.Contains(out, want) {
			t.Errorf("audit list missing %s: %s", want, out)
		}
	}
	if strings.Contains(out, "SECRETVALUE") {
		t.Errorf("audit list leaked raw argument: %s", out)
	}
	// Human list and filtered list.
	code, out, _ = runMainWithIO(t, ws, "audit", "list", "--tool", "write")
	if code != 0 || !strings.Contains(out, "tool=write") {
		t.Errorf("audit list filtered = %q", out)
	}
	// Export JSON and JSONL to files.
	exp := filepath.Join(ws, "audit-export.json")
	code, out, errOut = runMainWithIO(t, ws, "audit", "export", "--format", "json", exp)
	if code != 0 || !strings.Contains(out, "exported") {
		t.Fatalf("audit export: code=%d out=%q err=%q", code, out, errOut)
	}
	info, err := os.Stat(exp)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("export file mode/stat = %v err=%v", info, err)
	}
	entries, err := audit.Read(filepath.Join(agent, "audit"))
	if err != nil || len(entries) < 3 {
		t.Fatalf("journal entries = %d err=%v", len(entries), err)
	}
	code, out, errOut = runMainWithIO(t, ws, "audit", "export")
	if code != 0 || !strings.Contains(out, `"kind":"tool_call"`) {
		t.Fatalf("audit export stdout: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, ws, "audit", "path")
	if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), "audit.jsonl") {
		t.Errorf("audit path = %q", out)
	}
}

// EOF: "audit_test.go"
