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

func TestSessionPickerKeyNavigationAndEmptyPanel(t *testing.T) {
	s := newSessionPickerTest(t)
	if got := s.openSessionPickerQuery(""); got != "" || len(s.pickerRefs) != 3 {
		t.Fatalf("open = %q, refs=%v", got, s.pickerRefs)
	}
	for _, tc := range []struct {
		key  string
		want int
	}{{"up", 0}, {"down", 1}, {"pagedown", 2}, {"down", 2}, {"pageup", 0}} {
		if handled := s.handleSessionPickerKey(tc.key); !handled || s.pickerIdx != tc.want {
			t.Fatalf("%s: handled=%v index=%d, want handled at %d", tc.key, handled, s.pickerIdx, tc.want)
		}
	}
	for _, want := range []string{"threaded", "name", "messages", "-recent", "recent"} {
		if handled := s.handleSessionPickerKey("ctrl+s"); !handled || s.pickerSessionSort != want || len(s.pickerRefs) != 3 {
			t.Fatalf("sort: handled=%v sort=%q refs=%v, want sort %q with all sessions", handled, s.pickerSessionSort, s.pickerRefs, want)
		}
	}
	if got := s.openSessionPickerQuery("no-such-session"); got != "" || len(s.pickerRefs) != 0 {
		t.Fatalf("empty search = %q, refs=%v", got, s.pickerRefs)
	}
	if handled := s.handleSessionPickerKey("pagedown"); !handled || s.pickerIdx != 0 || s.selectedSessionID() != "" {
		t.Fatalf("empty page down: handled=%v index=%d refs=%v", handled, s.pickerIdx, s.pickerRefs)
	}
	lines := s.pickerPanelLines(80, 24)
	if len(lines) != 2 || lines[0] != `session> query="no-such-session" no matches` || lines[1] != "no matching sessions" {
		t.Fatalf("empty panel = %q", lines)
	}
	if handled := s.handleSessionPickerKey("enter"); !handled || s.picker != "" || s.sess != nil {
		t.Fatalf("empty enter: handled=%v picker=%q session=%+v", handled, s.picker, s.sess)
	}
}

func TestSessionPickerDeleteModalKeepsTargetUntilConfirmed(t *testing.T) {
	s := newSessionPickerTest(t)
	ctx := context.Background()
	if got := s.openSessionPickerQuery("re:^s-two$"); got != "" || s.selectedSessionID() != "s-two" {
		t.Fatalf("open = %q, refs=%v", got, s.pickerRefs)
	}
	if handled := s.handleSessionPickerKey("ctrl+d"); !handled || s.pickerMode != "confirm-delete" || s.pickerConfirmID != "s-two" {
		t.Fatalf("delete: handled=%v mode=%q target=%q", handled, s.pickerMode, s.pickerConfirmID)
	}
	lines := s.pickerPanelLines(40, 10)
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "session> 1/1 ") || lines[1] != "delete session s-two? y/N" || !strings.HasPrefix(lines[2], "→ s-two") {
		t.Fatalf("confirmation panel = %q", lines)
	}
	if handled := s.handleSessionPickerKey("down"); !handled || s.pickerIdx != 0 || s.pickerConfirmID != "s-two" {
		t.Fatalf("down in modal: handled=%v index=%d target=%q", handled, s.pickerIdx, s.pickerConfirmID)
	}
	if handled := s.handleSessionPickerKey("escape"); !handled || s.picker != "session" || s.pickerMode != "" || s.pickerConfirmID != "" {
		t.Fatalf("cancel: handled=%v picker=%q mode=%q target=%q", handled, s.picker, s.pickerMode, s.pickerConfirmID)
	}
	if loaded, err := s.store.Load(ctx, "s-two"); err != nil || loaded.Header.Name != "Beta feature" {
		t.Fatalf("cancel changed target: session=%+v err=%v", loaded, err)
	}
	if handled := s.handleSessionPickerKey("ctrl+d"); !handled || s.pickerConfirmID != "s-two" {
		t.Fatalf("reopen confirmation: handled=%v target=%q", handled, s.pickerConfirmID)
	}
	if handled := s.handleSessionPickerKey("enter"); !handled || s.pickerMode != "" || s.pickerConfirmID != "" || len(s.pickerRefs) != 0 {
		t.Fatalf("confirm: handled=%v mode=%q target=%q refs=%v", handled, s.pickerMode, s.pickerConfirmID, s.pickerRefs)
	}
	if loaded, err := s.store.Load(ctx, "s-two"); err == nil || loaded != nil {
		t.Fatalf("confirmed target still loads: session=%+v err=%v", loaded, err)
	}
	if loaded, err := s.store.Load(ctx, "s-one"); err != nil || loaded.Header.Name != "Alpha" {
		t.Fatalf("confirmation changed another session: session=%+v err=%v", loaded, err)
	}
}

// EOF: "session_picker_test.go"
