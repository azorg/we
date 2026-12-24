//go:build we_firefox_mcp

// File: "mcp_server_test.go"

package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestLegacyMCPServerValidatesArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing name", nil, "usage: we mcp-server firefox"},
		{"unknown name", []string{"nope"}, "unknown built-in server"},
		{"conflicting modes", []string{"firefox", "--headless", "--visible"}, "cannot be combined"},
		{"invalid port", []string{"firefox", "--port", "70000"}, "--port must be between"},
		{"invalid timeout", []string{"firefox", "--timeout", "0s"}, "--timeout must be greater"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := (mcpServerApp{}).Run(context.Background(), IO{Stdout: &out, Stderr: &errOut}, tc.args)
			if code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), tc.want) {
				t.Fatalf("legacy mcp-server: code=%d out=%q err=%q; want exit 2 and %q", code, &out, &errOut, tc.want)
			}
		})
	}
}

// EOF: "mcp_server_test.go"
