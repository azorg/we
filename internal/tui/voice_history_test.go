// File: "voice_history_test.go"

package tui

import (
	"context"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

// TestShortcutEditorSubmitTextRecordsHistory verifies that a voice-dictated
// submission (extension submitText) is recorded in the input history so the
// Up arrow can recall it, matching keyboard submission (BUG: voice text was
// missing from history).
func TestShortcutEditorSubmitTextRecordsHistory(t *testing.T) {
	s := &session{rawMode: true, execDone: make(chan execOutcome, 1)}
	s.opts.Executor = func(_ context.Context, _ string, _ []llm.ContentBlock, _ []llm.Message,
		_ core.PermissionMode, _ string, _ core.Approver, _ func(core.Event)) (core.Result, error) {
		return core.Result{}, nil
	}
	const spoken = "голосовое сообщение в историю"
	editor := s.shortcutEditor(t.Context())
	commit := editor.Prepare("submitText", spoken)
	if commit == nil {
		t.Fatal("voice submission rejected")
	}
	commit()
	defer s.execCancel()
	<-s.execDone
	if len(s.hist) != 1 || s.hist[0] != spoken {
		t.Fatalf("voice submission not recorded in input history: %v", s.hist)
	}
	// Up arrow must recall the spoken line back into the editor.
	s.histIdx = len(s.hist)
	s.editBuffer = nil
	s.cursor = 0
	s.historyPrevious()
	if string(s.editBuffer) != spoken {
		t.Fatalf("up arrow did not recall voice line: %q", string(s.editBuffer))
	}
}

// EOF: "voice_history_test.go"
