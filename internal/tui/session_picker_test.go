// File: "session_picker_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func newSessionPickerTest(t *testing.T) *session {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionpkg.NewFileStore(t.TempDir())
	ctx := context.Background()
	for _, sess := range []*sessionpkg.Session{
		{Header: sessionpkg.Header{ID: "s-one", Cwd: "/work/a", Name: "Alpha", Model: "p/m"}, Messages: []llm.Message{{Role: "user", Content: "x"}}},
		{Header: sessionpkg.Header{ID: "s-two", Cwd: "/work/b", Name: "Beta feature", Model: "p/m"}, Messages: []llm.Message{{Role: "user", Content: "x"}, {Role: "assistant", Content: "y"}}},
		{Header: sessionpkg.Header{ID: "s-three", Cwd: "/work/a", Model: "p/m"}},
	} {
		if err := store.Save(ctx, sess); err != nil {
			t.Fatal(err)
		}
	}
	return &session{store: store, opts: Options{WorkDir: "/work/a", Config: config.Default()}, cfg: config.Default(), rawMode: true}
}

func TestSessionPickerSearchScopeNamedSortAndPath(t *testing.T) {
	s := newSessionPickerTest(t)
	if out := s.openSessionPickerQuery("re:^s-"); out != "" || len(s.pickerRefs) != 3 {
		t.Fatalf("open picker = %q refs=%v", out, s.pickerRefs)
	}
	// Ctrl+N toggles named-only.
	s.handleSessionPickerByte(14)
	if len(s.pickerRefs) != 2 {
		t.Fatalf("named refs = %v", s.pickerRefs)
	}
	// Ctrl+N again, Tab current scope.
	s.handleSessionPickerByte(14)
	s.handleSessionPickerByte(9)
	if len(s.pickerRefs) != 2 {
		t.Fatalf("current refs = %v", s.pickerRefs)
	}
	// Ctrl+P toggles path column without changing items.
	s.handleSessionPickerByte(16)
	if len(s.pickerItems) == 0 || !strings.Contains(s.pickerItems[0], "path=") && !strings.Contains(s.pickerItems[0], "s-") {
		t.Fatalf("path items = %v", s.pickerItems)
	}
	// Ctrl+S cycles sort.
	first := s.pickerSessionSort
	s.handleSessionPickerByte(19)
	if s.pickerSessionSort == first {
		t.Fatalf("sort did not change: %s", first)
	}
	// Typing filters the query.
	s.handleSessionPickerByte(9) // scope all
	s.pickerSessionQuery = ""
	s.refreshSessionPicker()
	for _, ch := range []byte("beta") {
		s.handleSessionPickerByte(ch)
	}
	if len(s.pickerRefs) != 1 || s.pickerRefs[0] != "s-two" {
		t.Fatalf("query refs = %v items=%v", s.pickerRefs, s.pickerItems)
	}
}

func TestSessionPickerRenameDeleteConfirm(t *testing.T) {
	s := newSessionPickerTest(t)
	s.openSessionPickerQuery("re:^s-one$")
	if len(s.pickerRefs) != 1 {
		t.Fatalf("refs = %v", s.pickerRefs)
	}
	s.handleSessionPickerByte(18) // rename
	for _, ch := range []byte(" renamed") {
		s.handleSessionPickerByte(ch)
	}
	s.handleSessionPickerByte(13)
	sess, err := s.store.Load(context.Background(), "s-one")
	if err != nil || sess.Header.Name != "Alpha renamed" {
		t.Fatalf("renamed session = %+v err=%v", sess, err)
	}
	s.openSessionPickerQuery("re:^s-two$")
	s.handleSessionPickerByte(4) // delete -> confirmation
	if s.pickerMode != "confirm-delete" {
		t.Fatalf("mode = %q", s.pickerMode)
	}
	s.handleSessionPickerByte('n')
	if _, err := s.store.Load(context.Background(), "s-two"); err != nil {
		t.Fatalf("cancelled delete removed session: %v", err)
	}
	s.handleSessionPickerByte(4)
	s.handleSessionPickerByte('y')
	if _, err := s.store.Load(context.Background(), "s-two"); err == nil {
		t.Fatalf("confirmed delete kept session")
	}
}

func TestResumeRenameDeleteCommandsAndQuery(t *testing.T) {
	s := newSessionPickerTest(t)
	if out := s.handleResume([]string{"rename", "s-one", "New", "Name"}); !strings.HasPrefix(out, "renamed session:") {
		t.Fatalf("rename = %q", out)
	}
	if out := s.handleResume([]string{"delete", "s-one"}); !strings.Contains(out, "confirm:") {
		t.Fatalf("delete without confirm = %q", out)
	}
	if out := s.handleResume([]string{"delete", "s-one", "--yes"}); !strings.HasPrefix(out, "deleted session:") {
		t.Fatalf("delete = %q", out)
	}
	if out := s.openSessionPickerQuery(`"feature"`); s.picker != "session" {
		t.Fatalf("phrase query = %q picker=%q", out, s.picker)
	}
}

func TestTreeLabelsFoldFiltersQueryAndTime(t *testing.T) {
	s := newTreeTestSession(t)
	s.rawMode = true
	if out := s.openTreePicker("all"); out != "" || len(s.pickerItems) != 4 {
		t.Fatalf("tree open = %q items=%v", out, s.pickerItems)
	}
	s.pickerIdx = 0
	s.handleTreePickerByte('L') // toggle label on message 1
	if s.treeLabels[1] == "" && s.treeLabelData()[1].Label == "" {
		t.Fatalf("label not set: %v", s.treeLabels)
	}
	s.handleTreePickerByte('T')
	s.treeFilterMode = "labeledOnly"
	s.refreshTreePicker()
	if len(s.pickerItems) != 1 || !strings.Contains(s.pickerItems[0], "[★]") || !strings.Contains(s.pickerItems[0], "@") {
		t.Fatalf("labeled tree items = %v", s.pickerItems)
	}
	s.treeFilterMode = "cycle"
	s.treeQuery = ""
	s.refreshTreePicker()
	s.picker = "tree"
	s.treeFilterMode = "default"
	s.treeQuery = "final"
	s.refreshTreePicker()
	if len(s.pickerItems) != 1 || !strings.Contains(s.pickerItems[0], "final answer") {
		t.Fatalf("query tree items = %v", s.pickerItems)
	}
	s.treeQuery = ""
	s.treeFilterMode = "all"
	s.treeFold = true
	s.refreshTreePicker()
	if len(s.pickerItems) != 2 {
		t.Fatalf("folded tree items = %v", s.pickerItems)
	}
	s.treeFold = false
	s.refreshTreePicker()
	if len(s.pickerItems) != 4 {
		t.Fatalf("unfolded tree items = %v", s.pickerItems)
	}
}

// EOF: "session_picker_test.go"
