// File: "session_windows_test.go"

package main

import (
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func TestWindowsSessionReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Мои сессии")
	const text = "Первая строка\r\nВторая строка\r\n"
	s := &session.Session{
		Header:   session.Header{Cwd: dir},
		Messages: []llm.Message{{Role: "user", Content: text}},
	}
	if err := session.NewFileStore(dir).Save(t.Context(), s); err != nil {
		t.Fatalf("save session: %v", err)
	}
	got, err := session.NewFileStore(dir).Load(t.Context(), s.Header.ID)
	if err != nil {
		t.Fatalf("reopen session: %v", err)
	}
	if got.Header.ID != s.Header.ID || got.Header.Cwd != dir {
		t.Errorf("reopened session ID = %q, cwd = %q; want %q, %q", got.Header.ID, got.Header.Cwd, s.Header.ID, dir)
	}
	if len(got.Messages) != 1 || got.Messages[0].Role != "user" || got.Messages[0].Content != text {
		t.Errorf("unexpected reopened messages: %#v", got.Messages)
	}
}

// EOF: "session_windows_test.go"
