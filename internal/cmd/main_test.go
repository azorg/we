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
	code := m.Run()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}

// EOF: "main_test.go"
