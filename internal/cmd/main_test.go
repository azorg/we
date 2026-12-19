// File: "main_test.go"

package cmd

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "we-test-sessions-*")
	if err == nil {
		_ = os.Setenv("WE_SESSION_DIR", dir)
	}
	agentDir, err2 := os.MkdirTemp("", "we-test-agent-*")
	if err2 == nil {
		_ = os.Setenv("WE_AGENT_DIR", agentDir)
	}
	code := m.Run()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	if agentDir != "" {
		_ = os.RemoveAll(agentDir)
	}
	os.Exit(code)
}

// EOF: "main_test.go"
