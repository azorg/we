// File: "model_state_test.go"

package tui

import (
	"testing"

	"github.com/azorg/we/internal/config"
	sessionpkg "github.com/azorg/we/internal/session"
)

func TestSessionModelStateBridge(t *testing.T) {
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: "openai-completions", Models: map[string]config.Model{"m1": {}, "m2": {Name: "M2"}}},
	}
	var events []string
	s := &session{
		cfg:      cfg,
		modelRef: "mock/m1",
		sess:     &sessionpkg.Session{Header: sessionpkg.Header{Model: "mock/m1"}},
		opts: Options{ExtensionEvent: func(name string, payload map[string]any) {
			if name == "model_select" {
				events = append(events, payload["model"].(string))
			}
		}},
	}
	if s.ModelCurrent() != "mock/m1" {
		t.Fatalf("current = %q", s.ModelCurrent())
	}
	if err := s.ModelSelect("mock/m2"); err != nil {
		t.Fatal(err)
	}
	if s.ModelCurrent() != "mock/m2" || s.sess.Header.Model != "mock/m2" {
		t.Fatalf("after select: current=%q session=%q", s.ModelCurrent(), s.sess.Header.Model)
	}
	if len(events) != 1 || events[0] != "mock/m2" {
		t.Fatalf("events = %v", events)
	}
	if err := s.ModelSelect("mock/unknown"); err == nil {
		t.Fatal("unknown model accepted")
	}
	if err := s.ModelSelect(" "); err == nil {
		t.Fatal("empty ref accepted")
	}
}

// EOF: "model_state_test.go"
