// File: "transcript_mirror_test.go"

package tui

import (
	"fmt"
	"testing"

	"github.com/azorg/we/internal/config"
)

// mirrorTestSession builds an empty session for mirror equivalence checks.
func mirrorTestSession() *session {
	cfg := config.Default()
	return &session{cfg: cfg, rawMode: true, opts: Options{WorkDir: "/tmp"}}
}

func sameLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameRoles(a, b []viewRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].text != b[i].text || a[i].role != b[i].role || a[i].group != b[i].group || a[i].kind != b[i].kind {
			return false
		}
	}
	return true
}

// assertMirrorMatchesFullRender pins the incremental flat mirror (BUG 0082)
// to the reference full render of all elements and live segments.
func assertMirrorMatchesFullRender(t *testing.T, s *session) {
	t.Helper()
	want := s.renderElementsFlat()
	if !sameLines(s.transcript, want) {
		t.Fatalf("flat transcript diverged from full render:\n got=%q\nwant=%q", s.transcript, want)
	}
	if !sameLines(s.flatMirror, want) {
		t.Fatalf("flat mirror diverged from full render:\n got=%q\nwant=%q", s.flatMirror, want)
	}
}

// renderState snapshots the wrapped render of the current cached state.
func renderState(s *session) ([]string, []viewRow) {
	lines, _, views, _ := s.buildTranscriptData(120, false)
	return append([]string(nil), lines...), append([]viewRow(nil), views...)
}

// TestFlatMirrorFollowsIncrementalAppends checks that the incremental flat
// mirror stays identical to renderElementsFlat() across appended elements,
// inserted/deleted legacy lines, legacy reassignment, live streaming segments,
// tool block updates and view-setting changes (BUG 0082).
func TestFlatMirrorFollowsIncrementalAppends(t *testing.T) {
	s := mirrorTestSession()
	for i := 0; i < 4; i++ {
		s.appendElement(transcriptElement{
			Kind: entryUser, Group: "user",
			Lines: []string{"You:", fmt.Sprintf("> prompt %d", i)},
			Roles: []string{roleLabelUser, rolePlain},
		})
		assertMirrorMatchesFullRender(t, s)
		s.appendElement(transcriptElement{
			Kind:  entryAssistant,
			Group: "assistant",
			Lines: []string{fmt.Sprintf("answer %d", i), "second row"},
		})
		assertMirrorMatchesFullRender(t, s)
	}

	// Committed tool block plus one that is still running and then finishes.
	done := toolEntry{Name: "bash", Input: `{"command":"ls"}`, Output: "out\nline2", Duration: 1000000}
	s.toolEntries = append(s.toolEntries, done)
	s.appendToolElement(done)
	s.flushToolEntries()
	assertMirrorMatchesFullRender(t, s)

	running := toolEntry{Name: "read", Input: `{"path":"a.txt"}`, Running: true}
	s.toolEntries = append(s.toolEntries, running)
	s.appendToolElement(running)
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"service after tool"}})
	assertMirrorMatchesFullRender(t, s)
	s.updateToolElement(toolEntry{Name: "read", Input: `{"path":"a.txt"}`, Output: "body\nmore", Duration: 2000000})
	assertMirrorMatchesFullRender(t, s)

	// A tool element without a payload renders no rows.
	s.appendToolElement(toolEntry{Name: "empty"})
	s.elements[len(s.elements)-1].Tool = nil
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"after empty tool"}})
	assertMirrorMatchesFullRender(t, s)

	// Live streaming segments trail the committed element rows.
	s.appendStreamDelta(entryAssistant, "streaming text\nsecond stream row")
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"while streaming"}})
	assertMirrorMatchesFullRender(t, s)
	s.appendStreamDelta(entryAssistant, " more")
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"while streaming again"}})
	assertMirrorMatchesFullRender(t, s)
	s.streamThinking = "direct thinking field"
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"direct thinking set"}})
	assertMirrorMatchesFullRender(t, s)
	s.streamText = ""
	s.streamThinking = ""
	s.streamSegments = nil
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"stream cleared"}})
	assertMirrorMatchesFullRender(t, s)

	// View settings that shape flat rows must trigger a full relayout.
	s.elements = append(s.elements, transcriptElement{
		Kind: entryThinking, Group: "intermediate",
		Thinking: "t1\nt2\nt3\nt4\nt5\nt6", Level: "info",
	})
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"thinking mirror"}})
	assertMirrorMatchesFullRender(t, s)
	s.thinkingExpanded = true
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"after thinking expand"}})
	assertMirrorMatchesFullRender(t, s)
	s.toolExpanded = true
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"after tool expand"}})
	assertMirrorMatchesFullRender(t, s)

	// Legacy edits: appended, inserted and deleted flat lines rebuild the
	// typed elements and the mirror.
	s.transcript = append(s.transcript, "legacy appended line")
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"after legacy append"}})
	assertMirrorMatchesFullRender(t, s)

	s.transcript = append(s.transcript[:2], append([]string{"legacy inserted line"}, s.transcript[2:]...)...)
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"after legacy insert"}})
	assertMirrorMatchesFullRender(t, s)

	s.transcript = append(s.transcript[:1], s.transcript[3:]...)
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"after legacy delete"}})
	assertMirrorMatchesFullRender(t, s)

	s.transcript = []string{"You:", "> imported prompt", "Assistant:"}
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"after legacy assignment"}})
	assertMirrorMatchesFullRender(t, s)

	// Blank-line separation goes through the same mirror path.
	s.ensureBlankLine()
	assertMirrorMatchesFullRender(t, s)

	// The wrapped render (content and roles) must not change when the mirror
	// is rebuilt from scratch.
	beforeLines, beforeViews := renderState(s)
	s.rebuildMirror()
	s.invalidateTranscriptRender()
	afterLines, afterViews := renderState(s)
	if !sameLines(beforeLines, afterLines) {
		t.Fatalf("rebuild changed wrapped render:\n got=%q\nwant=%q", beforeLines, afterLines)
	}
	if !sameRoles(beforeViews, afterViews) {
		t.Fatalf("rebuild changed wrapped roles: rows %d vs %d", len(beforeViews), len(afterViews))
	}
}

// EOF: "transcript_mirror_test.go"
