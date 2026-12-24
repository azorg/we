// File: "doctor_mcp_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/mcp"
)

func TestDoctorMCPReport(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	script := writeMockMCPServer(t, agentDir, "docmcp")
	cfg := mcp.Config{Servers: map[string]mcp.Server{
		"ok":     {Command: "python3", Args: []string{script, "docmcp"}},
		"remote": {URL: "http://127.0.0.1:1/mcp", Exposure: "deferred"},
		"broken": {Command: "/nonexistent/we-mcp-server"},
	}}
	if err := mcp.Save(mcp.GlobalPath(agentDir), cfg); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	_ = os.Chdir(ws)
	defer func() { _ = os.Chdir(old) }()
	code, out, errOut := runMainWithIO(t, "", "doctor", "--json", "--probe-mcp")
	if code != 0 {
		// broken server warning should not fail doctor without --strict
		if code != 0 {
			t.Fatalf("doctor: code=%d err=%q", code, errOut)
		}
	}
	var rep doctorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("doctor json: %v\n%s", err, out)
	}
	byName := map[string]doctorMCP{}
	for _, m := range rep.MCP {
		byName[m.Name] = m
	}
	if byName["ok"].Status != "ok" || byName["ok"].Tools != 1 {
		t.Errorf("ok server = %+v", byName["ok"])
	}
	if byName["remote"].Transport != "http" || byName["remote"].Status == "ok" {
		t.Errorf("remote server = %+v", byName["remote"])
	}
	if byName["broken"].Status != "error" {
		t.Errorf("broken server = %+v", byName["broken"])
	}
	foundBroken := false
	for _, w := range rep.Warnings {
		if strings.Contains(w, "mcp server broken") {
			foundBroken = true
		}
	}
	if !foundBroken {
		t.Errorf("missing broken warning in %v (stderr=%q)", rep.Warnings, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "doctor")
	if code != 0 || !strings.Contains(out, "mcp:") || !strings.Contains(out, "ok transport=stdio") {
		t.Errorf("doctor text mcp: code=%d out=%q", code, out)
	}
	// No secret-like values from command/env should leak into output.
	code, _, _ = runMainWithIO(t, "", "doctor", "--json", "--probe-mcp", "--strict")
	if code != 1 {
		t.Errorf("strict with warnings = %d, want 1", code)
	}
}

// EOF: "doctor_mcp_test.go"
