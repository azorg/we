// File: "custom_state_test.go"

package session

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestCustomStateAndBranch(t *testing.T) {
	ctx := context.Background()
	store := NewFileStore(t.TempDir())
	sess := &Session{
		Header:   Header{ID: NewID(), Cwd: "/ws"},
		Messages: []llm.Message{{Role: "user", Content: "m1"}, {Role: "assistant", Content: "m2"}},
	}
	typeName := ExtensionStateType("demo", "k")
	if err := sess.SetCustomState(typeName, map[string]any{"v": 1}); err != nil {
		t.Fatal(err)
	}
	if err := sess.SetCustom("legacy", map[string]any{"x": 1}); err != nil {
		t.Fatal(err)
	}
	sess.Messages = append(sess.Messages, llm.Message{Role: "user", Content: "m3"})
	if err := sess.SetCustomState(typeName, map[string]any{"v": 2}); err != nil {
		t.Fatal(err)
	}
	if err := sess.SetCustomState(ExtensionStateType("demo", "other"), "x"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, sess); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(ctx, sess.Header.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := loaded.CustomState(typeName)
	if !ok {
		t.Fatal("state missing after load")
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil || value["v"] != float64(2) {
		t.Fatalf("state = %s err=%v", raw, err)
	}
	keys := loaded.CustomStateKeys(ExtensionStateExtPrefix("demo"))
	if len(keys) != 2 || keys[0] != "k" || keys[1] != "other" {
		t.Fatalf("keys = %v", keys)
	}

	fork, err := store.ForkPrefix(ctx, loaded.Header.ID, "branch", 2)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok = fork.CustomState(typeName)
	if !ok {
		t.Fatal("branch state missing")
	}
	value = nil
	if err := json.Unmarshal(raw, &value); err != nil || value["v"] != float64(1) {
		t.Fatalf("branch state = %s err=%v, want v=1", raw, err)
	}
	if _, ok := fork.CustomData("legacy"); !ok {
		t.Fatal("legacy custom entry lost on fork")
	}

	deleted, err := loaded.DeleteCustomState(typeName)
	if err != nil || !deleted {
		t.Fatalf("delete = %v err=%v", deleted, err)
	}
	if _, ok := loaded.CustomState(typeName); ok {
		t.Fatal("state present after delete")
	}
	if deleted, _ := loaded.DeleteCustomState(typeName); deleted {
		t.Fatal("second delete reported true")
	}
	if err := store.Save(ctx, loaded); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Load(ctx, loaded.Header.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.CustomState(typeName); ok {
		t.Fatal("tombstone not persisted")
	}
}

// EOF: "custom_state_test.go"
