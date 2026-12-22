// File: "input_history_split_test.go"

package tui

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

// submitHistoryLine types line into the raw editor and presses Enter.
func submitHistoryLine(s *session, ctx context.Context, line string) {
	s.editBuffer = []rune(line)
	s.cursor = len(s.editBuffer)
	s.handleKeyName(ctx, "enter", 0, nil)
}

// stubHistoryExecutor replaces the LLM executor with a no-op answer so prompt
// submissions do not touch a provider.
func stubHistoryExecutor(s *session) {
	s.opts.Executor = func(context.Context, string, []llm.ContentBlock, []llm.Message, core.PermissionMode, string, core.Approver, func(core.Event)) (core.Result, error) {
		return core.Result{Text: "ok"}, nil
	}
}

// TestEditorHistorySplitsCommandsAndPrompts verifies that submitted prompts
// and slash commands go to independent editor history streams and that Up/Down
// browse the stream selected by the current editor content.
func TestEditorHistorySplitsCommandsAndPrompts(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	stubHistoryExecutor(s)
	ctx := context.Background()

	submitHistoryLine(s, ctx, "first prompt")
	submitHistoryLine(s, ctx, "second prompt")
	submitHistoryLine(s, ctx, "/help")
	submitHistoryLine(s, ctx, "/help keys")

	if want := []string{"first prompt", "second prompt"}; !reflect.DeepEqual(s.hist, want) {
		t.Fatalf("prompt history = %#v, want %#v", s.hist, want)
	}
	if want := []string{"/help", "/help keys"}; !reflect.DeepEqual(s.cmdHist, want) {
		t.Fatalf("command history = %#v, want %#v", s.cmdHist, want)
	}

	// Empty editor browses prompt history only.
	s.editBuffer = nil
	s.cursor = 0
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "second prompt" {
		t.Fatalf("empty Up = %q, want second prompt", got)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "first prompt" {
		t.Fatalf("second Up = %q, want first prompt", got)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := string(s.editBuffer); got != "second prompt" {
		t.Fatalf("Down = %q, want second prompt", got)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := string(s.editBuffer); got != "" {
		t.Fatalf("Down past newest = %q, want draft restored", got)
	}

	// A slash prefix switches navigation to the command history. Esc closes the
	// live completion menu, the first Up only moves the cursor to the line
	// start (pi semantics), and the second one recalls the newest command.
	s.editBuffer = []rune("/")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(ctx, "escape", 0, nil)
	if got := string(s.editBuffer); got != "/" {
		t.Fatalf("Esc closed menu but changed input to %q", got)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/" || s.cursor != 0 {
		t.Fatalf("first Up after slash = %q cursor=%d, want cursor at line start", got, s.cursor)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/help keys" {
		t.Fatalf("Up after slash = %q, want /help keys", got)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/help" {
		t.Fatalf("second Up after slash = %q, want /help", got)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := string(s.editBuffer); got != "/help keys" {
		t.Fatalf("Down in command history = %q, want /help keys", got)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := string(s.editBuffer); got != "/" {
		t.Fatalf("Down past newest command = %q, want slash draft restored", got)
	}
}

// TestEditorHistoryNeverMixesStreams verifies that an empty command history
// does not fall back to prompts and vice versa, and that switching streams
// resets browsing in the other stream.
func TestEditorHistoryNeverMixesStreams(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	stubHistoryExecutor(s)
	ctx := context.Background()

	s.hist = []string{"p1", "p2"}
	s.histIdx = len(s.hist)
	s.editBuffer = []rune("/")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(ctx, "escape", 0, nil)
	s.handleKeyName(ctx, "up", 0, nil)
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/" {
		t.Fatalf("Up with empty command history recalled %q, want slash unchanged", got)
	}

	s = setupTestSession(t)
	s.rawMode = true
	stubHistoryExecutor(s)
	s.cmdHist = []string{"/c1", "/c2"}
	s.cmdHistIdx = len(s.cmdHist)
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "" {
		t.Fatalf("empty Up with command-only history recalled %q, want empty", got)
	}

	s = setupTestSession(t)
	s.rawMode = true
	stubHistoryExecutor(s)
	s.hist = []string{"p1", "p2"}
	s.histIdx = len(s.hist)
	s.cmdHist = []string{"/c1", "/c2"}
	s.cmdHistIdx = len(s.cmdHist)

	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "p2" {
		t.Fatalf("Up = %q, want p2", got)
	}
	s.editBuffer = []rune("/")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(ctx, "escape", 0, nil)
	s.handleKeyName(ctx, "up", 0, nil)
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/c2" {
		t.Fatalf("Up after slash = %q, want /c2", got)
	}
	if s.histIdx != len(s.hist) || s.draft != "" {
		t.Fatalf("prompt stream not reset after stream switch: histIdx=%d draft=%q", s.histIdx, s.draft)
	}
	s.editBuffer = nil
	s.cursor = 0
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "p2" {
		t.Fatalf("Up back in prompt stream = %q, want p2", got)
	}
}

// TestEditorHistoryDedupPerStream verifies that consecutive duplicate lines
// are skipped inside their own stream only.
func TestEditorHistoryDedupPerStream(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	stubHistoryExecutor(s)
	ctx := context.Background()

	submitHistoryLine(s, ctx, "same prompt")
	submitHistoryLine(s, ctx, "same prompt")
	submitHistoryLine(s, ctx, "/help")
	submitHistoryLine(s, ctx, "/help")
	submitHistoryLine(s, ctx, "same prompt")

	if want := []string{"same prompt"}; !reflect.DeepEqual(s.hist, want) {
		t.Fatalf("prompt history = %#v, want %#v", s.hist, want)
	}
	if want := []string{"/help"}; !reflect.DeepEqual(s.cmdHist, want) {
		t.Fatalf("command history = %#v, want %#v", s.cmdHist, want)
	}
}

// TestEditorHistoryModalSuppressesCommandStream verifies that transient modal
// modes suppress command history as well as prompt history.
func TestEditorHistoryModalSuppressesCommandStream(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	ctx := context.Background()

	s.cmdHist = []string{"/help"}
	s.cmdHistIdx = len(s.cmdHist)
	s.wizard = true
	s.editBuffer = []rune("/")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(ctx, "up", 0, nil)
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/" {
		t.Fatalf("Up in modal mode recalled command %q", got)
	}
	s.recordHistory("/help")
	if want := []string{"/help"}; !reflect.DeepEqual(s.cmdHist, want) {
		t.Fatalf("modal recordHistory changed command history: %#v", s.cmdHist)
	}
}

// TestEditorHistoryLimit verifies that both editor history streams keep only
// the newest DefaultHistoryLimit entries and that browsing starts at the
// newest entry after trimming.
func TestEditorHistoryLimit(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	stubHistoryExecutor(s)
	ctx := context.Background()
	limit := cliui.DefaultHistoryLimit

	for i := 0; i < limit+5; i++ {
		submitHistoryLine(s, ctx, fmt.Sprintf("prompt %03d", i))
	}
	if len(s.hist) != limit {
		t.Fatalf("prompt history len = %d, want %d", len(s.hist), limit)
	}
	if s.hist[0] != "prompt 005" || s.hist[limit-1] != fmt.Sprintf("prompt %03d", limit+4) {
		t.Fatalf("prompt history bounds = %q..%q", s.hist[0], s.hist[limit-1])
	}
	if s.histIdx != len(s.hist) || s.draft != "" {
		t.Fatalf("prompt history state = idx %d draft %q", s.histIdx, s.draft)
	}
	s.editBuffer = nil
	s.cursor = 0
	s.handleKeyName(ctx, "up", 0, nil)
	if got, want := string(s.editBuffer), fmt.Sprintf("prompt %03d", limit+4); got != want {
		t.Fatalf("Up after trim = %q, want %q", got, want)
	}

	for i := 0; i < limit+3; i++ {
		s.recordHistory(fmt.Sprintf("/cmd %03d", i))
	}
	if len(s.cmdHist) != limit {
		t.Fatalf("command history len = %d, want %d", len(s.cmdHist), limit)
	}
	if s.cmdHist[0] != "/cmd 003" || s.cmdHist[limit-1] != fmt.Sprintf("/cmd %03d", limit+2) {
		t.Fatalf("command history bounds = %q..%q", s.cmdHist[0], s.cmdHist[limit-1])
	}
}

// EOF: "input_history_split_test.go"
