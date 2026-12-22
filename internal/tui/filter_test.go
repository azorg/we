// File: "filter_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

func TestToolFilterApprovalOnce(t *testing.T) {
	s := &session{trustMenu: newApprovalTrustMenu(core.ApprovalRequest{Tool: "bash", Resource: "echo ok", Reason: "guard", OnceOnly: true})}
	lines := strings.Join(s.trustMenuLines(), " ")
	if !strings.Contains(lines, "1=once") || strings.Contains(lines, "project") {
		t.Fatal(lines)
	}
	for _, key := range []string{"2", "3", "4", "b", "p", ""} {
		if done, _, _, _ := s.handleTrustMenuKey(key); done {
			t.Fatalf("accepted %q", key)
		}
	}
	for key, want := range map[string]core.ApprovalDecision{"1": core.ApprovalOnce, "esc": core.ApprovalDeny, "d": core.ApprovalDeny} {
		if done, got, _, _ := s.handleTrustMenuKey(key); !done || got != want {
			t.Fatalf("%q: %v %q", key, done, got)
		}
	}
}

// EOF: "filter_test.go"
