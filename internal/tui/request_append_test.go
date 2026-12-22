// File: "request_append_test.go"

package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

func TestRequestAppendManualCompact(t *testing.T) {
	s := &session{modelRef: "p/m"}
	called := 0
	s.opts.RequestAppenders = core.RequestAppenders{{Name: "demo", Append: func(_ context.Context, stage string, data map[string]any) (string, error) {
		called++
		if stage != "session_before_compact" || data["reason"] != "manual" {
			t.Fatal(stage, data)
		}
		return "keep tests", nil
	}}}
	s.handleCompact(nil)
	if called != 0 {
		t.Fatal("hook ran with nothing to compact")
	}
	for i := 0; i < 10; i++ {
		s.history = append(s.history, llm.Message{Role: "user", Content: "old"})
	}
	s.opts.Summarizer = func(_ context.Context, ref, prompt string) (string, error) {
		if !strings.Contains(prompt, "keep paths") || strings.Count(prompt, "keep tests") != 1 {
			t.Fatal(prompt)
		}
		return "", errors.New("summary failed")
	}
	result := s.handleCompact([]string{"keep paths"})
	if called != 1 || len(s.history) != 10 || !strings.Contains(result, "summary failed") {
		t.Fatal(result)
	}
}

// EOF: "request_append_test.go"
