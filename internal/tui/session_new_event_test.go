// File: "session_new_event_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	sessionpkg "github.com/azorg/we/internal/session"
)

// TestNewSessionAnnouncesNewSessionID is the BUG 0105 regression: /new must
// assign a fresh session id and announce it via session_info_changed so
// session-scoped extensions refresh their widget and state immediately.
func TestNewSessionAnnouncesNewSessionID(t *testing.T) {
	s := setupTestSession(t)
	s.store = sessionpkg.NewFileStore(t.TempDir())
	s.sess = &sessionpkg.Session{Header: sessionpkg.Header{ID: "old-session"}}
	var payloads []map[string]any
	s.opts.ExtensionEvent = func(name string, payload map[string]any) {
		if name == "session_info_changed" {
			payloads = append(payloads, payload)
		}
	}
	if out := s.handleNewSession(); !strings.Contains(out, "new session started") {
		t.Fatalf("/new output = %q", out)
	}
	reserved := s.effectiveSessionID()
	if s.sess == nil || reserved == "" || reserved == "old-session" {
		t.Fatalf("/new session = %+v reserved=%q", s.sess, reserved)
	}
	if s.sess.Header.ID != "" {
		t.Fatalf("/new assigned header ID before save: %q", s.sess.Header.ID)
	}
	if len(payloads) == 0 {
		t.Fatal("/new did not emit session_info_changed")
	}
	got := payloads[len(payloads)-1]["session_id"]
	if got != reserved {
		t.Fatalf("session_info_changed session_id = %v, want %q", got, reserved)
	}
	s.saveCurrentSession(context.Background())
	if s.sess.Header.ID != reserved {
		t.Fatalf("saved session id = %q, want reserved %q", s.sess.Header.ID, reserved)
	}
	last := payloads[len(payloads)-1]["session_id"]
	if last != reserved {
		t.Fatalf("save session_info_changed session_id = %v, want %q", last, reserved)
	}
}

// EOF: "session_new_event_test.go"
