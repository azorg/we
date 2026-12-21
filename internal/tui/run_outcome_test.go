// File: "run_outcome_test.go"

package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	sessionpkg "github.com/azorg/we/internal/session"
)

func TestStepCheckpointEventShowsServiceStatus(t *testing.T) {
	s := &session{}
	s.handleStreamEvent(core.Event{
		Type: core.EventStepCheckpoint, Delta: "Step checkpoint (100 steps): continuing automatically (window 2).",
		Step: 100, Window: 2, MaxSteps: 100,
	})
	if got := strings.Join(s.transcript, "\n"); !strings.Contains(got, "Step checkpoint (100 steps): continuing automatically (window 2).") {
		t.Errorf("transcript missing checkpoint status: %q", got)
	}
}

func TestApplyExecResultRecordsRunOutcome(t *testing.T) {
	dir := t.TempDir()
	store := sessionpkg.NewFileStore(dir)
	sess := &sessionpkg.Session{Header: sessionpkg.Header{ID: "s1"}}
	s := &session{
		store: store, sess: sess,
		opts: Options{WorkDir: dir},
	}
	res := core.Result{
		Text: "done",
		Outcome: core.Outcome{
			Reason: core.FinishCompleted, Steps: 3, Windows: 2, ToolCalls: 2,
		},
	}
	s.applyExecResult(context.Background(), res)
	loaded, err := store.Load(context.Background(), "s1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	raw, ok := loaded.RunOutcome()
	if !ok {
		t.Fatalf("run outcome not persisted")
	}
	var got core.Outcome
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal outcome: %v", err)
	}
	if got.Reason != core.FinishCompleted || got.Steps != 3 || got.Windows != 2 || got.ToolCalls != 2 {
		t.Errorf("outcome = %+v, want completed steps=3 windows=2 tool_calls=2", got)
	}
}

// EOF: "run_outcome_test.go"
