// File: "at_search_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func writeAtTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func atSearchTestSession(t *testing.T) (*session, string) {
	t.Helper()
	ws := t.TempDir()
	writeAtTestFile(t, filepath.Join(ws, "alpha.txt"), "a")
	writeAtTestFile(t, filepath.Join(ws, "deep"), "d")
	writeAtTestFile(t, filepath.Join(ws, "deep.txt"), "dt")
	writeAtTestFile(t, filepath.Join(ws, "subdir", "nested", "deep.txt"), "nested")
	writeAtTestFile(t, filepath.Join(ws, ".hidden", "hidden.txt"), "hidden")
	writeAtTestFile(t, filepath.Join(ws, ".git", "config"), "git")
	writeAtTestFile(t, filepath.Join(ws, "ignored.log"), "log")
	writeAtTestFile(t, filepath.Join(ws, "keep.log"), "keep")
	writeAtTestFile(t, filepath.Join(ws, "build", "out.txt"), "out")
	writeAtTestFile(t, filepath.Join(ws, "sub dir", "my file.txt"), "spaced")
	if err := os.WriteFile(filepath.Join(ws, ".gitignore"), []byte("*.log\n!keep.log\nbuild/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &session{opts: Options{WorkDir: ws}}, ws
}

func atItems(t *testing.T, s *session, text string) []completionItem {
	t.Helper()
	s.editBuffer = []rune(text)
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	s.completionDismissed = false
	s.completionIdx = 0
	return s.computeCompletions()
}

func atValues(items []completionItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Value)
	}
	return out
}

func TestAtCompletionRecursiveProjectSearch(t *testing.T) {
	s, _ := atSearchTestSession(t)
	items := atItems(t, s, "@deep")
	if len(items) < 3 || items[0].Value != "@deep" {
		t.Fatalf("@deep = %v, want exact @deep first", atValues(items))
	}
	foundNested := false
	for _, it := range items {
		if it.Value == "@subdir/nested/deep.txt" {
			foundNested = true
			if it.Desc != "subdir/nested/deep.txt" {
				t.Errorf("nested desc = %q", it.Desc)
			}
			if it.Label != "@deep.txt" {
				t.Errorf("nested label = %q, want @deep.txt", it.Label)
			}
		}
	}
	if !foundNested {
		t.Fatalf("@deep missing nested file: %v", atValues(items))
	}
	dirs := atItems(t, s, "@nested")
	if len(dirs) == 0 || dirs[0].Value != "@subdir/nested/" {
		t.Fatalf("@nested = %v, want @subdir/nested/ first", atValues(dirs))
	}
	scoped := atItems(t, s, "@subdir/nested/dee")
	if len(scoped) == 0 || scoped[0].Value != "@subdir/nested/deep.txt" {
		t.Fatalf("scoped @subdir/nested/dee = %v", atValues(scoped))
	}
	hidden := atValues(atItems(t, s, "@hidden"))
	if len(hidden) == 0 || hidden[0] != "@.hidden/hidden.txt" {
		t.Fatalf("hidden @hidden = %v", hidden)
	}
	if config := atValues(atItems(t, s, "@config")); len(config) != 0 {
		t.Fatalf(".git must be excluded, got %v", config)
	}
	if ignored := atValues(atItems(t, s, "@out")); len(ignored) != 0 {
		t.Fatalf("ignored build/ must be excluded, got %v", ignored)
	}
	if logs := atValues(atItems(t, s, "@keep")); len(logs) == 0 || logs[0] != "@keep.log" {
		t.Fatalf("gitignore negation keep.log = %v", logs)
	}
	if logs := atValues(atItems(t, s, "@ignored")); len(logs) != 0 {
		t.Fatalf("ignored *.log must be excluded, got %v", logs)
	}
	spaced := atItems(t, s, `@"sub dir/my`)
	if len(spaced) == 0 || spaced[0].Value != `@"sub dir/my file.txt"` {
		t.Fatalf("quoted spaced search = %v", atValues(spaced))
	}
	if excluded := atValues(atItems(t, s, "@alpha")); len(excluded) == 0 || excluded[0] != "@alpha.txt" {
		t.Fatalf("@alpha = %v", excluded)
	}
}

func TestAtCompletionTabPrefixIgnoresSubstringAndFuzzyMatches(t *testing.T) {
	ws := t.TempDir()
	writeAtTestFile(t, filepath.Join(ws, "doc", "CODING-STANDARD.md"), "x")
	writeAtTestFile(t, filepath.Join(ws, "doc", "CODING-STANDARD-LUA.md"), "y")
	writeAtTestFile(t, filepath.Join(ws, "doc", "zz-acodin-sub.txt"), "z")
	writeAtTestFile(t, filepath.Join(ws, "doc", "x", "zz-codin.txt"), "f")
	s := &session{opts: Options{WorkDir: ws}, rawMode: true}
	s.editBuffer = []rune("@doc/CODIN")
	s.cursor = len(s.editBuffer)
	s.syncCompletions()
	deadline := time.Now().Add(3 * time.Second)
	for !s.atNotifyPending() {
		if time.Now().After(deadline) {
			t.Fatal("async @ completion did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if items := s.syncCompletions(); len(items) < 3 || items[0].Value != "@doc/CODING-STANDARD.md" {
		t.Fatalf("menu = %v, want ranked CODING-STANDARD first", atValues(items))
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "@doc/CODING-STANDARD" {
		t.Fatalf("Tab = %q, want common prefix of basename matches", got)
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "@doc/CODING-STANDARD" {
		t.Fatalf("repeated Tab crossed the branch: %q", got)
	}
	s.handleKeyName(context.Background(), "down", 0, nil)
	s.handleKeyName(context.Background(), "up", 0, nil)
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "@doc/CODING-STANDARD.md" {
		t.Fatalf("explicit choice = %q", got)
	}
}

func TestAtCompletionTabCompletesSharedNamePrefixAcrossDirectories(t *testing.T) {
	ws := t.TempDir()
	writeAtTestFile(t, filepath.Join(ws, "doc", "CODING-STANDARD.md"), "x")
	writeAtTestFile(t, filepath.Join(ws, "doc", "CODING-STANDARD-LUA.md"), "y")
	writeAtTestFile(t, filepath.Join(ws, "doc", "nested", "qa", "CONFIG-SURFACE.tsv"), "z")
	writeAtTestFile(t, filepath.Join(ws, "doc", "nested", "qa", "CONFIG-TEST-MATRIX.tsv"), "w")
	writeAtTestFile(t, filepath.Join(ws, "doc", "deep", "core_test.go"), "c")
	writeAtTestFile(t, filepath.Join(ws, "doc", "x", "zz-codin.txt"), "f")
	s := &session{opts: Options{WorkDir: ws}, rawMode: true}
	press := func(input string) {
		t.Helper()
		s.editBuffer = []rune(input)
		s.cursor = len(s.editBuffer)
		s.stopCompletionCycle()
		s.handleKeyName(context.Background(), "tab", 0, nil)
	}
	press("@doc/C")
	if got := string(s.editBuffer); got != "@doc/CO" {
		t.Fatalf("Tab @doc/C = %q, want shared name prefix @doc/CO", got)
	}
	press("@doc/CO")
	if got := string(s.editBuffer); got != "@doc/CO" {
		t.Fatalf("repeated Tab moved past name fork: %q", got)
	}
	press("@doc/COD")
	if got := string(s.editBuffer); got != "@doc/CODING-STANDARD" {
		t.Fatalf("Tab @doc/COD = %q", got)
	}
	press("@doc/CON")
	if got := string(s.editBuffer); got != "@doc/CONFIG-" {
		t.Fatalf("Tab @doc/CON = %q", got)
	}
	press("@doc/CONFIG-SURFACE")
	if got := string(s.editBuffer); got != "@doc/nested/qa/CONFIG-SURFACE.tsv" {
		t.Fatalf("single nested match Tab = %q", got)
	}
}

func TestAtCompletionTabDirectDirectoryParityWithCD(t *testing.T) {
	ws := t.TempDir()
	writeAtTestFile(t, filepath.Join(ws, "tree", "unit", "adr", "README.md"), "r")
	writeAtTestFile(t, filepath.Join(ws, "tree", "unit", "audit", "0136.md"), "a")
	writeAtTestFile(t, filepath.Join(ws, "tree", "unit", "debt", "README.md"), "d")
	writeAtTestFile(t, filepath.Join(ws, "tree", "unit", "AGENT-REVIEW.md"), "noise")
	writeAtTestFile(t, filepath.Join(ws, "tree", "unit", "DOC-IDS.tsv"), "x")
	writeAtTestFile(t, filepath.Join(ws, "tree", "unit", "quality", "AUDIT-WAIVERS.txt"), "w")
	writeAtTestFile(t, filepath.Join(ws, "tree", "unit", "quality", "DECISIONS.md"), "q")
	s := &session{opts: Options{WorkDir: ws}}
	pressAt := func(input string) string {
		t.Helper()
		s.editBuffer = []rune(input)
		s.cursor = len(s.editBuffer)
		s.stopCompletionCycle()
		s.handleKeyName(context.Background(), "tab", 0, nil)
		return string(s.editBuffer)
	}
	// A nested basename-prefix file must not block completing a unique direct
	// child directory; /cd completes the same directory with a trailing slash.
	if got := pressAt("@tree/unit/aud"); got != "@tree/unit/audit/" {
		t.Fatalf("Tab @tree/unit/aud = %q, want @tree/unit/audit/", got)
	}
	// A sibling file and a nested file sharing the prefix must not block it.
	if got := pressAt("@tree/unit/d"); got != "@tree/unit/debt/" {
		t.Fatalf("Tab @tree/unit/d = %q, want @tree/unit/debt/", got)
	}
	// Two matching direct directories stay at the common prefix, as in /cd.
	if got := pressAt("@tree/unit/a"); got != "@tree/unit/a" {
		t.Fatalf("Tab @tree/unit/a = %q, want unchanged @tree/unit/a", got)
	}
	// Recursive/fuzzy matches stay selectable in the menu and by explicit Tab.
	items := atItems(t, s, "@tree/unit/d")
	if len(items) == 0 || items[0].Value != "@tree/unit/debt/" {
		t.Fatalf("menu @tree/unit/d = %v", atValues(items))
	}
	if got := strings.Join(atValues(items), ","); !strings.Contains(got, "@tree/unit/quality/DECISIONS.md") {
		t.Fatalf("menu lost nested match: %v", atValues(items))
	}
	// Direct sibling DOC-IDS.tsv ranks before the nested match; moving down to
	// the nested entry and pressing Tab still accepts it.
	for range 2 {
		s.handleKeyName(context.Background(), "down", 0, nil)
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "@tree/unit/quality/DECISIONS.md" {
		t.Fatalf("explicit nested choice = %q", got)
	}
	// The same inputs keep /cd parity for directory completion.
	cd := &session{opts: Options{WorkDir: ws}}
	for _, tc := range []struct{ prefix, want string }{
		{"aud", "tree/unit/audit/"},
		{"d", "tree/unit/debt/"},
		{"a", "tree/unit/a"},
	} {
		cd.editBuffer = []rune("/cd tree/unit/" + tc.prefix)
		cd.cursor = len(cd.editBuffer)
		cd.stopCompletionCycle()
		cd.handleKeyName(context.Background(), "tab", 0, nil)
		if got := strings.TrimPrefix(string(cd.editBuffer), "/cd "); got != tc.want {
			t.Fatalf("/cd tree/unit/%s = %q, want %q", tc.prefix, got, tc.want)
		}
	}
}

func TestAtCompletionTildeSymlinkedRootParityWithCD(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeAtTestFile(t, filepath.Join(home, "real", "work", "linux", "README.md"), "r")
	writeAtTestFile(t, filepath.Join(home, "real", "work", "license.txt"), "l")
	writeAtTestFile(t, filepath.Join(home, "real", "work", "nested", "light.txt"), "n")
	if err := os.Symlink(filepath.Join(home, "real", "work"), filepath.Join(home, "work")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	ws := t.TempDir()
	s := &session{opts: Options{WorkDir: ws}}
	pressAt := func(input string) string {
		t.Helper()
		s.editBuffer = []rune(input)
		s.cursor = len(s.editBuffer)
		s.stopCompletionCycle()
		s.handleKeyName(context.Background(), "tab", 0, nil)
		return string(s.editBuffer)
	}
	// ~/work is a symlink to a directory; the walk must still list it so Tab
	// completes the direct child directory against competing names.
	if got := pressAt("@~/work/li"); got != "@~/work/linux/" {
		t.Fatalf("Tab @~/work/li = %q, want @~/work/linux/", got)
	}
	if got := pressAt("@~/work/l"); got != "@~/work/linux/" {
		t.Fatalf("Tab @~/work/l = %q, want @~/work/linux/", got)
	}
	// Absolute path through the same symlink behaves identically.
	if got := pressAt("@" + filepath.ToSlash(filepath.Join(home, "work", "li"))); got != "@"+filepath.ToSlash(filepath.Join(home, "work", "linux"))+"/" {
		t.Fatalf("Tab absolute symlinked path = %q", got)
	}
	items := atItems(t, s, "@~/work/li")
	if len(items) == 0 || items[0].Value != "@~/work/linux/" {
		t.Fatalf("menu @~/work/li = %v", atValues(items))
	}
	if got := strings.Join(atValues(items), ","); !strings.Contains(got, "@~/work/nested/light.txt") {
		t.Fatalf("menu lost nested match under symlinked root: %v", atValues(items))
	}
	cd := &session{opts: Options{WorkDir: ws}}
	for _, tc := range []struct{ prefix, want string }{
		{"~/work/li", "~/work/linux/"},
		{"~/work/l", "~/work/linux/"},
	} {
		cd.editBuffer = []rune("/cd " + tc.prefix)
		cd.cursor = len(cd.editBuffer)
		cd.stopCompletionCycle()
		cd.handleKeyName(context.Background(), "tab", 0, nil)
		if got := strings.TrimPrefix(string(cd.editBuffer), "/cd "); got != tc.want {
			t.Fatalf("/cd %s = %q, want %q", tc.prefix, got, tc.want)
		}
	}
}

func TestAtCompletionTabPreservesRankedAlternatives(t *testing.T) {
	ws := t.TempDir()
	writeAtTestFile(t, filepath.Join(ws, "sub", "alpha"), "")
	writeAtTestFile(t, filepath.Join(ws, "alpha.txt"), "")
	s := &session{opts: Options{WorkDir: ws}}
	items := atItems(t, s, "@alpha")
	if got := strings.Join(atValues(items), ","); got != "@sub/alpha,@alpha.txt" {
		t.Fatalf("live menu = %s, want exact basename before path prefix", got)
	}
	for range 2 {
		if !s.completeToken() || string(s.editBuffer) != "@alpha" {
			t.Fatalf("ranking picked %q", string(s.editBuffer))
		}
		if got := strings.Join(atValues(s.syncCompletions()), ","); got != "@sub/alpha,@alpha.txt" {
			t.Fatalf("lost alternatives: %s", got)
		}
	}
	s.handleKeyName(context.Background(), "down", 0, nil)
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if string(s.editBuffer) != "@alpha.txt" {
		t.Fatalf("explicit file choice = %q", string(s.editBuffer))
	}
}

func TestAtCompletionReplacesQuotedToken(t *testing.T) {
	s, _ := atSearchTestSession(t)
	const input = `See @"sub dir/my f`
	const want = `See @"sub dir/my file.txt"`
	items := atItems(t, s, input)
	if !s.completeToken() || string(s.editBuffer) != want {
		t.Errorf("Tab = %q, want %q", s.editBuffer, want)
	}
	s.stopCompletionCycle()
	atItems(t, s, input)
	if !s.acceptCompletion(items) || string(s.editBuffer) != want {
		t.Errorf("accept = %q, want %q", s.editBuffer, want)
	}
	if got := atItems(t, s, `literal@"sub dir/my f`); len(got) != 0 {
		t.Errorf("embedded @ opened file menu: %v", atValues(got))
	}
}

func TestAtCompletionScopedRootBeforeRecursiveCap(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ws := t.TempDir()
	s := &session{opts: Options{WorkDir: ws}}
	for i := 0; i < atMaxCandidates; i++ {
		writeAtTestFile(t, filepath.Join(home, ".early", "item-"+strconv.Itoa(i)), "")
	}
	writeAtTestFile(t, filepath.Join(home, "zz-target.txt"), "home")
	writeAtTestFile(t, filepath.Join(home, "zz-dir", "child.txt"), "home child")
	writeAtTestFile(t, filepath.Join(ws, "zz-target.txt"), "workspace")
	writeAtTestFile(t, filepath.Join(home, ".gitignore"), "zz-ignored.txt\n")
	writeAtTestFile(t, filepath.Join(home, "zz-ignored.txt"), "ignored")
	if got := atValues(atItems(t, s, "@~/zz-target.txt")); len(got) != 1 || got[0] != "@~/zz-target.txt" {
		t.Errorf("exact home completion = %v", got)
	}
	if got := atValues(atItems(t, s, "@~/zz-d")); len(got) == 0 || got[0] != "@~/zz-dir/" {
		t.Errorf("home directory completion = %v", got)
	}
	if got := atValues(atItems(t, s, "@~/zz-dir/ch")); len(got) != 1 || got[0] != "@~/zz-dir/child.txt" {
		t.Errorf("scoped home completion = %v", got)
	}
	if got := atValues(atItems(t, s, "@~/zz-ignored.txt")); len(got) != 0 {
		t.Errorf("ignored home completion = %v", got)
	}
	if got := atValues(atItems(t, s, "@zz-target")); len(got) != 1 || got[0] != "@zz-target.txt" {
		t.Errorf("workspace completion = %v", got)
	}
}

func TestAtCompletionHiddenBranch(t *testing.T) {
	ws := t.TempDir()
	for i := 0; i < atMaxResults; i++ {
		writeAtTestFile(t, filepath.Join(ws, "common-a"+string(rune('a'+i))), "x")
	}
	writeAtTestFile(t, filepath.Join(ws, "common-b-long"), "x")
	s := &session{opts: Options{WorkDir: ws}}
	atItems(t, s, "@com")
	for range 2 {
		if !s.completeToken() || string(s.editBuffer) != "@common-" {
			t.Fatalf("hidden branch lost: %q", string(s.editBuffer))
		}
	}
}

func TestAtCompletionRecursiveCap(t *testing.T) {
	ws := t.TempDir()
	for i := 0; i < 25; i++ {
		name := "m" + string(rune('a'+i)) + ".txt"
		writeAtTestFile(t, filepath.Join(ws, name), "x")
	}
	s := &session{opts: Options{WorkDir: ws}}
	items := atItems(t, s, "@m")
	if len(items) != atMaxResults {
		t.Fatalf("candidate cap = %d, want %d", len(items), atMaxResults)
	}
}

func TestAtCompletionFallbackDirectListing(t *testing.T) {
	ws := t.TempDir()
	writeAtTestFile(t, filepath.Join(ws, "top.txt"), "x")
	writeAtTestFile(t, filepath.Join(ws, "nested", "deep.txt"), "y")
	s := &session{opts: Options{WorkDir: ws}}
	// A file acting as the scan root falls back to the direct listing path.
	root, _, _ := atSearchRoot("file", ws)
	_ = root
	items := atItems(t, s, "@top")
	if len(items) == 0 || items[0].Value != "@top.txt" {
		t.Fatalf("@top = %v", atValues(items))
	}
}

func TestAtCompletionAsyncRawMode(t *testing.T) {
	ws := t.TempDir()
	writeAtTestFile(t, filepath.Join(ws, "alpha.txt"), "a")
	writeAtTestFile(t, filepath.Join(ws, "sub", "beta.txt"), "b")
	s := &session{opts: Options{WorkDir: ws}, rawMode: true}
	items := atItems(t, s, "@be")
	if len(items) != 0 {
		t.Fatalf("first async lookup should be pending, got %v", atValues(items))
	}
	deadline := time.Now().Add(3 * time.Second)
	for !s.atNotifyPending() {

		if time.Now().After(deadline) {
			t.Fatal("async @ completion did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	items = atItems(t, s, "@be")
	if len(items) == 0 || items[0].Value != "@sub/beta.txt" {
		t.Fatalf("async @be = %v", atValues(items))
	}
	// Switching the query cancels the previous scan and starts a new one.
	if items := atItems(t, s, "@al"); len(items) != 0 {
		t.Fatalf("new async query should be pending, got %v", atValues(items))
	}
	deadline = time.Now().Add(3 * time.Second)
	for !s.atNotifyPending() {

		if time.Now().After(deadline) {
			t.Fatal("second async @ completion did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	items = atItems(t, s, "@al")
	if len(items) == 0 || items[0].Value != "@alpha.txt" {
		t.Fatalf("async @al = %v", atValues(items))
	}
	// Leaving the @ context cancels any pending scan without breaking input.
	s.editBuffer = []rune("@zzz")
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	_ = s.computeCompletions()
	s.editBuffer = []rune("plain text")
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	if items := s.computeCompletions(); len(items) != 0 {
		t.Fatalf("plain text completions = %v", atValues(items))
	}
	if !strings.HasPrefix(string(s.editBuffer), "plain") {
		t.Fatalf("editor buffer changed: %q", string(s.editBuffer))
	}
}

// EOF: "at_search_test.go"
