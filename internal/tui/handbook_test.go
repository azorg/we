// File: "handbook_test.go"

package tui

import (
	"bufio"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/textwidth"
)

func TestHandbookPagerSearchHighlightAndFooter(t *testing.T) {
	s := openTestHandbook(t, "redaction")
	s.colors = true
	p := s.handbookPager
	p.title = strings.Repeat("Раздел ", 15)
	p.content = "before **SuRRo**gate and `surrogate` here\n\nother text\n\nmore SURROGATE\n\nДо **МАСКА** и после."
	p.width = 0
	f, err := os.CreateTemp(t.TempDir(), "frame")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, nil, 80, 24)

	s.handleHandbookRawByte('/')
	s.renderRawAt(f, nil, 80, 24)
	if prompt := textwidth.StripANSI(s.lastFrame[23]); !strings.HasPrefix(prompt, "/_") {
		t.Errorf("search prompt not on its own row: %q", prompt)
	}
	for _, b := range []byte("surrogate") {
		s.handleHandbookRawByte(b)
	}
	s.handleHandbookKey("enter")
	if len(p.matches) != 2 {
		t.Fatalf("matched lines = %v, want two", p.matches)
	}
	s.renderRawAt(f, nil, 80, 24)

	status, keys := s.lastFrame[22], s.lastFrame[23]
	if plain := textwidth.StripANSI(status); !strings.Contains(plain, "handbook:") || !strings.Contains(plain, "surrogate (1/2)") {
		t.Errorf("status truncated by title: %q", status)
	}
	for _, key := range []string{"/", "n", "N", "g", "G", "q"} {
		if !strings.Contains(keys, "\x1b[1m"+key+"\x1b[0m") {
			t.Errorf("shortcut %q is not bold on its own: %q", key, keys)
		}
	}
	for _, line := range s.lastFrame {
		if textwidth.Width(line) > 80 {
			t.Errorf("line wider than 80 cells: %q", line)
		}
	}
	first, second := s.renderedAll[p.matches[0]], s.renderedAll[p.matches[1]]
	if !strings.Contains(first, "SuRRo") || !strings.Contains(first, "\x1b[7mgate\x1b[27m") ||
		!strings.Contains(first, "\x1b[7msurrogate\x1b[27m") || !strings.Contains(second, "\x1b[7mSURROGATE\x1b[27m") {
		t.Errorf("missing match-level highlight in %q or %q", first, second)
	}
	if strings.Contains(first, "\x1b[7mbefore") || strings.Contains(second, "\x1b[7mmore") ||
		textwidth.StripANSI(first) != textwidth.StripANSI(p.lines[p.matches[0]]) {
		t.Errorf("highlight changed text outside a match: %q or %q", first, second)
	}

	s.handleHandbookRawByte('/')
	p.input = "маска"
	s.handleHandbookKey("enter")
	s.renderRawAt(f, nil, 32, 24)
	if len(p.matches) != 1 || !strings.Contains(s.renderedAll[p.matches[0]], "\x1b[7mМАСКА\x1b[27m") {
		t.Errorf("Cyrillic match not highlighted: %q", s.renderedAll)
	}
	if keys := s.lastFrame[23]; !strings.Contains(textwidth.StripANSI(keys), "q") || textwidth.Width(keys) > 32 {
		t.Errorf("narrow footer loses exit shortcut or exceeds its width: %q", keys)
	}

	s.colors = false
	p.width = 0
	s.renderRawAt(f, nil, 80, 24)
	if strings.Contains(s.lastFrame[23], "\x1b") || strings.Contains(s.renderedAll[p.matches[0]], "\x1b") {
		t.Errorf("footer or match styled with colors disabled")
	}
}

// openTestHandbook opens a topic in the pager and renders one frame.
func openTestHandbook(t *testing.T, args ...string) *session {
	t.Helper()
	s := setupTestSession(t)
	s.rawMode = true
	s.colors = false
	s.viewCols = 80
	s.scroll = 7
	s.followPaused = true
	if out := s.handleHandbookCommand(args); out != "" {
		t.Fatalf("handleHandbookCommand(%v) = %q", args, out)
	}
	if s.handbookPager == nil {
		t.Fatalf("pager not opened for %v", args)
	}
	f, err := os.CreateTemp(t.TempDir(), "frame")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, nil, 80, 24)
	return s
}

func TestHandbookCommandRefsAndRegistry(t *testing.T) {
	refs := HandbookCommandRefs()
	found := false
	for _, r := range refs {
		if r.Name == "/handbook" {
			found = true
			if r.Category == "" || r.Short == "" || r.Usage == "" || r.Description == "" {
				t.Errorf("incomplete /handbook ref: %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("HandbookCommandRefs missing /handbook")
	}
	s := setupTestSession(t)
	if spec, ok := s.lookupCommand("/handbook"); !ok || spec.Name != "/handbook" {
		t.Fatalf("registry missing /handbook: %+v ok=%v", spec, ok)
	}
	if items := s.completeHandbookArg(nil, "over"); len(items) == 0 || items[0].Value != "overview" {
		t.Errorf("completeHandbookArg(over) = %+v", items)
	}
	if items := s.completeHandbookArg([]string{"overview"}, ""); items != nil {
		t.Errorf("completeHandbookArg second arg = %+v", items)
	}
	if items := s.completeHandbookArg(nil, "zzz-no-topic"); len(items) != 0 {
		t.Errorf("completeHandbookArg no match = %+v", items)
	}
}

func TestHandbookPagerNavigationAndSearch(t *testing.T) {
	s := openTestHandbook(t, "redaction")
	p := s.handbookPager
	if p.topic != "redaction" || p.title == "" || len(p.lines) == 0 {
		t.Fatalf("pager state = %+v", p)
	}
	if !strings.Contains(s.handbookStatusLine(120), "handbook:") || !strings.Contains(s.handbookKeyLine(120), "/ search") {
		t.Errorf("status = %q; shortcuts = %q", s.handbookStatusLine(120), s.handbookKeyLine(120))
	}
	if line := s.handbookStatusLine(20); len([]rune(line)) > 20 {
		t.Errorf("truncated status line = %q", line)
	}
	// Raw navigation: j/k, space/b, d/u, g/G.
	start := p.offset
	s.handleHandbookRawByte(' ')
	if p.offset <= start {
		t.Errorf("space did not scroll down: %d -> %d", start, p.offset)
	}
	s.handleHandbookRawByte('b')
	s.handleHandbookRawByte('d')
	s.handleHandbookRawByte('u')
	s.handleHandbookRawByte('j')
	s.handleHandbookRawByte('k')
	p.offset = len(p.lines)
	s.handleHandbookRawByte('G')
	if p.offset+p.visible < len(p.lines) && p.offset != len(p.lines)-p.visible {
		t.Errorf("G offset = %d visible=%d total=%d", p.offset, p.visible, len(p.lines))
	}
	s.handleHandbookRawByte('g')
	if p.offset != 0 {
		t.Errorf("g offset = %d, want 0", p.offset)
	}
	s.handleHandbookRawByte('f')
	// Search prompt: `/redaction` then Enter.
	s.handleHandbookRawByte('/')
	if !p.searching || p.input != "" {
		t.Fatalf("search prompt not open: %+v", p)
	}
	for _, b := range []byte("redaction") {
		s.handleHandbookRawByte(b)
	}
	if p.input != "redaction" {
		t.Fatalf("search input = %q", p.input)
	}
	s.handleHandbookRawByte(127) // backspace
	s.handleHandbookRawByte('n')
	if p.input != "redaction" {
		t.Fatalf("search input after edits = %q", p.input)
	}
	s.handleHandbookRawByte(13) // enter commits
	if p.searching || p.query != "redaction" {
		t.Fatalf("after commit: searching=%v query=%q", p.searching, p.query)
	}
	if len(p.matches) == 0 {
		t.Fatalf("expected matches for %q", p.query)
	}
	first := p.matches[p.matchIdx]
	s.handleHandbookRawByte('n')
	if p.matchIdx < 0 || p.matchIdx >= len(p.matches) {
		t.Errorf("n matchIdx = %d", p.matchIdx)
	}
	s.handleHandbookRawByte('N')
	if p.matchIdx < 0 || p.matchIdx >= len(p.matches) {
		t.Errorf("N matchIdx = %d", p.matchIdx)
	}
	_ = first
	// Reverse search prompt with ? and Esc cancel.
	s.handleHandbookRawByte('?')
	s.handleHandbookRawByte('x')
	s.handleHandbookKey("backspace")
	s.handleHandbookKey("escape")
	if p.searching || p.input != "" {
		t.Fatalf("reverse search not cancelled: %+v", p)
	}
	// Search with no matches keeps message.
	s.handleHandbookRawByte('/')
	for _, b := range []byte("zzzz-nomatch") {
		s.handleHandbookRawByte(b)
	}
	s.handleHandbookKey("enter")
	if len(p.matches) != 0 || p.message != "Pattern not found" {
		t.Fatalf("no-match search matches=%d msg=%q", len(p.matches), p.message)
	}
	if !strings.Contains(s.handbookStatusLine(160), "Pattern not found") {
		t.Errorf("status line missing no-match message: %q", s.handbookStatusLine(160))
	}
	s.handleHandbookRawByte('n')
	// Named navigation keys.
	s.handleHandbookKey("up")
	s.handleHandbookKey("down")
	s.handleHandbookKey("pageup")
	s.handleHandbookKey("pagedown")
	s.handleHandbookKey("home")
	if p.offset != 0 {
		t.Errorf("home offset = %d", p.offset)
	}
	s.handleHandbookKey("end")
	if p.offset == 0 && len(p.lines) > p.visible {
		t.Errorf("end offset = 0")
	}
	// Render while active covers pager build with matches.
	f, err := os.CreateTemp(t.TempDir(), "frame")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, nil, 80, 24)
	// UTF-8 search input.
	p.searching = true
	p.input = ""
	s.rawReader = bufio.NewReader(strings.NewReader(string([]byte{0xb0})))
	s.handleHandbookRawByte(0xd0)
	if !strings.Contains(p.input, "а") {
		t.Errorf("utf8 search input = %q", p.input)
	}
	s.handleHandbookRawByte(3) // ctrl+c cancels search entry
	if p.searching {
		t.Errorf("ctrl+c did not cancel search input")
	}
	// Close via q restores transcript scroll state.
	s.handleRawKey(context.Background(), 'q', 0, nil)
	if s.handbookPager != nil {
		t.Fatal("q did not close pager")
	}
	if s.scroll != 7 || !s.followPaused {
		t.Errorf("scroll not restored: scroll=%d followPaused=%v", s.scroll, s.followPaused)
	}
}

func TestHandbookPagerRegularModeMouseAndMatchCycle(t *testing.T) {
	// Regular mode must not enter the invisible modal pager.
	s := setupTestSession(t)
	s.rawMode = true
	s.regularMode = true
	out := s.handleHandbookCommand([]string{"overview"})
	if s.handbookPager != nil || !strings.Contains(out, "# ") {
		t.Fatalf("regular mode /handbook pager=%v out=%q", s.handbookPager != nil, out[:minInt(60, len(out))])
	}
	// Pager mouse wheel scrolls the pager, not the transcript.
	s = openTestHandbook(t, "redaction")
	p := s.handbookPager
	before := p.offset
	s.handleMouse(0x40, 10, 5, true, nil) // wheel up
	if p.offset >= before && before > 0 {
		t.Errorf("wheel up did not decrease pager offset: %d -> %d", before, p.offset)
	}
	pos := p.offset
	s.handleMouse(0x41, 10, 5, true, nil) // wheel down
	if p.offset <= pos {
		t.Errorf("wheel down did not increase pager offset: %d -> %d", pos, p.offset)
	}
	if s.scroll != 7 {
		t.Errorf("mouse wheel changed hidden transcript scroll: %d", s.scroll)
	}
	// Cycling matches with n/N visits every match without repeating the last.
	p.content = "alpha redaction beta\n\nredaction redaction\n\nend redaction"
	p.width = 0
	p.query = "redaction"
	p.jumpFirst = true
	s.ensureHandbookLines(78)
	if len(p.matches) < 2 {
		t.Fatalf("expected multiple matches, got %v", p.matches)
	}
	start := p.matchIdx
	s.handleHandbookRawByte('n')
	if p.matchIdx == start {
		t.Errorf("n repeated current match %d/%d", start, len(p.matches))
	}
	s.handleHandbookRawByte('N')
	if p.matchIdx != start {
		t.Errorf("N did not return to %d: got %d", start, p.matchIdx)
	}
}

func TestHandbookPagerOpenVariantsAndClose(t *testing.T) {
	// Topic list without arguments.
	s := openTestHandbook(t)
	if s.handbookPager.topic != "list" || !strings.Contains(s.handbookPager.content, "overview") {
		t.Errorf("list pager = %+v", s.handbookPager.topic)
	}
	// Search prefill and jump to first match.
	s = openTestHandbook(t, "search", "redaction")
	p := s.handbookPager
	if p.topic != "search" || p.query != "redaction" || len(p.matches) == 0 {
		t.Fatalf("search pager: %+v matches=%d", p, len(p.matches))
	}
	// Manual section.
	s = openTestHandbook(t, "manual", "Providers")
	if s.handbookPager.topic != "manual" || !strings.Contains(s.handbookPager.content, "Providers") {
		t.Errorf("manual pager content missing Providers")
	}
	// Man page.
	s = openTestHandbook(t, "man", "we")
	if s.handbookPager.topic != "man" || len(s.handbookPager.lines) == 0 {
		t.Errorf("man pager = %+v", s.handbookPager)
	}
	// Close via Esc key.
	s.handleHandbookKey("escape")
	if s.handbookPager != nil {
		t.Errorf("escape did not close pager")
	}
	// Reopen replaces state without losing saved scroll, then ctrl+c closes.
	s = openTestHandbook(t, "overview")
	s.handleHandbookKey("ctrl+c")
	if s.handbookPager != nil {
		t.Errorf("ctrl+c did not close pager")
	}
	// Errors in raw mode.
	base := setupTestSession(t)
	base.rawMode = true
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"full"}, "CLI"},
		{[]string{"export"}, "CLI"},
		{[]string{"search"}, "usage:"},
		{[]string{"man", "no-such-page"}, "unknown man page"},
		{[]string{"manual", "zzz-no-section"}, "section not found"},
		{[]string{"no-such-topic"}, "unknown topic"},
	} {
		base.handbookPager = nil
		if out := base.handleHandbookCommand(tc.args); !strings.Contains(out, tc.want) {
			t.Errorf("raw %v = %q, want %q", tc.args, out, tc.want)
		}
		if base.handbookPager != nil {
			t.Errorf("raw %v opened a pager on error", tc.args)
		}
	}
}

func TestHandbookLineModeText(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = false
	if out := s.handleCommand("/handbook"); !strings.Contains(out, "overview") {
		t.Errorf("line /handbook = %q", out)
	}
	if out := s.handleCommand("/handbook redaction"); !strings.Contains(out, "# ") || !strings.Contains(out, "redaction") {
		t.Errorf("line /handbook redaction = %q", out[:minInt(80, len(out))])
	}
	if out := s.handleHandbookCommand([]string{"search"}); !strings.Contains(out, "usage:") {
		t.Errorf("line search usage = %q", out)
	}
	if out := s.handleHandbookCommand([]string{"full"}); !strings.Contains(out, "CLI") {
		t.Errorf("line full = %q", out)
	}
	if out := s.handleHandbookCommand([]string{"man", "we"}); !strings.Contains(out, "we") {
		t.Errorf("line man = %q", out)
	}
	if out := s.handleHandbookCommand([]string{"man", "no-such-page"}); !strings.Contains(out, "error:") {
		t.Errorf("line man error = %q", out)
	}
	if out := s.handleHandbookCommand([]string{"manual", "Providers"}); !strings.Contains(out, "Providers") {
		t.Errorf("line manual section = %q", out)
	}
	if out := s.handleHandbookCommand([]string{"manual", "zzz-no-section"}); !strings.Contains(out, "section not found") {
		t.Errorf("line manual missing section = %q", out)
	}
	if out := s.handleHandbookCommand([]string{"no-such-topic"}); !strings.Contains(out, "unknown topic") {
		t.Errorf("line unknown topic = %q", out)
	}
}

// minInt returns the smaller of a and b.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// EOF: "handbook_test.go"
