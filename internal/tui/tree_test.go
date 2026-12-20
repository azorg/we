// File: "tree_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func newTreeTestSession(t *testing.T) *session {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionpkg.NewFileStore(t.TempDir())
	s := &session{
		opts:  Options{WorkDir: t.TempDir(), Config: config.Default()},
		cfg:   config.Default(),
		store: store,
		history: []llm.Message{
			{Role: "user", Content: "first question"},
			{Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: "answer one"}, {Type: "tool_use", ID: "t1", Name: "read", Input: []byte(`{"path":"a"}`)}}},
			{Role: "user", Content: []llm.ContentBlock{{Type: "tool_result", ToolUseID: "t1", Content: "data"}}},
			{Role: "assistant", Content: "final answer"},
		},
	}
	return s
}

func TestTreePickerForksPrefix(t *testing.T) {
	s := newTreeTestSession(t)
	text := s.openTreePicker("")
	if !strings.Contains(text, "select message to fork from") || !strings.Contains(text, "1) 1 user") || !strings.Contains(text, "4) 4 assistant") {
		t.Fatalf("tree picker text = %q", text)
	}
	if s.picker != "tree" || len(s.pickerItems) != 4 {
		t.Fatalf("picker state = %q items=%d", s.picker, len(s.pickerItems))
	}
	out := s.handlePickerInput("2")
	if !strings.HasPrefix(out, "forked session: ") {
		t.Fatalf("select tree item = %q", out)
	}
	if len(s.history) != 2 {
		t.Fatalf("forked history = %d, want 2", len(s.history))
	}
	forkID := s.sess.Header.ID
	loaded, err := s.store.Load(context.Background(), forkID)
	if err != nil || len(loaded.Messages) != 2 {
		t.Fatalf("loaded fork = %+v err=%v", loaded, err)
	}
}

func TestTreeFiltersAndForkCommand(t *testing.T) {
	s := newTreeTestSession(t)
	text := s.openTreePicker("user")
	if strings.Contains(text, "tool_result") || !strings.Contains(text, "1) 1 user") {
		t.Errorf("user filter output = %q", text)
	}
	if strings.Contains(text, "4) 4 assistant") {
		t.Errorf("user filter included assistant: %q", text)
	}
	s.picker = ""
	s.pickerTree = nil
	text = s.openTreePicker("noTools")
	if !strings.Contains(text, "1) 1 user") || !strings.Contains(text, "2) 4 assistant") || strings.Contains(text, "2) 2 assistant") {
		t.Errorf("noTools filter output = %q", text)
	}
	s.picker = ""
	s.pickerTree = nil
	if out := s.openTreePicker("bogus"); !strings.HasPrefix(out, "error: unknown tree filter") {
		t.Errorf("unknown filter = %q", out)
	}
	if out := s.handleFork("fork", []string{"99"}); !strings.Contains(out, "out of range") {
		t.Errorf("fork out of range = %q", out)
	}
	if out := s.handleFork("fork", []string{"3"}); !strings.HasPrefix(out, "forked session: ") || len(s.history) != 3 {
		t.Errorf("fork 3 = %q history=%d", out, len(s.history))
	}
	if out := s.handleFork("fork", []string{"bad"}); !strings.Contains(out, "usage: /fork") {
		t.Errorf("fork bad arg = %q", out)
	}
}

// EOF: "tree_test.go"
