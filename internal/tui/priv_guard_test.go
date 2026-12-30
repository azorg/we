// File: "priv_guard_test.go"

package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/internal/tools"
)

func TestPrivGuardCommands(t *testing.T) {
	s := &session{privGuard: &tools.PrivGuard{}}
	ctx := s.requestContext(context.Background())
	for _, tc := range []struct {
		command string
		want    string
		off     bool
	}{
		{"/priv-guard", "priv-guard: ON", false},
		{"/priv-guard status", "priv-guard: ON", false},
		{"/priv-guard off extra", "usage: /priv-guard [on|off|status]", false},
		{"/priv-guard off", "warning: priv-guard is OFF for this process", true},
		{"/priv-guard", "priv-guard: OFF", true},
		{"/priv-guard status", "priv-guard: OFF", true},
		{"/priv-guard on extra", "usage: /priv-guard [on|off|status]", true},
		{"/priv-guard bogus", "usage: /priv-guard [on|off|status]", true},
		{"/priv-guard on", "priv-guard: ON", false},
		{"/priv-guard", "priv-guard: ON", false},
	} {
		if got := s.handleCommand(tc.command); got != tc.want || tools.PrivGuardFrom(ctx).Off() != tc.off {
			t.Errorf("%s: got %q, off=%t; want %q, off=%t", tc.command, got, tools.PrivGuardFrom(ctx).Off(), tc.want, tc.off)
		}
	}
	fresh := &session{}
	if got := fresh.handleCommand("/priv-guard"); got != "priv-guard: ON" {
		t.Fatalf("fresh session: %q", got)
	}
}

func TestPrivGuardDoesNotOverrideManagedUserBash(t *testing.T) {
	s := &session{opts: Options{WorkDir: t.TempDir(), ManagedPolicy: &policy.Policy{DenyTools: []string{"bash"}}}}
	s.handleCommand("/priv-guard off")
	_, err := s.executeUserBash(context.Background(), tools.Limits{}, "sudo true", json.RawMessage("{\"command\":\"sudo true\"}"))
	if err == nil || !strings.Contains(err.Error(), "managed_tool_denied") {
		t.Fatalf("managed policy was not enforced: %v", err)
	}
}

// EOF: "priv_guard_test.go"
