// File: "redaction_display_test.go"

package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

// TestPromptHistoryShowsTypedPrompt covers D-172: the prompt panel keeps the
// text the user entered (not a redaction substitution), and a masked session
// history is decoded back for local display when the substitution is known.
func TestPromptHistoryShowsTypedPrompt(t *testing.T) {
	s := newSubagentTestSession(t)
	typed := "mail me at user@example.com please"
	s.recordPrompt(typed)
	if len(s.promptHistory) != 1 || s.promptHistory[0] != typed {
		t.Fatalf("recordPrompt = %q, want the typed prompt %q", s.promptHistory, typed)
	}

	masked := s.redaction.Mask(typed)
	if masked == typed {
		t.Fatalf("redaction engine did not mask %q", typed)
	}
	s.history = []llm.Message{{Role: "user", Content: masked}}
	s.syncPromptHistory()
	if len(s.promptHistory) != 1 || s.promptHistory[0] != typed {
		t.Fatalf("syncPromptHistory = %q, want decoded %q", s.promptHistory, typed)
	}
}

// TestToolEntriesDecodeCommandsAndOutputs covers D-172: tool commands and
// outputs shown in the transcript restore known redaction substitutions.
func TestToolEntriesDecodeCommandsAndOutputs(t *testing.T) {
	s := newSubagentTestSession(t)
	rawInput := `{"command":"grep user@example.com notes.txt","path":"notes.txt"}`
	maskedInput := s.redaction.Mask(rawInput)
	if maskedInput == rawInput {
		t.Fatalf("redaction engine did not mask the tool command")
	}
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "bash", Input: maskedInput})
	if len(s.toolEntries) != 1 {
		t.Fatalf("tool entries = %d, want 1", len(s.toolEntries))
	}
	entry := s.toolEntries[0]
	var decoded map[string]string
	if err := json.Unmarshal([]byte(entry.Input), &decoded); err != nil {
		t.Fatalf("decoded tool input is not valid JSON: %v (%q)", err, entry.Input)
	}
	if decoded["command"] != "grep user@example.com notes.txt" {
		t.Errorf("tool command displayed = %q, want the decoded command", decoded["command"])
	}

	maskedOutput := s.redaction.Mask("matched user@example.com in notes.txt")
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "bash", Output: maskedOutput})
	if len(s.toolEntries) != 1 {
		t.Fatalf("tool entries = %d, want 1", len(s.toolEntries))
	}
	if !strings.Contains(s.toolEntries[0].Output, "user@example.com") {
		t.Errorf("tool output displayed = %q, want the decoded output", s.toolEntries[0].Output)
	}
}

// TestDecodeToolInputKeepsOriginalWhenNothingChanges checks that ordinary
// arguments are not re-encoded: key order and formatting stay as received.
func TestDecodeToolInputKeepsOriginalWhenNothingChanges(t *testing.T) {
	s := newSubagentTestSession(t)
	raw := `{"zeta":"plain", "alpha": [1, "two"]}`
	if got := s.decodeToolInputForDisplay(raw); got != raw {
		t.Fatalf("decodeToolInputForDisplay changed plain input: %q", got)
	}
}

// TestSubagentPromptDecodedForPanelAndCopy covers D-172: the subagent task
// prompt carried masked by core is decoded for the observation prompt panel
// and for the clipboard copy.
func TestSubagentPromptDecodedForPanelAndCopy(t *testing.T) {
	s := newSubagentTestSession(t)
	var copied string
	stub := &clipStub{handle: func(argv []string, stdin []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "xclip -selection clipboard") {
			copied = string(stdin)
			return "", true
		}
		return "", false
	}}
	s.clipboard = clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	raw := "inspect user@example.com settings"
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: s.redaction.Mask(raw)})
	s.selectSubagentTab("s1")
	st := s.subagentByID("s1")
	if st == nil {
		t.Fatal("subagent s1 missing")
	}
	panel := strings.Join(s.subagentPromptContentLines(st, 80), "\n")
	if !strings.Contains(panel, "user@example.com") {
		t.Errorf("subagent prompt panel = %q, want the decoded prompt", panel)
	}
	if got := s.handleCopySubagentPrompt(); got != "copied subagent prompt" {
		t.Fatalf("copy result = %q", got)
	}
	if copied != raw {
		t.Errorf("copied prompt = %q, want %q", copied, raw)
	}
}

// EOF: "redaction_display_test.go"
