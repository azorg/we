// File: "doctor_session_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_Main_SessionLifecycle(t *testing.T) {
	dir := t.TempDir()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_SESSION_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	// Create two sessions via run (mock provider text answer).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	code, _, errOut := runMainWithIO(t, "", "run", "--api-key", "k", "--base-url", srv.URL, "--session-id", "s-one", "--provider", "anthropic-messages", "--model", "m1", "hello")
	if code != 0 {
		t.Fatalf("run create: code=%d err=%q", code, errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "session", "list")
	if code != 0 || !strings.Contains(out, "s-one") {
		t.Fatalf("session list: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "session", "list", "--json")
	if code != 0 {
		t.Fatalf("session list json: code=%d err=%q", code, errOut)
	}
	var infos []map[string]any
	if err := json.Unmarshal([]byte(out), &infos); err != nil || len(infos) != 1 {
		t.Errorf("list json = %q err=%v", out, err)
	}
	code, out, errOut = runMainWithIO(t, "", "session", "show", "s-one")
	if code != 0 || !strings.Contains(out, "id: s-one") || !strings.Contains(out, "messages: 2") {
		t.Errorf("session show: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "session", "rename", "s-one", "my", "task")
	if code != 0 || !strings.Contains(out, "session renamed: s-one (my task)") {
		t.Errorf("rename: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "session", "fork", "s-one", "--name", "branch")
	if code != 0 || !strings.Contains(out, "session forked:") {
		t.Errorf("fork: code=%d out=%q err=%q", code, out, errOut)
	}
	forkID := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out), "session forked:"))
	code, out, errOut = runMainWithIO(t, "", "session", "show", forkID, "--json")
	if code != 0 || !strings.Contains(out, `"name": "branch"`) {
		t.Errorf("fork show json: code=%d out=%q err=%q", code, out, errOut)
	}
	exportPath := filepath.Join(t.TempDir(), "export.jsonl")
	code, out, errOut = runMainWithIO(t, "", "session", "export", "s-one", exportPath)
	if code != 0 || !strings.Contains(out, "session exported") {
		t.Errorf("export: code=%d out=%q err=%q", code, out, errOut)
	}
	if info, err := os.Stat(exportPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("export file mode/info = %v err=%v", info, err)
	}
	// Import into a fresh store keeps id when no collision.
	dir2 := t.TempDir()
	code, out, errOut = runMainWithIO(t, "", "session", "import", exportPath, "--session-dir", dir2)
	if code != 0 || !strings.Contains(out, "session imported: s-one") {
		t.Errorf("import: code=%d out=%q err=%q", code, out, errOut)
	}
	// Collision without overwrite creates a new ID.
	code, out, errOut = runMainWithIO(t, "", "session", "import", exportPath, "--session-dir", dir2)
	if code != 0 || strings.Contains(out, "session imported: s-one\n") {
		t.Errorf("collision import should assign new id: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "session", "delete", forkID)
	if code != 0 || !strings.Contains(out, "session deleted") {
		t.Errorf("delete: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "session", "show", forkID)
	if code != 1 {
		t.Errorf("show deleted session: code=%d err=%q", code, errOut)
	}
}

func Test_Main_DoctorReportAndProbe(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_SESSION_DIR", filepath.Join(dir, "sessions"))
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("ANTHROPIC_API_KEY", "super-secret-doctor-key")
	probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer probe.Close()
	code, out, errOut := runMainWithIO(t, "", "config", "models", "add",
		"--provider", "local", "--api", "ollama", "--base-url", probe.URL,
		"--model", "llama3.1", "--tools", "--project", ws)
	// wizard has no --project flag; just use normal wizard (cwd is repo).
	if code != 0 {
		// retry without --project
		code, out, errOut = runMainWithIO(t, "", "config", "models", "add",
			"--provider", "local", "--api", "ollama", "--base-url", probe.URL,
			"--model", "llama3.1", "--tools")
	}
	if code != 0 {
		t.Fatalf("wizard: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "doctor", "--json", "--probe-local")
	if code != 0 {
		t.Fatalf("doctor json: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, "super-secret-doctor-key") || strings.Contains(errOut, "super-secret-doctor-key") {
		t.Errorf("doctor leaked secret")
	}
	var rep struct {
		OK        bool   `json:"ok"`
		Version   string `json:"version"`
		Platform  string `json:"platform"`
		Mode      string `json:"permission-mode"`
		Sandbox   string `json:"sandbox"`
		Providers []struct {
			Name       string `json:"name"`
			API        string `json:"api"`
			Credential bool   `json:"credential"`
			ProbeOK    *bool  `json:"probe-ok"`
		} `json:"providers"`
		Redaction struct {
			Enabled bool `json:"enabled"`
		} `json:"redaction"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("doctor json decode: %v out=%q", err, out)
	}
	if !rep.OK || rep.Version == "" || rep.Platform == "" || rep.Mode != "chat" || !rep.Redaction.Enabled || (rep.Sandbox != "linux-bwrap" && rep.Sandbox != "none") {
		t.Errorf("doctor report = %+v", rep)
	}
	foundProbe := false
	for _, p := range rep.Providers {
		if p.Name == "local" && p.ProbeOK != nil && *p.ProbeOK {
			foundProbe = true
		}
	}
	if !foundProbe {
		t.Errorf("local provider probe missing/not ok: %+v", rep.Providers)
	}
	code, out, errOut = runMainWithIO(t, "", "doctor")
	if code != 0 || !strings.Contains(out, "permission-mode: chat") || !strings.Contains(out, "redaction: enabled=true") {
		t.Errorf("doctor text: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, "super-secret-doctor-key") {
		t.Errorf("doctor text leaked secret: %q", out)
	}
	code, _, errOut = runMainWithIO(t, "", "doctor", "--config", filepath.Join(dir, "missing.yaml"))
	if code != 0 {
		t.Errorf("missing config doctor should still work zero-config: code=%d err=%q", code, errOut)
	}
	// Invalid config fails with code 1 and no secret leakage.
	bad := filepath.Join(dir, "bad.yaml")
	_ = os.WriteFile(bad, []byte("provider: [\n"), 0o600)
	var outBuf, errBuf bytes.Buffer
	code = Main([]string{"we", "doctor", "--config", bad}, IO{Stdout: &outBuf, Stderr: &errBuf})
	if code != 1 {
		t.Errorf("bad config doctor code=%d err=%q", code, errBuf.String())
	}
}

// EOF: "doctor_session_test.go"
