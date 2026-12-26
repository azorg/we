// File: "cd_command_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/perm"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/redact"
)

func cdTestSession(t *testing.T) (*session, string, string) {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	home := t.TempDir()
	t.Setenv("HOME", home)
	ws := t.TempDir()
	for _, dir := range []string{
		filepath.Join(ws, "subdir", "nested"),
		filepath.Join(ws, "space dir"),
		filepath.Join(ws, ".hiddendir"),
		filepath.Join(home, "proj", "sub"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{filepath.Join(ws, "file.txt"), filepath.Join(home, "proj", "notes.txt")} {
		if err := os.WriteFile(file, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Symlink(filepath.Join(ws, "subdir"), filepath.Join(ws, "linkdir"))
	cfg := config.Default()
	th, _ := LookupTheme("dark")
	store := sessionpkg.NewFileStore(filepath.Join(agentDir, "sessions"))
	s := &session{
		opts:      Options{WorkDir: ws, Config: cfg},
		cfg:       cfg,
		store:     store,
		sess:      &sessionpkg.Session{Header: sessionpkg.Header{ID: "cd-session", Cwd: ws, Model: "p/m"}},
		mode:      core.PermissionChat,
		modelRef:  "p/m",
		themeName: "dark",
		theme:     th,
		redaction: redact.NewDefault(),
	}
	return s, ws, home
}

func canonicalTestPath(t *testing.T, path string) string {
	t.Helper()
	canonical, err := perm.CanonicalWorkspace(path)
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}

func TestCDCommandSwitchesWorkspace(t *testing.T) {
	s, ws, home := cdTestSession(t)
	ws = canonicalTestPath(t, ws)
	home = canonicalTestPath(t, home)

	out := s.handleCommand("/cd subdir")
	if want := "cwd: " + filepath.Join(ws, "subdir"); out != want {
		t.Fatalf("/cd subdir = %q, want %q", out, want)
	}
	if got := s.handleCommand("/pwd"); got != filepath.Join(ws, "subdir") {
		t.Fatalf("/pwd after /cd = %q", got)
	}
	if s.sess.Header.Cwd != filepath.Join(ws, "subdir") {
		t.Fatalf("session cwd = %q", s.sess.Header.Cwd)
	}
	saved, err := s.store.Load(context.Background(), "cd-session")
	if err != nil {
		t.Fatalf("load saved session: %v", err)
	}
	if saved.Header.Cwd != filepath.Join(ws, "subdir") {
		t.Fatalf("saved session cwd = %q", saved.Header.Cwd)
	}

	if out := s.handleCommand("/cd .."); out != "cwd: "+ws {
		t.Fatalf("/cd .. = %q, want %q", out, "cwd: "+ws)
	}
	if out := s.handleCommand("/cd \"space dir\""); out != "cwd: "+filepath.Join(ws, "space dir") {
		t.Fatalf("quoted /cd = %q", out)
	}
	if out := s.handleCommand("/cd ~/proj"); out != "cwd: "+filepath.Join(home, "proj") {
		t.Fatalf("/cd ~/proj = %q", out)
	}
	if out := s.handleCommand("/cd ~"); out != "cwd: "+home {
		t.Fatalf("/cd ~ = %q", out)
	}
	if out := s.handleCommand("/cd"); out != "cwd: "+home {
		t.Fatalf("/cd bare = %q", out)
	}
}

func TestCDCommandLogicalFooterAndNavigation(t *testing.T) {
	s, ws, home := cdTestSession(t)
	physical := canonicalTestPath(t, filepath.Join(ws, "subdir"))
	alias := filepath.Join(home, "proj", "alias dir")
	second := filepath.Join(home, "other")
	for _, link := range []string{alias, second} {
		if err := os.Symlink(physical, link); err != nil {
			t.Skipf("directory symlinks unavailable: %v", err)
		}
	}
	var switches []string
	s.opts.ChangeWorkDir = func(dir string, _ bool) error {
		switches = append(switches, dir)
		return nil
	}
	check := func(command, display, workDir string) {
		t.Helper()
		if got := s.handleCommand(command); got != "cwd: "+workDir {
			t.Fatalf("%s = %q, want canonical cwd %q", command, got, workDir)
		}
		for _, line := range []string{s.fullFooterLines(120)[0], s.compactFooterLine(120, 24)} {
			if !strings.HasPrefix(line, display+" ") {
				t.Errorf("%s footer = %q, want prefix %q", command, line, display)
			}
		}
		if got := s.handleCommand("/pwd"); got != workDir || s.sess.Header.Cwd != workDir {
			t.Errorf("%s /pwd = %q, saved cwd = %q, want %q", command, got, s.sess.Header.Cwd, workDir)
		}
	}
	aliasLabel := "~/" + filepath.ToSlash(filepath.Join("proj", "alias dir"))
	secondLabel := "~/" + filepath.Base(second)
	check(`/cd "`+aliasLabel+`/"`, aliasLabel, physical)
	if got := s.completeDirArg("../s"); len(got) != 1 || got[0].Value != "../sub/" {
		t.Errorf("completion from logical parent = %+v", got)
	}
	check("/cd ./nested", aliasLabel+"/nested", filepath.Join(physical, "nested"))
	check("/cd ..", aliasLabel, physical)
	check("/cd "+secondLabel, secondLabel, physical)
	check("/cd .", secondLabel, physical)
	if len(switches) != 3 || switches[2] != physical {
		t.Fatalf("alias-only switch reloaded workspace or callback used wrong paths: %v", switches)
	}
	if got := s.handleCommand("/cd missing"); !strings.HasPrefix(got, "error: cd:") {
		t.Fatalf("missing directory = %q", got)
	}
	if got := s.fullFooterLines(120)[0]; !strings.HasPrefix(got, secondLabel+" ") {
		t.Errorf("failed /cd changed footer: %q", got)
	}
	s.opts.ChangeWorkDir = func(string, bool) error { return os.ErrPermission }
	if got := s.handleCommand("/cd .."); !strings.HasPrefix(got, "error: cd:") {
		t.Fatalf("callback failure = %q", got)
	}
	if got := s.fullFooterLines(120)[0]; !strings.HasPrefix(got, secondLabel+" ") {
		t.Errorf("callback failure changed footer: %q", got)
	}
	s.opts.ChangeWorkDir = nil
	check("/cd ..", "~", canonicalTestPath(t, home))
	check(`/cd "`+alias+`"`, "~/proj/alias dir", physical)
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ws, alias); err != nil {
		t.Fatal(err)
	}
	check("/cd nested", displayHomePath(filepath.Join(physical, "nested")), filepath.Join(physical, "nested"))
	check("/cd "+secondLabel, secondLabel, physical)
	otherSession := &sessionpkg.Session{Header: sessionpkg.Header{ID: "other-session", Cwd: canonicalTestPath(t, ws)}}
	if err := s.store.Save(context.Background(), otherSession); err != nil {
		t.Fatal(err)
	}
	if out := s.loadSessionRef("other-session"); !strings.HasPrefix(out, "resumed session:") {
		t.Fatalf("resume = %q", out)
	}
	if got, want := s.footerWorkDir(), displayHomePath(canonicalTestPath(t, ws)); got != want {
		t.Errorf("footer after resume = %q, want %q", got, want)
	}
}

func TestCDCommandErrorsKeepState(t *testing.T) {
	s, ws, _ := cdTestSession(t)
	ws = canonicalTestPath(t, ws)
	cases := []struct {
		line string
		want string
	}{
		{"/cd missing-path", "error: cd: missing-path: no such file or directory"},
		{"/cd file.txt", "error: cd: file.txt: not a directory"},
		{"/cd one two", "error: cd: too many arguments (usage: /cd [path])"},
		{"/cd ~user", "error: cd: "},
	}
	for _, tc := range cases {
		out := s.handleCommand(tc.line)
		if !strings.HasPrefix(out, tc.want) {
			t.Errorf("%s = %q, want prefix %q", tc.line, out, tc.want)
		}
		if s.opts.WorkDir != ws {
			t.Errorf("%s changed working directory to %q", tc.line, s.opts.WorkDir)
		}
	}
	s.busy = true
	if out := s.handleCommand("/cd subdir"); !strings.HasPrefix(out, "error: cd: session is busy") {
		t.Fatalf("/cd while busy = %q", out)
	}
	if s.opts.WorkDir != ws {
		t.Fatalf("/cd while busy changed dir to %q", s.opts.WorkDir)
	}
}

func TestCDCommandCallbackAndTrustPrompt(t *testing.T) {
	s, ws, _ := cdTestSession(t)
	ws = canonicalTestPath(t, ws)
	type call struct {
		dir     string
		trusted bool
	}
	var calls []call
	s.opts.ChangeWorkDir = func(dir string, trusted bool) error {
		calls = append(calls, call{dir, trusted})
		return nil
	}
	if out := s.handleCommand("/cd subdir"); out != "cwd: "+filepath.Join(ws, "subdir") {
		t.Fatalf("/cd subdir = %q", out)
	}
	if len(calls) != 1 || calls[0].dir != filepath.Join(ws, "subdir") || calls[0].trusted {
		t.Fatalf("ChangeWorkDir calls = %+v", calls)
	}
	// A callback error aborts the switch before TUI state changes.
	oldWorkDir := s.opts.WorkDir
	s.opts.ChangeWorkDir = func(string, bool) error { return os.ErrPermission }
	if out := s.handleCommand("/cd .."); !strings.HasPrefix(out, "error: cd:") {
		t.Fatalf("/cd callback error = %q", out)
	}
	if s.opts.WorkDir != oldWorkDir {
		t.Fatalf("callback error changed dir to %q, want %q", s.opts.WorkDir, oldWorkDir)
	}

	// Switching to an untrusted project with resources asks the trust prompt;
	// answering yes propagates the trusted decision to the host runtime.
	proj := filepath.Join(ws, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "AGENTS.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls = nil
	s.opts.ChangeWorkDir = func(dir string, trusted bool) error {
		calls = append(calls, call{dir, trusted})
		return nil
	}
	if out := s.handleCommand("/cd ../proj"); out != "cwd: "+proj {
		t.Fatalf("/cd ../proj = %q", out)
	}
	if !s.trustPrompt {
		t.Fatal("trust prompt not requested for untrusted project with resources")
	}
	if len(calls) != 1 || calls[0].trusted {
		t.Fatalf("calls after /cd ../proj = %+v", calls)
	}
	s.answerTrust("y")
	if len(calls) != 2 || calls[1].dir != proj || !calls[1].trusted {
		t.Fatalf("calls after trust yes = %+v", calls)
	}
	if s.trustPrompt || s.opts.ProjectTrusted == nil || !*s.opts.ProjectTrusted {
		t.Fatalf("trust state after yes: prompt=%v override=%v", s.trustPrompt, s.opts.ProjectTrusted)
	}
}

func TestCDCommandCompletionDirectoriesAndTilde(t *testing.T) {
	s, ws, home := cdTestSession(t)
	ws = canonicalTestPath(t, ws)
	home = canonicalTestPath(t, home)
	set := func(text string) []completionItem {
		s.editBuffer = []rune(text)
		s.cursor = len(s.editBuffer)
		s.completionKey = ""
		s.completionDismissed = false
		s.completionIdx = 0
		return s.computeCompletions()
	}
	values := func(items []completionItem) map[string]bool {
		out := map[string]bool{}
		for _, it := range items {
			out[it.Value] = true
		}
		return out
	}
	items := set("/cd ")
	vals := values(items)
	for _, want := range []string{"subdir/", "space dir/", "linkdir/"} {
		if !vals[want] {
			t.Errorf("/cd completion missing %q: %+v", want, items)
		}
	}
	for _, bad := range []string{"file.txt", ".hiddendir/"} {
		if vals[bad] {
			t.Errorf("/cd completion unexpectedly offered %q: %+v", bad, items)
		}
	}
	if vals2 := values(set("/cd su")); !vals2["subdir/"] || len(vals2) != 1 {
		t.Errorf("/cd su completion = %+v", vals2)
	}
	if vals2 := values(set("/cd li")); !vals2["linkdir/"] || len(vals2) != 1 {
		t.Errorf("/cd li completion = %+v", vals2)
	}
	if vals2 := values(set("/cd .h")); !vals2[".hiddendir/"] || len(vals2) != 1 {
		t.Errorf("/cd .h completion = %+v", vals2)
	}
	if vals2 := values(set("/cd ~")); !vals2["~/"] || len(vals2) != 1 {
		t.Errorf("/cd ~ completion = %+v", vals2)
	}
	if vals2 := values(set("/cd ~/pro")); !vals2["~/proj/"] || len(vals2) != 1 {
		t.Errorf("/cd ~/pro completion = %+v", vals2)
	}
	if vals2 := values(set("/cd ~/proj/s")); !vals2["~/proj/sub/"] || len(vals2) != 1 {
		t.Errorf("/cd ~/proj/s completion = %+v", vals2)
	}
	absSub := filepath.Join(ws, "subdir")
	absPrefix := absSub[:len(absSub)-len("subdir")]
	if vals2 := values(set("/cd " + absPrefix + "su")); !vals2[filepath.ToSlash(absSub)+"/"] {
		t.Errorf("/cd absolute completion = %+v, want %s/", vals2, filepath.ToSlash(absSub))
	}
	if items := set("/cd subdir "); len(items) != 0 {
		t.Errorf("/cd second argument completion = %+v", items)
	}
	if home == "" {
		t.Fatal("empty home")
	}
}

// EOF: "cd_command_test.go"
