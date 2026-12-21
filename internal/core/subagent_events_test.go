// File: "subagent_events_test.go"

package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

// subagentEventsClient builds a fake provider that issues one "agent" tool
// call per prompt and then returns a final answer.
func subagentEventsClient(prompts ...string) *fakeClient {
	calls := make([]llm.ContentBlock, 0, len(prompts))
	for i, prompt := range prompts {
		calls = append(calls, llm.ContentBlock{
			Type:  "tool_use",
			ID:    fmt.Sprintf("a%d", i+1),
			Name:  "agent",
			Input: json.RawMessage(`{"prompt":"` + prompt + `","role":"helper"}`),
		})
	}
	return &fakeClient{responses: []*llm.Response{
		{Content: calls},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
}

// TestRun_SubagentEventsTagged checks that subagent events reach
// Options.SubagentEvents tagged with the subagent identifier and role, that
// main-agent events stay untagged, and that sequential subagent calls get
// distinct identifiers (REQ-AGENT-005).
func TestRun_SubagentEventsTagged(t *testing.T) {
	dir := t.TempDir()
	fc := subagentEventsClient("one", "two")
	var mainEvents, subEvents []Event
	var ids []string
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		ids = append(ids, req.ID)
		if req.Emit == nil {
			t.Errorf("subagent %q has no event sink", req.ID)
			return "sub result", nil
		}
		// A preset AgentID must survive the forwarding (nested subagents are
		// tagged by the run that produced them).
		req.Emit(Event{Type: EventTextDelta, Delta: "x", AgentRole: "helper"})
		req.Emit(Event{Type: EventToolStart, Tool: "read", AgentRole: "helper"})
		req.Emit(Event{Type: EventToolEnd, Tool: "read", Output: "ok", AgentRole: "helper"})
		req.Emit(Event{Type: EventSubagentStart, AgentRole: "helper", Subagent: &SubagentInfo{ID: req.ID, Role: "helper", Status: "running"}})
		req.Emit(Event{Type: EventSubagentEnd, AgentRole: "helper", Subagent: &SubagentInfo{ID: req.ID, Role: "helper", Status: "done"}})
		req.Emit(Event{Type: EventTextDelta, Delta: "y", AgentID: "s9", AgentRole: "helper"})
		return "sub result", nil
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: runner,
		OnEvent:        func(ev Event) { mainEvents = append(mainEvents, ev) },
		SubagentEvents: func(ev Event) { subEvents = append(subEvents, ev) },
	}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if len(ids) != 2 || ids[0] != "s1" || ids[1] != "s2" {
		t.Fatalf("subagent ids = %v, want [s1 s2]", ids)
	}
	type wantEvent struct {
		typ EventType
		id  string
	}
	var want []wantEvent
	for _, id := range ids {
		want = append(want,
			wantEvent{EventTextDelta, id},
			wantEvent{EventToolStart, id},
			wantEvent{EventToolEnd, id},
			wantEvent{EventSubagentStart, id},
			wantEvent{EventSubagentEnd, id},
			wantEvent{EventTextDelta, "s9"},
		)
	}
	if len(subEvents) != len(want) {
		t.Fatalf("subagent events = %d, want %d: %+v", len(subEvents), len(want), subEvents)
	}
	for i, w := range want {
		ev := subEvents[i]
		if ev.Type != w.typ || ev.AgentID != w.id {
			t.Errorf("subagent event %d = %s/%q, want %s/%q", i, ev.Type, ev.AgentID, w.typ, w.id)
		}
		if ev.AgentRole != "helper" {
			t.Errorf("subagent event %d role = %q, want helper", i, ev.AgentRole)
		}
		if ev.Type == EventSubagentStart || ev.Type == EventSubagentEnd {
			if ev.Subagent == nil || ev.Subagent.ID != w.id {
				t.Errorf("subagent event %d snapshot = %+v, want id %q", i, ev.Subagent, w.id)
			}
		}
	}
	if len(mainEvents) == 0 {
		t.Fatal("no main-agent events recorded")
	}
	sawTurnEnd := false
	for _, ev := range mainEvents {
		if ev.AgentID != "" || ev.AgentRole != "" || ev.Subagent != nil {
			t.Errorf("main-agent event tagged as subagent: %+v", ev)
		}
		if ev.Type == EventTurnEnd {
			sawTurnEnd = true
		}
	}
	if !sawTurnEnd {
		t.Errorf("main-agent events have no turn_end: %+v", mainEvents)
	}
}

// TestRun_SubagentExtensionHooks checks that subagent lifecycle events reach
// Options.ExtensionEvent as subagent_start/subagent_end hooks (SPEC-D 5.6)
// even when Options.SubagentEvents is disabled, carrying the subagent identity
// and snapshot in the payload.
func TestRun_SubagentExtensionHooks(t *testing.T) {
	dir := t.TempDir()
	fc := subagentEventsClient("one")
	var hooks []struct {
		name    string
		payload map[string]any
	}
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		if req.Emit == nil {
			t.Fatalf("subagent %q has no event sink with ExtensionEvent set", req.ID)
		}
		req.Emit(Event{Type: EventTextDelta, Delta: "x", AgentRole: "helper"})
		req.Emit(Event{Type: EventSubagentStart, AgentRole: "helper", Subagent: &SubagentInfo{ID: req.ID, Role: "helper", Status: "running"}})
		req.Emit(Event{Type: EventSubagentEnd, AgentRole: "helper", Subagent: &SubagentInfo{
			ID: req.ID, Role: "helper", Status: "done", Step: 2, MaxSteps: 10,
			Usage: Usage{InputTokens: 3, OutputTokens: 4},
		}})
		return "sub result", nil
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: runner,
		ExtensionEvent: func(name string, payload map[string]any) {
			if name != "subagent_start" && name != "subagent_end" {
				return
			}
			hooks = append(hooks, struct {
				name    string
				payload map[string]any
			}{name, payload})
		},
	}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if len(hooks) != 2 {
		t.Fatalf("extension hooks = %+v, want subagent_start and subagent_end", hooks)
	}
	if hooks[0].name != "subagent_start" || hooks[1].name != "subagent_end" {
		t.Fatalf("hook names = %q/%q, want subagent_start/subagent_end", hooks[0].name, hooks[1].name)
	}
	for i, hk := range hooks {
		if hk.payload["id"] != "s1" || hk.payload["agent_id"] != "s1" || hk.payload["role"] != "helper" || hk.payload["agent_role"] != "helper" {
			t.Errorf("hook %d payload identity = %+v", i, hk.payload)
		}
		if _, ok := hk.payload["usage"]; ok != (i == 1) {
			t.Errorf("hook %d payload usage presence = %v, want %v: %+v", i, ok, i == 1, hk.payload)
		}
	}
	if hooks[0].payload["status"] != "running" || hooks[1].payload["status"] != "done" {
		t.Errorf("hook statuses = %v/%v, want running/done", hooks[0].payload["status"], hooks[1].payload["status"])
	}
	if usage, _ := hooks[1].payload["usage"].(map[string]any); usage["input_tokens"] != 3 || usage["output_tokens"] != 4 {
		t.Errorf("subagent_end usage = %#v, want input_tokens=3 output_tokens=4", hooks[1].payload["usage"])
	}
}

// TestRun_SubagentEventsDisabled checks that without Options.SubagentEvents the
// subagent request carries no event sink and the run is unchanged.
func TestRun_SubagentEventsDisabled(t *testing.T) {
	dir := t.TempDir()
	fc := subagentEventsClient("one")
	var got SubagentRequest
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		got = req
		return "sub result", nil
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: runner,
	}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if got.ID != "s1" {
		t.Errorf("subagent id = %q, want s1", got.ID)
	}
	if got.Emit != nil {
		t.Errorf("subagent event sink = non-nil without Options.SubagentEvents")
	}
}

// TestRun_SubagentEventsParallelUniqueIDs checks that parallel "agent" calls
// get distinct identifiers and that each subagent event carries the identifier
// of the subagent that emitted it (REQ-AGENT-005, ADR-0026 §5.1).
func TestRun_SubagentEventsParallelUniqueIDs(t *testing.T) {
	dir := t.TempDir()
	fc := subagentEventsClient("one", "two")
	var mu sync.Mutex
	ids := map[string]bool{}
	byDelta := map[string]string{}
	var active, maxActive int32
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		n := atomic.AddInt32(&active, 1)
		for {
			m := atomic.LoadInt32(&maxActive)
			if n <= m || atomic.CompareAndSwapInt32(&maxActive, m, n) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		mu.Lock()
		ids[req.ID] = true
		mu.Unlock()
		if req.Emit != nil {
			req.Emit(Event{Type: EventTextDelta, Delta: req.Prompt, AgentRole: "helper"})
		}
		return "res:" + req.Prompt, nil
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: runner,
		MaxParallelSubagents: 2,
		SubagentEvents: func(ev Event) {
			mu.Lock()
			byDelta[ev.Delta] = ev.AgentID
			mu.Unlock()
		},
	}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if maxActive < 2 {
		t.Fatalf("max concurrent subagents = %d, want 2 (parallel branch not exercised)", maxActive)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ids) != 2 {
		t.Fatalf("subagent ids = %v, want two distinct identifiers", ids)
	}
	for id := range ids {
		if id == "" {
			t.Error("subagent id is empty")
		}
	}
	for _, prompt := range []string{"one", "two"} {
		id, ok := byDelta[prompt]
		if !ok {
			t.Errorf("no event recorded for subagent %q", prompt)
			continue
		}
		if id == "" || !ids[id] {
			t.Errorf("event of subagent %q carries agent id %q, want one of %v", prompt, id, ids)
		}
	}
	if byDelta["one"] == byDelta["two"] {
		t.Errorf("parallel subagent events share agent id %q", byDelta["one"])
	}
}

// TestRun_SubagentEventsNestedPrefix checks that a nested run numbers its own
// subagents under the parent identifier ("s1.1", "s1.2") through
// Options.SubagentIDPrefix (REQ-AGENT-005).
func TestRun_SubagentEventsNestedPrefix(t *testing.T) {
	dir := t.TempDir()
	fc := subagentEventsClient("one", "two")
	var ids []string
	var tagged []string
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		ids = append(ids, req.ID)
		if req.Emit != nil {
			req.Emit(Event{Type: EventTextDelta, Delta: "x", AgentRole: "helper"})
		}
		return "sub result", nil
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: runner,
		SubagentIDPrefix: "s1.",
		SubagentEvents:   func(ev Event) { tagged = append(tagged, ev.AgentID) },
	}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if len(ids) != 2 || ids[0] != "s1.1" || ids[1] != "s1.2" {
		t.Fatalf("nested subagent ids = %v, want [s1.1 s1.2]", ids)
	}
	if len(tagged) != 2 || tagged[0] != "s1.1" || tagged[1] != "s1.2" {
		t.Errorf("nested event identities = %v, want [s1.1 s1.2]", tagged)
	}
}

// EOF: "subagent_events_test.go"
