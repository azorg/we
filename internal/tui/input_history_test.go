// File: "input_history_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

// TestWizardAnswersNotInChatHistory verifies that answers entered through the
// wizard (including menu/Tab selections and hidden API keys) never enter the
// shared chat input history and cannot be recalled with Up/Down, while normal
// chat lines still are recorded.
func TestWizardAnswersNotInChatHistory(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	ctx := context.Background()
	s.hist = []string{"previous chat line"}
	s.histIdx = len(s.hist)

	if out := s.handleCommand("/models add"); out != "" || !s.wizard {
		t.Fatalf("wizard did not start: out=%q wizard=%v", out, s.wizard)
	}
	// Up must not inject a chat line into the wizard provider answer.
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "" {
		t.Fatalf("Up recalled chat history into wizard prompt: %q", got)
	}

	// Provider answer submitted through the editor.
	s.insertText("local")
	s.handleKeyName(ctx, "enter", 0, nil)
	if !s.wizard {
		t.Fatalf("wizard finished after provider answer")
	}
	// Choose an API answer from the wizard completion menu (Up, Tab, Enter).
	s.insertText("o")
	s.handleKeyName(ctx, "up", 0, nil)
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := string(s.editBuffer); got != "openai-completions" {
		t.Fatalf("wizard menu selection = %q, want openai-completions", got)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	// Jump to the hidden api-key step and submit a secret.
	secret := "sk-wizard-secret-0056"
	for i, st := range s.wizardSteps {
		if st.Key == "api-key" {
			s.wizardStep = i
			break
		}
	}
	s.insertText(secret)
	s.handleKeyName(ctx, "enter", 0, nil)
	if !s.wizard {
		t.Fatalf("wizard finished after api-key answer")
	}
	if len(s.hist) != 1 || s.hist[0] != "previous chat line" {
		t.Fatalf("wizard answers recorded in chat history: %#v", s.hist)
	}
	if strings.Contains(strings.Join(s.transcript, "\n"), secret) {
		t.Fatalf("wizard api-key leaked to transcript: %v", s.transcript)
	}
	// Cancel the wizard; modal state must not have touched the chat history.
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.wizard {
		t.Fatalf("Esc did not cancel wizard")
	}
	if len(s.hist) != 1 || s.hist[0] != "previous chat line" {
		t.Fatalf("wizard changed chat history: %#v", s.hist)
	}

	// A normal chat submission is still recorded and can be recalled.
	s.opts.Executor = func(context.Context, string, []llm.ContentBlock, []llm.Message, core.PermissionMode, string, core.Approver, func(core.Event)) (core.Result, error) {
		return core.Result{Text: "ok"}, nil
	}
	s.insertText("hello chat")
	s.handleKeyName(ctx, "enter", 0, nil)
	if len(s.hist) != 2 || s.hist[1] != "hello chat" {
		t.Fatalf("normal chat line not recorded: %#v", s.hist)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "hello chat" {
		t.Fatalf("Up did not recall normal chat line: %q", got)
	}
}

// TestTrustPromptAnswerNotInChatHistory verifies that a y/n trust answer is
// not stored in the chat input history.
func TestTrustPromptAnswerNotInChatHistory(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	ctx := context.Background()
	s.trustPrompt = true
	s.insertText("y")
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.trustPrompt {
		t.Fatalf("trust prompt did not complete")
	}
	if len(s.hist) != 0 {
		t.Fatalf("trust answer recorded in chat history: %#v", s.hist)
	}
}

// TestEnergyWizardAnswerNotInChatHistory verifies that energy wizard answers
// stay out of the chat input history.
func TestEnergyWizardAnswerNotInChatHistory(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	ctx := context.Background()
	s.energyWizard = true
	s.energyMode = "set"
	s.energyModelRef = "p1/m1"
	s.energyData = map[string]string{}
	s.energySteps = []energyPrompt{
		{key: "power-watts", prompt: "Power draw watts (optional):"},
		{key: "currency", prompt: "Currency [USD]:", def: "USD"},
	}
	s.energyStep = 0
	s.insertText("42")
	s.handleKeyName(ctx, "enter", 0, nil)
	if !s.energyWizard {
		t.Fatalf("energy wizard ended early")
	}
	if len(s.hist) != 0 {
		t.Fatalf("energy answer recorded in chat history: %#v", s.hist)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.energyWizard {
		t.Fatalf("Esc did not cancel energy wizard")
	}
}

// TestModalInputHistoryDisabled checks that every transient modal prompt
// suppresses the shared chat input history in both raw and line modes.
func TestModalInputHistoryDisabled(t *testing.T) {
	cases := []struct {
		name  string
		setup func(s *session)
		want  bool
	}{
		{"normal", func(s *session) {}, false},
		{"wizard", func(s *session) { s.wizard = true }, true},
		{"energy", func(s *session) { s.energyWizard = true }, true},
		{"trust prompt", func(s *session) { s.trustPrompt = true }, true},
		{"trust menu", func(s *session) { s.trustMenu = &trustMenu{} }, true},
		{"config menu", func(s *session) { s.cfgMenu = &configMenuState{} }, true},
		{"model menu", func(s *session) { s.modelMenu = &modelMenuState{} }, true},
		{"picker", func(s *session) { s.picker = "session" }, true},
		{"approval", func(s *session) { s.pendingApproval = &approvalCall{} }, true},
		{"redaction", func(s *session) { s.pendingRedaction = &redactionCall{} }, true},
		{"search", func(s *session) { s.searchOpen = true }, true},
		{"observing", func(s *session) { s.observing = "sub1" }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &session{}
			tc.setup(s)
			if got := s.inputHistoryDisabled(); got != tc.want {
				t.Fatalf("inputHistoryDisabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

// EOF: "input_history_test.go"
