// File: "compaction_test.go"

package tui

import (
	"context"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func TestCompactDiscardsLateSummaryOnEscape(t *testing.T) {
	started := make(chan struct{})
	var events []string
	s := &session{
		out: io.Discard, execDone: make(chan execOutcome, 1),
		store: sessionpkg.NewFileStore(t.TempDir()),
		opts: Options{
			Summarizer: func(ctx context.Context, _, _ string) (string, error) {
				close(started)
				<-ctx.Done()
				return "simulated late summary", nil
			},
			ExtensionEvent: func(name string, _ map[string]any) { events = append(events, name) },
		},
	}
	for range 8 {
		s.history = append(s.history, llm.Message{Role: "user", Content: "original message"})
	}
	original := append([]llm.Message(nil), s.history...)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.submit(ctx, "/compact")
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("summary request did not start")
	}
	s.editBuffer = []rune("/new")
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := string(s.editBuffer); got != "/new" {
		t.Fatalf("submission during compaction changed the draft to %q", got)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	select {
	case out := <-s.compactDone():
		s.finishCompaction(out)
	case <-ctx.Done():
		t.Fatal("Escape did not cancel the provider context")
	}
	if s.compacting != nil || !reflect.DeepEqual(s.history, original) || string(s.editBuffer) != "/new" {
		t.Fatal("cancelled compaction applied its result or lost the draft")
	}
	if !reflect.DeepEqual(events, []string{"session_before_compact", "session_compact_failed"}) {
		t.Fatalf("compaction lifecycle: %v", events)
	}
	if files, err := filepath.Glob(filepath.Join(s.store.Dir, "*.jsonl")); err != nil || len(files) != 0 {
		t.Fatalf("cancelled compaction wrote session files: %v, %v", files, err)
	}
}

func TestCompactRunsAppendersBeforeStartingWorker(t *testing.T) {
	called := false
	s := &session{execDone: make(chan execOutcome, 1)}
	s.opts.RequestAppenders = core.RequestAppenders{{Name: "demo", Append: func(context.Context, string, map[string]any) (string, error) {
		called = true
		return "keep test decisions", nil
	}}}
	for range 8 {
		s.history = append(s.history, llm.Message{Role: "user", Content: "original message"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.submit(ctx, "/compact")
	if !called {
		t.Fatal("appender did not run before handing off to the worker")
	}
	select {
	case out := <-s.compactDone():
		if !strings.Contains(out.result.Summary, "keep test decisions") {
			t.Fatalf("compacted summary lost appender text: %q", out.result.Summary)
		}
	case <-ctx.Done():
		t.Fatal("compaction did not complete")
	}
}

func TestCompactHelpDoesNotStartJob(t *testing.T) {
	s := &session{execDone: make(chan execOutcome, 1)}
	out := s.handleCommand("/compact --help")
	if !strings.Contains(out, "/compact") || s.compacting != nil {
		t.Fatalf("help = %q, compacting = %v", out, s.compacting != nil)
	}
}

// EOF: "compaction_test.go"
