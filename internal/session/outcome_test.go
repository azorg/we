// File: "outcome_test.go"

package session

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestSessionRunOutcomeRoundTrip(t *testing.T) {
	store := NewFileStore(t.TempDir())
	sess := &Session{
		Header:   Header{Cwd: "/work"},
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
	}
	if err := sess.SetRunOutcome(map[string]any{"reason": "completed", "steps": 2, "windows": 2}); err != nil {
		t.Fatalf("SetRunOutcome: %v", err)
	}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := store.Load(context.Background(), sess.Header.ID)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	raw, ok := loaded.RunOutcome()
	if !ok {
		t.Fatalf("RunOutcome missing after reload")
	}
	var got struct {
		Reason  string `json:"reason"`
		Steps   int    `json:"steps"`
		Windows int    `json:"windows"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal outcome: %v (%s)", err, raw)
	}
	if got.Reason != "completed" || got.Steps != 2 || got.Windows != 2 {
		t.Errorf("outcome = %+v, want completed/2/2", got)
	}
}

// EOF: "outcome_test.go"
