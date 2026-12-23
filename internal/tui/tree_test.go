// File: "tree_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func newTreeTestSession(t *testing.T) *session {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionpkg.NewFileStore(t.TempDir())
	s := &session{
		opts:  Options{WorkDir: t.TempDir(), Config: config.Default()},
		cfg:   config.Default(),
		store: store,
		history: []llm.Message{
			{Role: "user", Content: "first question"},
			{Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: "answer one"}, {Type: "tool_use", ID: "t1", Name: "read", Input: []byte(`{"path":"a"}`)}}},
			{Role: "user", Content: []llm.ContentBlock{{Type: "tool_result", ToolUseID: "t1", Content: "data"}}},
			{Role: "assistant", Content: "final answer"},
		},
	}
	return s
}

func TestTreePickerForksPrefix(t *testing.T) {
	s := newTreeTestSession(t)
	text := s.openTreePicker("")
	if !strings.Contains(text, "select message to fork from") || !strings.Contains(text, "1) 1 user") || !strings.Contains(text, "4) 4 assistant") {
		t.Fatalf("tree picker text = %q", text)
	}
	if s.picker != "tree" || len(s.pickerItems) != 4 {
		t.Fatalf("picker state = %q items=%d", s.picker, len(s.pickerItems))
	}
	out := s.handlePickerInput("2")
	if !strings.HasPrefix(out, "forked session: ") {
		t.Fatalf("select tree item = %q", out)
	}
	if len(s.history) != 2 {
		t.Fatalf("forked history = %d, want 2", len(s.history))
	}
	forkID := s.sess.Header.ID
	loaded, err := s.store.Load(context.Background(), forkID)
	if err != nil || len(loaded.Messages) != 2 {
		t.Fatalf("loaded fork = %+v err=%v", loaded, err)
	}
}

func TestTreeFiltersAndForkCommand(t *testing.T) {
	s := newTreeTestSession(t)
	text := s.openTreePicker("user")
	if strings.Contains(text, "tool_result") || !strings.Contains(text, "1) 1 user") {
		t.Errorf("user filter output = %q", text)
	}
	if strings.Contains(text, "4) 4 assistant") {
		t.Errorf("user filter included assistant: %q", text)
	}
	s.picker = ""
	s.pickerTree = nil
	text = s.openTreePicker("noTools")
	if !strings.Contains(text, "1) 1 user") || !strings.Contains(text, "2) 4 assistant") || strings.Contains(text, "2) 2 assistant") {
		t.Errorf("noTools filter output = %q", text)
	}
	s.picker = ""
	s.pickerTree = nil
	if out := s.openTreePicker("bogus"); !strings.HasPrefix(out, "error: unknown tree filter") {
		t.Errorf("unknown filter = %q", out)
	}
	if out := s.handleFork("fork", []string{"99"}); !strings.Contains(out, "out of range") {
		t.Errorf("fork out of range = %q", out)
	}
	if out := s.handleFork("fork", []string{"3"}); !strings.HasPrefix(out, "forked session: ") || len(s.history) != 3 {
		t.Errorf("fork 3 = %q history=%d", out, len(s.history))
	}
	if out := s.handleFork("fork", []string{"bad"}); !strings.Contains(out, "usage: /fork") {
		t.Errorf("fork bad arg = %q", out)
	}
}

func TestTreePickerKeysKeepSelectionInBounds(t *testing.T) {
	s := newTreeTestSession(t)
	s.rawMode = true
	if out := s.openTreePicker("all"); out != "" || len(s.pickerTree) != 4 {
		t.Fatalf("open tree = %q, indices=%v", out, s.pickerTree)
	}
	for _, tc := range []struct {
		key          string
		index, count int
		message      int
	}{
		{"pagedown", 3, 4, 4},
		{"ctrl+left", 1, 2, 4},
		{"pageup", 0, 2, 1},
		{"up", 0, 2, 1},
		{"down", 1, 2, 4},
		{"ctrl+right", 1, 4, 2},
		{"ctrl+u", 0, 1, 1},
		{"ctrl+a", 0, 4, 1},
	} {
		if handled := s.handleTreePickerKey(tc.key); !handled || s.pickerIdx != tc.index || len(s.pickerTree) != tc.count || s.treePickerSelectedIndex() != tc.message {
			t.Fatalf("%s: handled=%v index=%d messages=%v; want index=%d count=%d selected message=%d", tc.key, handled, s.pickerIdx, s.pickerTree, tc.index, tc.count, tc.message)
		}
	}
	if handled := s.handleTreePickerByte('z'); !handled || s.treeQuery != "z" || len(s.pickerTree) != 0 {
		t.Fatalf("query: handled=%v query=%q messages=%v", handled, s.treeQuery, s.pickerTree)
	}
	if handled := s.handleTreePickerKey("pagedown"); !handled || s.pickerIdx != 0 || s.treePickerSelectedIndex() != 0 {
		t.Fatalf("empty page down: handled=%v index=%d messages=%v", handled, s.pickerIdx, s.pickerTree)
	}
	if lines := s.pickerPanelLines(40, 10); len(lines) != 1 || lines[0] != "tree> no matching messages" {
		t.Fatalf("empty tree panel = %q", lines)
	}
	if handled := s.handleTreePickerKey("backspace"); !handled || s.treeQuery != "" || len(s.pickerTree) != 4 {
		t.Fatalf("clear query: handled=%v query=%q messages=%v", handled, s.treeQuery, s.pickerTree)
	}
	if handled := s.handleTreePickerKey("end"); handled {
		t.Fatal("unsupported key was consumed by the tree picker")
	}
}

func TestTreePickerPanelKeepsEndSelectionVisibleInNarrowWindow(t *testing.T) {
	s := &session{picker: "tree", pickerItems: []string{"first", "second", "third", strings.Repeat("界", 30)}, pickerIdx: 3}
	lines := s.pickerPanelLines(40, 6)
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "tree> 4/4 filter=default") || lines[1] != "  third" || !strings.HasPrefix(lines[2], "→ 界") || !strings.HasSuffix(lines[2], "…") {
		t.Fatalf("narrow tree panel = %q", lines)
	}
	for _, line := range lines {
		// The dock uses a 39-column editor within the 40-column terminal.
		wrapped, row, col := wrapEditorInput([]rune(line), 0, 39)
		if len(wrapped) != 1 || wrapped[0] != line || row != 0 || col != 0 {
			t.Fatalf("line %q wraps in the editor: %q, cursor=(%d,%d)", line, wrapped, row, col)
		}
	}
}

// EOF: "tree_test.go"
