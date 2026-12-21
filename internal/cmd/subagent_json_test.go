// File: "subagent_json_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

func TestJSONSubagentEventsAndIdentity(t *testing.T) {
	var buf bytes.Buffer
	w := newJSONEventWriter(&buf)
	start := &core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "do work", Model: "mock/m1", Depth: 1, Status: "running", MaxSteps: 4}
	end := &core.SubagentInfo{
		ID: "s1", Role: "helper", Model: "mock/m1", Depth: 1, Status: "done", Step: 2, MaxSteps: 4,
		Usage: core.Usage{InputTokens: 11, OutputTokens: 7, TotalTokens: 18, RequestBytes: 10, ResponseBytes: 20, Cost: 0.25, CostKnown: true, Currency: "USD"},
	}
	w.eventFor(core.Event{Type: core.EventSubagentStart, AgentID: "s1", AgentRole: "helper", Subagent: start}, "p1")
	w.eventFor(core.Event{Type: core.EventTextDelta, AgentID: "s1", AgentRole: "helper", Delta: "hi"}, "p1")
	w.eventFor(core.Event{Type: core.EventToolStart, AgentID: "s1", AgentRole: "helper", Tool: "read", Input: `{"path":"a"}`}, "p1")
	w.eventFor(core.Event{Type: core.EventSubagentEnd, AgentID: "s1", AgentRole: "helper", Subagent: end}, "p1")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("JSONL lines = %d, want 4: %q", len(lines), buf.String())
	}
	var records []map[string]any
	for _, line := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("line not JSON: %q (%v)", line, err)
		}
		records = append(records, rec)
	}
	if records[0]["type"] != "subagent_start" || records[3]["type"] != "subagent_end" {
		t.Errorf("subagent lifecycle types = %v/%v", records[0]["type"], records[3]["type"])
	}
	for _, rec := range records {
		if rec["agent_id"] != "s1" || rec["agent_role"] != "helper" || rec["requestId"] != "p1" {
			t.Errorf("record missing subagent identity/correlation: %v", rec)
		}
	}
	startInfo, _ := records[0]["subagent"].(map[string]any)
	if startInfo["id"] != "s1" || startInfo["role"] != "helper" || startInfo["prompt"] != "do work" || startInfo["model"] != "mock/m1" || startInfo["status"] != "running" {
		t.Errorf("subagent_start snapshot = %v", startInfo)
	}
	endInfo, _ := records[3]["subagent"].(map[string]any)
	if endInfo["status"] != "done" || endInfo["step"] != float64(2) || endInfo["max_steps"] != float64(4) {
		t.Errorf("subagent_end snapshot = %v", endInfo)
	}
	usage, _ := endInfo["usage"].(map[string]any)
	if usage["input_tokens"] != float64(11) || usage["output_tokens"] != float64(7) || usage["cost_known"] != true || usage["currency"] != "USD" {
		t.Errorf("subagent_end usage = %v", usage)
	}
	if records[1]["delta"] != "hi" || records[2]["tool"] != "read" {
		t.Errorf("subagent transcript records = %v / %v", records[1], records[2])
	}
}

// EOF: "subagent_json_test.go"
