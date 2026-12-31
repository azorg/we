// File: "main_test.go"

package cmd

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// Keep unit tests hermetic: do not discover a local LLM provider on the host.
	_ = os.Setenv("WE_LOCAL_LLM", "off")
	dir := os.Getenv("WE_SESSION_DIR")
	ownSessions := false
	if dir == "" {
		if created, err := os.MkdirTemp("", "we-test-sessions-*"); err == nil {
			dir, ownSessions = created, true
			_ = os.Setenv("WE_SESSION_DIR", dir)
		}
	}
	agentDir := os.Getenv("WE_AGENT_DIR")
	ownAgent := false
	if agentDir == "" {
		if created, err := os.MkdirTemp("", "we-test-agent-*"); err == nil {
			agentDir, ownAgent = created, true
			_ = os.Setenv("WE_AGENT_DIR", agentDir)
		}
	}
	code := m.Run()
	if ownSessions {
		_ = os.RemoveAll(dir)
	}
	if ownAgent {
		_ = os.RemoveAll(agentDir)
	}
	os.Exit(code)
}

// EOF: "main_test.go"
