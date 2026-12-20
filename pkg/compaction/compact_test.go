// File: "compact_test.go"

package compaction

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestCompactKeepsRecentAndSummarizes(t *testing.T) {
	var msgs []llm.Message
	for i := 0; i < 10; i++ {
		msgs = append(msgs, llm.Message{Role: "user", Content: "message " + string(rune('a'+i))})
	}
	res := Compact(msgs, Options{KeepRecent: 3, Instructions: "focus on tests"})
	if res.Removed != 7 || res.Kept != 3 {
		t.Fatalf("removed=%d kept=%d", res.Removed, res.Kept)
	}
	if len(res.Messages) != 4 || res.Messages[0].Role != "user" {
		t.Errorf("compacted messages = %d %+v", len(res.Messages), res.Messages)
	}
	if !strings.Contains(res.Summary, "focus on tests") || !strings.Contains(res.Summary, "message a") {
		t.Errorf("summary = %q", res.Summary)
	}
	if text, _ := res.Messages[len(res.Messages)-1].Content.(string); text != "message j" {
		t.Errorf("tail = %q", text)
	}
	short := Compact(msgs[:2], Options{KeepRecent: 5})
	if short.Removed != 0 || len(short.Messages) != 2 {
		t.Errorf("short compact = %+v", short)
	}
}

func TestCompactDoesNotOrphanToolResult(t *testing.T) {
	msgs := []llm.Message{
		{Role: "user", Content: "a"},
		{Role: "assistant", Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "read"}}},
		{Role: "user", Content: []llm.ContentBlock{{Type: "tool_result", ToolUseID: "1", Content: "x"}}},
		{Role: "assistant", Content: "done"},
	}
	res := Compact(msgs, Options{KeepRecent: 2})
	if res.Messages[1].Role != "assistant" {
		// If tail starts at tool_result, the preceding tool_use must be kept.
		if hasToolResult(res.Messages[1]) {
			t.Errorf("compacted history starts with orphaned tool_result: %+v", res.Messages)
		}
	}
}

func TestCompactTokenBudgetAndModelSummary(t *testing.T) {
	var msgs []llm.Message
	for i := 0; i < 8; i++ {
		msgs = append(msgs, llm.Message{Role: "user", Content: strings.Repeat("word ", 20) + string(rune('a'+i))})
	}
	res := Compact(msgs, Options{KeepRecentTokens: 40})
	if res.Removed == 0 || res.Kept == 0 || len(res.Messages) != res.Kept+1 {
		t.Fatalf("token budget compact = removed=%d kept=%d len=%d", res.Removed, res.Kept, len(res.Messages))
	}
	if len(res.RemovedMessages) != res.Removed {
		t.Errorf("RemovedMessages = %d, want %d", len(res.RemovedMessages), res.Removed)
	}
	prompt := SummaryPrompt(res.RemovedMessages, "focus")
	if !strings.Contains(prompt, "Focus instructions: focus") || !strings.Contains(prompt, "Conversation:") {
		t.Errorf("SummaryPrompt = %q", prompt)
	}
	res2 := Compact(msgs, Options{KeepRecent: 2, Summary: "MODEL-SUMMARY"})
	if !strings.Contains(res2.Summary, "MODEL-SUMMARY") || !strings.Contains(res2.Summary, "[Compacted earlier conversation: 6 message(s) folded]") {
		t.Errorf("model summary = %q", res2.Summary)
	}
}

// EOF: "compact_test.go"
