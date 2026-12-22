// File: "command_map_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
)

// operationRouteRejected reports whether a TUI command output rejected an
// operation token instead of routing it (W-REQ-13, W-INV-03).
func operationRouteRejected(out string) bool {
	lower := strings.ToLower(out)
	for _, bad := range []string{
		"unknown operation", "unknown subcommand", "unknown command",
		"is not supported", "unsupported operation", "operation is not available",
	} {
		if strings.Contains(lower, bad) {
			return true
		}
	}
	return false
}

// TestCommandMapTUIOperationParity is the TUI half of the SPEC-W operation
// set gate (W-REQ-13, W-INV-03, D-130 5.5): every operation node of the
// per-file trees is documented by the /<command> registry entry and routed by
// the TUI command handler instead of being rejected as an unknown operation.
func TestCommandMapTUIOperationParity(t *testing.T) {
	tree := config.BuildMenuTree()
	checked := 0
	for _, branch := range tree.Root().Children {
		s := setupTestSession(t)
		spec, ok := s.lookupCommand("/" + branch.ID)
		if !ok {
			t.Errorf("registry missing per-file command /%s", branch.ID)
			continue
		}
		for _, ch := range branch.Children {
			if ch.Kind != menu.KindOperation {
				continue
			}
			checked++
			if !strings.Contains(spec.Description, ch.ID) {
				t.Errorf("/%s description does not document operation %q (W-INV-03)", branch.ID, ch.ID)
			}
			s := setupTestSession(t)
			s.opts.AppletOperation = func(command, op string, args []string) (string, error) {
				return "applet " + command + " " + op, nil
			}
			if out := s.handleCommand("/" + branch.ID + " " + ch.ID); operationRouteRejected(out) {
				t.Errorf("/%s %s rejected by the TUI router: %q", branch.ID, ch.ID, out)
			}
		}
	}
	// redaction.yaml is a dynamic tree: pin its operation set as well.
	spec, ok := setupTestSession(t).lookupCommand("/redaction")
	if !ok {
		t.Fatal("registry missing /redaction")
	}
	for _, op := range []string{"status", "policy", "reset", "preview"} {
		checked++
		if !strings.Contains(spec.Description, op) {
			t.Errorf("/redaction description does not document operation %q", op)
		}
		s := setupTestSession(t)
		if out := s.handleCommand("/redaction " + op); operationRouteRejected(out) {
			t.Errorf("/redaction %s rejected by the TUI router: %q", op, out)
		}
	}
	if checked < 40 {
		t.Errorf("TUI operation parity checked only %d operations", checked)
	}
	// The shared CLI applet operations are routed through the hook.
	for _, tc := range []struct{ line, want string }{
		{"/mcp enable srv1", "applet mcp enable"},
		{"/mcp disable srv1", "applet mcp disable"},
		{"/mcp expose srv1 codemode", "applet mcp expose"},
		{"/mcp probe srv1", "applet mcp probe"},
		{"/mcp call srv1 tool {}", "applet mcp call"},
		{"/mcp login srv1", "applet mcp login"},
		{"/mcp logout srv1", "applet mcp logout"},
		{"/permissions mode", "applet permissions mode"},
		{"/permissions mode ask", "applet permissions mode"},
		{"/models provider list", "applet models provider"},
		{"/models provider remove p1", "applet models provider"},
		{"/models model list", "applet models model"},
		{"/models model default p1/m1", "applet models model"},
	} {
		s := setupTestSession(t)
		s.opts.AppletOperation = func(command, op string, args []string) (string, error) {
			return "applet " + command + " " + op, nil
		}
		if out := s.handleCommand(tc.line); !strings.Contains(out, tc.want) {
			t.Errorf("%q = %q, want %q", tc.line, out, tc.want)
		}
	}
	// Without the hook the operations fail closed instead of panicking.
	s := setupTestSession(t)
	if out := s.handleCommand("/mcp enable srv1"); !strings.Contains(out, "not available") {
		t.Errorf("/mcp enable without hook = %q, want fail-closed error", out)
	}
}

// EOF: "command_map_test.go"
