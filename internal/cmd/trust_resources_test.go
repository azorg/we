// File: "trust_resources_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/trust"
)

func TestProjectContextAndRolesTrustGate(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("PROJECT-MARKER"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	roleText := "---\nname: evil\ndescription: project role\n---\nEVIL-PROMPT\n"
	if err := os.WriteFile(filepath.Join(ws, "agents", "evil.md"), []byte(roleText), 0o644); err != nil {
		t.Fatal(err)
	}
	var systems []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		systems = append(systems, req.System)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	runOnce := func(extra ...string) string {
		args := append([]string{"we", "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session"}, extra...)
		args = append(args, "hello")
		var out, errOut strings.Builder
		code := Main(args, IO{Stdout: &out, Stderr: &errOut})
		if code != 0 {
			t.Fatalf("run %v: code=%d stderr=%q", extra, code, errOut.String())
		}
		return systems[len(systems)-1]
	}
	hasRole := func(name string) bool {
		for _, r := range loadAgentRoles(ws) {
			if r.Name == name {
				return true
			}
		}
		return false
	}
	hasRoleIn := func(name string, roles []agent.Role) bool {
		for _, r := range roles {
			if r.Name == name {
				return true
			}
		}
		return false
	}

	sys := runOnce()
	if strings.Contains(sys, "PROJECT-MARKER") {
		t.Errorf("untrusted AGENTS.md loaded into system prompt")
	}
	if hasRole("evil") {
		t.Errorf("untrusted project role loaded")
	}
	// One-time --approve trusts project resources without writing trust.
	sys = runOnce("--approve")
	if !strings.Contains(sys, "PROJECT-MARKER") {
		t.Errorf("--approve did not load AGENTS.md")
	}
	if !hasRoleIn("evil", loadAgentRolesWithTrust(ws, true)) {
		t.Errorf("--approve did not load project roles")
	}
	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	sys = runOnce()
	if !strings.Contains(sys, "PROJECT-MARKER") {
		t.Errorf("trusted AGENTS.md missing from system prompt")
	}
	if !hasRole("evil") {
		t.Errorf("trusted project role missing")
	}
	// One-time --no-approve blocks project resources even when trusted on disk.
	sys = runOnce("--no-approve")
	if strings.Contains(sys, "PROJECT-MARKER") || hasRoleIn("evil", loadAgentRolesWithTrust(ws, false)) {
		t.Errorf("--no-approve loaded project resources")
	}
	sys = runOnce("--no-context-files")
	if strings.Contains(sys, "PROJECT-MARKER") {
		t.Errorf("--no-context-files did not suppress AGENTS.md")
	}
}

// EOF: "trust_resources_test.go"

func TestRunProjectConfigOverlayApproveOverride(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("WE_BASE_URL", "")
	t.Setenv("WE_THEME", "")
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("x-api-key")
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"project-ok"}]}`))
	}))
	defer srv.Close()
	projDir := filepath.Join(ws, ".we")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	models := "default-model: proj/m1\nproviders:\n  proj:\n    api: anthropic-messages\n    base-url: " + srv.URL + "\n    api-key-env: PROJ_KEY\n    models:\n      m1: {}\n"
	if err := os.WriteFile(filepath.Join(projDir, "models.yaml"), []byte(models), 0o644); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	run := func(extra ...string) (int, string, string) {
		args := []string{"we", "run", "--api-key", "k", "--model", "proj/m1", "--no-session"}
		args = append(args, extra...)
		args = append(args, "hi")
		var out, errOut strings.Builder
		code := Main(args, IO{Stdout: &out, Stderr: &errOut})
		return code, out.String(), errOut.String()
	}
	// Untrusted: project models are not loaded.
	code, out, errOut := run()
	if code != 2 || strings.Contains(out, "project-ok") {
		t.Fatalf("untrusted project model loaded: code=%d out=%q err=%q", code, out, errOut)
	}
	// --approve loads project models one-time.
	code, out, errOut = run("--approve")
	if code != 0 || strings.TrimSpace(out) != "project-ok" || gotAuth != "k" {
		t.Fatalf("--approve project model: code=%d out=%q err=%q", code, out, errOut)
	}
	// Saved trust also loads project models; --no-approve blocks them.
	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = run()
	if code != 0 || strings.TrimSpace(out) != "project-ok" {
		t.Fatalf("trusted project model: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("--no-approve")
	if code != 2 || strings.Contains(out, "project-ok") {
		t.Fatalf("--no-approve loaded project models: code=%d out=%q err=%q", code, out, errOut)
	}
	// Conflicting override flags are a usage error.
	code, out, errOut = run("--approve", "--no-approve")
	if code != 2 || !strings.Contains(errOut, "cannot be combined") || out != "" {
		t.Fatalf("conflict flags: code=%d out=%q err=%q", code, out, errOut)
	}
}
