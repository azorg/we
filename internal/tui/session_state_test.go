// File: "session_state_test.go"

package tui

import (
	"context"
	"testing"

	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func TestSessionExtensionStateBridge(t *testing.T) {
	dir := t.TempDir()
	store := sessionpkg.NewFileStore(dir)
	s := &session{
		opts:    Options{WorkDir: dir},
		store:   store,
		history: []llm.Message{{Role: "user", Content: "u1"}},
	}
	s.sess = &sessionpkg.Session{
		Header:   sessionpkg.Header{ID: "s1", Cwd: dir},
		Messages: s.history,
	}
	if err := s.StateSet("demo", "k", map[string]any{"v": 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.StateSet("demo", "a", "x"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := s.StateGet("demo", "k")
	if err != nil || !ok {
		t.Fatalf("get = %v ok=%v err=%v", v, ok, err)
	}
	if m, _ := v.(map[string]any); m["v"] != float64(1) {
		t.Fatalf("value = %#v", v)
	}
	keys, err := s.StateList("demo")
	if err != nil || len(keys) != 2 || keys[0] != "a" || keys[1] != "k" {
		t.Fatalf("keys = %v err=%v", keys, err)
	}
	loaded, err := store.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.CustomState(sessionpkg.ExtensionStateType("demo", "k")); !ok {
		t.Fatal("state not persisted in session file")
	}
	for _, entry := range loaded.Custom {
		if entry.CustomType == sessionpkg.ExtensionStateType("demo", "k") && entry.Index != 1 {
			t.Fatalf("state index = %d, want 1", entry.Index)
		}
	}

	s.history = append(s.history, llm.Message{Role: "assistant", Content: "a1"})
	if err := s.StateSet("demo", "k", map[string]any{"v": 2}); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range loaded.Custom {
		if entry.CustomType == sessionpkg.ExtensionStateType("demo", "k") && entry.Index == 2 && !entry.Deleted {
			found = true
		}
	}
	if !found {
		t.Fatalf("latest state index = 2 not found: %#v", loaded.Custom)
	}
	deleted, err := s.StateDelete("demo", "k")
	if err != nil || !deleted {
		t.Fatalf("delete = %v err=%v", deleted, err)
	}
	if _, ok, _ := s.StateGet("demo", "k"); ok {
		t.Fatal("state still present after delete")
	}
	if deleted, _ := s.StateDelete("demo", "k"); deleted {
		t.Fatal("second delete reported true")
	}
	loaded, err = store.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.CustomState(sessionpkg.ExtensionStateType("demo", "k")); ok {
		t.Fatal("deleted state persisted")
	}
}

// EOF: "session_state_test.go"
