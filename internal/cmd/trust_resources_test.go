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
	defer os.Chdir(old)
	runOnce := func(extra ...string) string {
		args := append([]string{"we", "run", "--api-key", "k", "--base-url", srv.URL, "--model", "m1", "--no-session"}, extra...)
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

	sys := runOnce()
	if strings.Contains(sys, "PROJECT-MARKER") {
		t.Errorf("untrusted AGENTS.md loaded into system prompt")
	}
	if hasRole("evil") {
		t.Errorf("untrusted project role loaded")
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
	sys = runOnce("--no-context-files")
	if strings.Contains(sys, "PROJECT-MARKER") {
		t.Errorf("--no-context-files did not suppress AGENTS.md")
	}
}

// EOF: "trust_resources_test.go"
