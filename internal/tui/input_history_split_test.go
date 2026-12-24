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

	// A slash prefix navigates command history directly: the open command-name
	// menu does not need Esc and the cursor does not move to the line start
	// first.
	s.editBuffer = []rune("/")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/help keys" {
		t.Fatalf("Up after slash = %q, want /help keys", got)
	}
	if !s.completionDismissed {
		t.Fatalf("recalling command history must keep the completion menu closed")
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

// TestEditorHistorySlashCommandMenuBoundary verifies that command-name
// completion keeps arrow navigation for other entries while Up on the first
// entry starts command history, and that trailing-space command input also
// recalls commands directly without using prompt history.
func TestEditorHistorySlashCommandMenuBoundary(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	ctx := context.Background()
	s.hist = []string{"prompt one", "prompt two"}
	s.histIdx = len(s.hist)
	s.cmdHist = []string{"/help", "/help keys"}
	s.cmdHistIdx = len(s.cmdHist)

	s.editBuffer = []rune("/t")
	s.cursor = len(s.editBuffer)
	items := s.syncCompletions()
	if len(items) < 2 {
		t.Fatalf("/t completions = %v, want at least two", items)
	}
	first := items[0].Value
	s.handleKeyName(ctx, "down", 0, nil)
	if s.completionIdx != 1 || (len(items) > 1 && items[1].Value == first) {
		t.Fatalf("Down menu selection idx=%d, want 1", s.completionIdx)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if s.completionIdx != 0 || string(s.editBuffer) != "/t" {
		t.Fatalf("Up menu selection = %q idx=%d, want /t", string(s.editBuffer), s.completionIdx)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/help keys" {
		t.Fatalf("Up at first command completion = %q, want /help keys", got)
	}
	if !s.completionDismissed {
		t.Fatalf("history recall must keep the completion menu dismissed")
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := string(s.editBuffer); got != "/t" {
		t.Fatalf("Down from recalled command = %q, want /t draft", got)
	}
	if s.histIdx != len(s.hist) || s.draft != "" {
		t.Fatalf("prompt history changed after slash recall: idx=%d draft=%q", s.histIdx, s.draft)
	}

	// A slash line without a command-name or argument menu recalls the newest
	// command on the first Up.
	s.editBuffer = []rune("/pwd ")
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	s.completionDismissed = false
	if items := s.syncCompletions(); len(items) != 0 {
		t.Fatalf("/pwd completions = %v, want none", items)
	}
	s.cmdHistIdx = len(s.cmdHist)
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/help keys" {
		t.Fatalf("Up on slash line without menu = %q, want /help keys", got)
	}

	// Argument completion menus keep Up/Down selection instead of history.
	s.editBuffer = []rune("/thinking ")
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	s.completionDismissed = false
	s.completionIdx = 0
	argItems := s.syncCompletions()
	if len(argItems) < 2 {
		t.Fatalf("/thinking completions = %v, want at least two", argItems)
	}
	argFirst := string(s.editBuffer)
	s.handleKeyName(ctx, "down", 0, nil)
	if s.completionIdx != 1 || string(s.editBuffer) != argFirst {
		t.Fatalf("Down in argument menu = %q idx=%d, want menu selection", string(s.editBuffer), s.completionIdx)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	s.handleKeyName(ctx, "up", 0, nil)
	if string(s.editBuffer) != argFirst || s.completionIdx != 0 {
		t.Fatalf("Up in argument menu = %q idx=%d, want unchanged menu", string(s.editBuffer), s.completionIdx)
	}
}

// TestEditorHistorySlashCursorAndDown guards command history on a slash line
// from a middle cursor and Down when no command history is active.
func TestEditorHistorySlashCursorAndDown(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	ctx := context.Background()
	s.hist = []string{"prompt one"}
	s.histIdx = len(s.hist)
	s.cmdHist = []string{"/older", "/newer"}
	s.cmdHistIdx = len(s.cmdHist)
	s.editBuffer = []rune("/x")
	s.cursor = 1
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/newer" || s.cmdHistIdx != 1 {
		t.Fatalf("Up in slash line: buffer=%q idx=%d, want newest command", got, s.cmdHistIdx)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := string(s.editBuffer); got != "/x" || s.cmdHistIdx != 2 {
		t.Fatalf("Down restored draft = %q idx=%d, want original slash draft", got, s.cmdHistIdx)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := string(s.editBuffer); got != "/x" {
		t.Fatalf("Down with no active history changed slash draft to %q", got)
	}
	if s.histIdx != len(s.hist) || s.draft != "" {
		t.Fatalf("prompt history changed: idx=%d draft=%q", s.histIdx, s.draft)
	}

	// A multiline slash line moves between visual rows before browsing history.
	s.editBuffer = []rune("/cmd\nsecond")
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	s.completionDismissed = true
	s.cmdHistIdx = len(s.cmdHist)
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/cmd\nsecond" || s.cursor == 0 {
		t.Fatalf("Up inside multiline slash line: buffer=%q cursor=%d, want row movement", got, s.cursor)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := string(s.editBuffer); got != "/newer" {
		t.Fatalf("Up after reaching first row = %q, want /newer", got)
	}
}

// EOF: "input_history_split_test.go"
