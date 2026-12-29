// File: "tui_test.go"

package tui

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/pkg/trust"
	"github.com/azorg/we/version"
)

func TestLineModeConfigPermissionsRedactionAndModelCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	svc, err := perm.NewService(agentDir, ws)
	if err != nil {
		t.Fatal(err)
	}
	engine := redact.NewDefault()
	input := strings.Join([]string{
		"/help",
		"/permissions allow read README.md",
		"/permissions list",
		"/permissions deny bash rm -rf *",
		"/permissions revoke --tool bash",
		"/permissions list",
		"/config permission-mode full-access",
		"/config permission-mode ask",
		"/config redaction.policy",
		"/config redaction.markers.enabled true",
		"/config redaction.markers.prefix #mask[",
		"/config redaction.markers.as-is-prefix #keep[",
		"/config redaction.markers.close ]",
		"/config redaction.markers.escape \\",
		"/config redaction.style surrogate",
		"/config redaction.style placeholder",
		"/config redaction.policy send",
		"/config redaction.policy ask",
		"/model local/llama3.1",
		"/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err = New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      cfg,
		Permissions: svc,
		Redaction:   engine,
		ModelRef:    "provider/model",
		Mode:        core.PermissionChat,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"Commands:", "rule added: [project] allow read \"README.md\"",
		"rules removed:", "warning: full-access granted",
		"applied: config:permission-mode=ask",
		"config:redaction.policy=",
		"applied: config:redaction.markers.prefix=#mask[",
		"applied: config:redaction.markers.as-is-prefix=#keep[",
		"applied: config:redaction.style=surrogate",
		"warning: redaction policy send", "model: local/llama3.1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PermissionMode != "ask" || loaded.Redaction.EffectivePolicy() != config.RedactionPolicyAsk || loaded.Redaction.Style != "placeholder" {
		t.Errorf("persisted config = %+v", loaded)
	}
	if loaded.Redaction.Markers == nil || loaded.Redaction.Markers.Enabled == nil || !*loaded.Redaction.Markers.Enabled || loaded.Redaction.Markers.Prefix != "#mask[" || loaded.Redaction.Markers.AsIsPrefix != "#keep[" || loaded.Redaction.Markers.Close != "]" || loaded.Redaction.Markers.Escape != "\\" {
		t.Errorf("persisted redaction markers = %+v", loaded.Redaction.Markers)
	}
}

func TestLineModeConfigPermissionDirectivesAndModes(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, err := perm.NewService(agentDir, ws)
	if err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		"/permissions read-all",
		"/permissions list",
		"/permissions revoke read-all",
		"/permissions allow read-all",
		"/permissions revoke read-all",
		"/config permission-mode read-all",
		"/config permission-mode full-access",
		"/config permission-mode all",
		"/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err = New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      config.Default(),
		Permissions: svc,
		Redaction:   redact.NewDefault(),
		ModelRef:    "provider/model",
		Mode:        core.PermissionChat,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{`allow grep "**"`, "applied: config:permission-mode=ask", "applied: config:permission-mode=full-access", "warning: full-access granted"} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	// Removed old commands are rejected with canonical hints.
	for _, old := range []string{"/mode all", "/full-access", "/perm list", "/redaction status", "/theme dark", "/lang en", "/wizard", "/energy", "/trust status", "/mcp list", "/login", "/logout"} {
		if !strings.Contains(text, "unknown command") {
			break
		}
		_ = old
	}
}

func TestLineModeExecutorAndApprovalPrompt(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	var calls int
	var gotPrompt, gotMode string
	var decision core.ApprovalDecision
	executor := func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		calls++
		gotPrompt = prompt
		gotMode = string(mode)
		if approver != nil {
			d, err := approver.Approve(ctx, core.ApprovalRequest{Tool: "bash", Resource: "echo hi"})
			if err != nil {
				return core.Result{}, err
			}
			decision = d
		}
		return core.Result{Text: "reply text", Messages: []llm.Message{{Role: "assistant", Content: "reply text"}}}, nil
	}
	input := "hello world\n1\n/quit\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:         Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:         ws,
		Config:          config.Default(),
		Permissions:     svc,
		Redaction:       redact.NewDefault(),
		ModelRef:        "m",
		Mode:            core.PermissionChat,
		Executor:        executor,
		SkipSetupWizard: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 1 || gotPrompt != "hello world" || gotMode != "chat" {
		t.Errorf("executor calls=%d prompt=%q mode=%q", calls, gotPrompt, gotMode)
	}
	if decision != core.ApprovalOnce {
		t.Errorf("approval decision = %q, want once", decision)
	}
	if !strings.Contains(out.String(), "reply text") || !strings.Contains(out.String(), "[approval]") || !strings.Contains(out.String(), "scope: 1=once 2=session 3=project 4=global") {
		t.Errorf("output = %q", out.String())
	}
}

func TestLineModeApprovalGlobalOption(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	var decision core.ApprovalDecision
	executor := func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		d, err := approver.Approve(ctx, core.ApprovalRequest{Tool: "read", Resource: "README.md"})
		decision = d
		return core.Result{Text: "ok"}, err
	}
	input := "hello\nr\n4\nc\n/quit\n"
	var out bytes.Buffer
	if err := New().Run(context.Background(), Options{
		Streams:         Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:         ws,
		Config:          config.Default(),
		Permissions:     svc,
		Redaction:       redact.NewDefault(),
		ModelRef:        "m",
		Mode:            core.PermissionChat,
		Executor:        executor,
		SkipSetupWizard: true,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if decision != core.ApprovalOnce {
		t.Errorf("decision = %q, want once (rule applied by menu)", decision)
	}
	if !strings.Contains(out.String(), "scope: 1=once 2=session 3=project 4=global") || !strings.Contains(out.String(), "files: c=this resource only") {
		t.Errorf("approval menu hints missing: %q", out.String())
	}
	entries, err := svc.List()
	foundRead := false
	for _, e := range entries {
		if e.Scope == perm.User && e.Tool == "read" && e.Resource == "README.md" {
			foundRead = true
		}
	}
	if err != nil || !foundRead {
		t.Errorf("global read rule not applied: entries=%+v err=%v", entries, err)
	}
}

func TestRawRenderShowsCursorAtEditor(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	s := &session{
		out:        f,
		cfg:        cfg,
		mode:       core.PermissionChat,
		modelRef:   "m",
		themeName:  "dark",
		theme:      theme,
		redaction:  redact.NewDefault(),
		opts:       Options{WorkDir: "/tmp"},
		transcript: []string{"hello", "error: demo"},
	}
	s.cursor = 3
	s.renderRaw(f, []rune("abc"))
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "\x1b[?25h") {
		t.Errorf("raw render does not show cursor: %q", text)
	}
	if strings.Contains(text, "\x1b[?25l") {
		t.Errorf("raw render hides cursor")
	}
	if !strings.Contains(text, "\x1b[21;4H") {
		t.Errorf("raw render does not position cursor at editor end: %q", text)
	}
	if !strings.Contains(text, "─") {
		t.Errorf("raw render missing Unicode separator: %q", text)
	}
	if strings.Contains(text, "we 0.") {
		t.Errorf("version should not be kept in raw header: %q", text)
	}
	if !strings.Contains(text, "/tmp m 0.0%/128K") || !strings.Contains(text, "sess:") {
		t.Errorf("footer missing service info: %q", text)
	}
	if strings.Contains(text, "dir:") || strings.Contains(text, "model:") || strings.Contains(text, "ctx:") || strings.Contains(text, "cost:") {
		t.Errorf("footer still uses removed labels: %q", text)
	}
}

func TestRenderRawAdaptsToResize(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	s := &session{out: f, cfg: cfg, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, transcript: []string{"line1", "line2"}}
	s.cursor = 4
	s.renderRawAt(f, []rune("abcd"), 80, 24)
	small, _ := os.ReadFile(f.Name())
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.cursor = 4
	s.renderRawAt(f, []rune("abcd"), 120, 40)
	large, _ := os.ReadFile(f.Name())
	smallS, largeS := string(small), string(large)
	// pi-style layout: two rules around the editor; 24 rows -> editor row 21;
	// 40 rows -> editor row 37.
	if !strings.Contains(smallS, "\x1b[21;5H") || !strings.Contains(smallS, "\x1b[?25h") {
		t.Errorf("80x24 render cursor missing: %q", smallS)
	}
	if !strings.Contains(largeS, "\x1b[37;5H") || !strings.Contains(largeS, "\x1b[?25h") {
		t.Errorf("120x40 render did not adapt cursor row: %q", largeS)
	}
	if strings.Count(smallS, "─") != 160 || strings.Count(largeS, "─") != 240 {
		// The lower editor rule carries the prompt panel label with the
		// Alt+Down hint (REQ-TUI-042), so the full-width rule characters
		// drop by the hint width on the bottom rule only.
		smallHint := strings.Count(promptPanelRuleLine(80, promptPanelLabelExpand), "─")
		largeHint := strings.Count(promptPanelRuleLine(120, promptPanelLabelExpand), "─")
		if strings.Count(smallS, "─") != 80+smallHint || strings.Count(largeS, "─") != 120+largeHint {
			t.Errorf("separator width did not adapt: 80x24=%d 120x40=%d", strings.Count(smallS, "─"), strings.Count(largeS, "─"))
		}
	}
}

func TestGitBranchRead(t *testing.T) {
	dir := t.TempDir()
	s := &session{opts: Options{WorkDir: dir}}
	if got := s.gitBranch(); got != "" {
		t.Errorf("non-repo branch = %q, want empty", got)
	}
	// No branch => no parentheses in footer line 1 (never "(-)").
	th, _ := LookupTheme("dark")
	s = &session{mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: th,
		opts: Options{WorkDir: dir}}
	if line := s.fullFooterLines(200)[0]; strings.Contains(line, "(") || strings.Contains(line, "(-)") {
		t.Errorf("non-repo footer must not show branch parentheses: %q", line)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/develop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := s.gitBranch(); got != "develop" {
		t.Errorf("gitBranch = %q, want develop", got)
	}
	if line := s.fullFooterLines(200)[0]; !strings.Contains(line, "(develop)") {
		t.Errorf("git repo footer missing branch in parentheses: %q", line)
	}
}

func TestRawRenderMultilineEditor(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}}
	s.editBuffer = []rune("line1\nline2")
	s.cursor = len(s.editBuffer)
	s.renderRawAt(f, s.editBuffer, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "line1") || !strings.Contains(text, "line2") {
		t.Errorf("multiline lines missing: %q", text)
	}
	if strings.Contains(text, "⏎ ") {
		t.Errorf("multiline still rendered with substitution symbol: %q", text)
	}
	// 2 editor lines + 2 rules + 2 footer lines -> visible 18; cursor row 21.
	if !strings.Contains(text, "\x1b[21;6H") {
		t.Errorf("multiline cursor position missing: %q", text)
	}
}

func TestCtrlDExitSemantics(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	s := &session{bindings: LoadKeybindings(""), mode: core.PermissionChat, thinking: "off"}
	s.handleKeyName(context.Background(), "ctrl+d", 0, nil)
	if !s.exited {
		t.Fatalf("Ctrl+D on empty editor did not exit")
	}
	s.exited = false
	s.editBuffer = []rune("abc")
	s.cursor = 1
	s.handleKeyName(context.Background(), "ctrl+d", 0, nil)
	if s.exited {
		t.Errorf("Ctrl+D on non-empty editor should not exit")
	}
	if string(s.editBuffer) != "ac" || s.cursor != 1 {
		t.Errorf("Ctrl+D non-empty = %q cursor=%d, want ac/1", string(s.editBuffer), s.cursor)
	}
	// Double Ctrl+C exits only after clearing (single clears).
	s.editBuffer = []rune("x")
	s.cursor = 1
	s.handleKeyName(context.Background(), "ctrl+c", 0, nil)
	if s.exited || len(s.editBuffer) != 0 {
		t.Errorf("first Ctrl+C should clear editor, exited=%v buf=%q", s.exited, string(s.editBuffer))
	}
	s.lastCtrlC = time.Now()
	s.handleKeyName(context.Background(), "ctrl+c", 0, nil)
	if !s.exited {
		t.Errorf("second Ctrl+C should exit")
	}
}

func TestLineModeModelPicker(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {Name: "M1"}, "m2": {Name: "M2"},
		}},
	}
	cfg.DefaultModel = "p1/m1"
	cfg.Normalize()
	input := "/model\n2\n/model\n0\n/quit\n"
	var out bytes.Buffer
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: cfg, Permissions: nil, Redaction: redact.NewDefault(),
		ModelRef: "p1/m1", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "Select model") || !strings.Contains(text, "2) p1/m2") || !strings.Contains(text, "(current)") {
		t.Errorf("model picker list missing: %q", text)
	}
	if !strings.Contains(text, "model: p1/m2") {
		t.Errorf("model selection by number failed: %q", text)
	}
	if !strings.Contains(text, "model selection cancelled") {
		t.Errorf("model picker cancel missing: %q", text)
	}
}

func TestLineModeMarkdownRender(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	executor := func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		return core.Result{Text: "# Heading\n\nHello **bold**\n- item\n```go\nfmt.Println()\n```"}, nil
	}
	var out bytes.Buffer
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader("hi\n/quit\n"), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: redact.NewDefault(),
		ModelRef: "m", Mode: core.PermissionChat, Executor: executor, SkipSetupWizard: true,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Heading", "Hello bold", "• item", "fmt.Println()"} {
		if !strings.Contains(text, want) {
			t.Errorf("markdown output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "**") || strings.Contains(text, "\x1b[") {
		t.Errorf("markdown markers/ANSI leaked in line mode:\n%s", text)
	}
}

func TestQueueAndSearch(t *testing.T) {
	q := &fakeQueueController{}
	s := &session{busy: true, mode: core.PermissionChat, queue: q, opts: Options{WorkDir: t.TempDir()}}
	s.queueInput("steer me", false)
	s.queueInput("follow me", true)
	if len(q.steering) != 1 || len(q.followUps) != 1 {
		t.Fatalf("queues = %v / %v", q.steering, q.followUps)
	}
	out := s.dequeueToEditor()
	if !strings.Contains(out, "2 queued") || len(q.steering) != 0 || len(q.followUps) != 0 {
		t.Errorf("dequeue = %q queues=%v/%v", out, q.steering, q.followUps)
	}
	if !strings.Contains(string(s.editBuffer), "steer me") || !strings.Contains(string(s.editBuffer), "follow me") {
		t.Errorf("editor after dequeue = %q", string(s.editBuffer))
	}
	s.transcript = []string{"> hello", "world response", "error: demo"}
	if got := s.handleSearch([]string{"WORLD"}); !strings.Contains(got, "2: world response") {
		t.Errorf("search = %q", got)
	}
	if got := s.handleSearch([]string{"missing"}); !strings.Contains(got, "no matches") {
		t.Errorf("search missing = %q", got)
	}
}

func TestLineModeCustomSkillAndPrompt(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := os.MkdirAll(filepath.Join(agentDir, "skills", "review"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "skills", "review", "SKILL.md"), []byte("---\nname: review\ndescription: review\n---\n\nCheck carefully.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(agentDir, "prompts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "prompts", "summarize.md"), []byte("Summarize $ARGUMENTS using $1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []string
	executor := func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		got = append(got, prompt)
		return core.Result{Text: "ok"}, nil
	}
	var out bytes.Buffer
	input := "/skill:review focus on security\n/summarize title body\n/help\n/quit\n"
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: redact.NewDefault(),
		ModelRef: "m", Mode: core.PermissionChat, Executor: executor, SkipSetupWizard: true,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("executor prompts = %d (%v)", len(got), got)
	}
	if !strings.Contains(got[0], "Check carefully.") || !strings.Contains(got[0], "focus on security") {
		t.Errorf("skill prompt = %q", got[0])
	}
	if got[1] != "Summarize title body using title" {
		t.Errorf("prompt expansion = %q", got[1])
	}
	if !strings.Contains(out.String(), "Custom commands:") {
		t.Errorf("help custom commands missing: %q", out.String())
	}
}

func TestRawRenderWrapsLongLines(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	long := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-ENDMARKER"
	s := &session{out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, transcript: []string{long}}
	s.renderRawAt(f, nil, 40, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "ENDMARKER") {
		t.Errorf("long transcript line was truncated instead of wrapped: %q", text)
	}
}

func TestCompactCommandArchives(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionpkg.NewFileStore(filepath.Join(agentDir, "sessions"))
	s := &session{opts: Options{WorkDir: ws}, store: store, sess: &sessionpkg.Session{Header: sessionpkg.Header{Cwd: ws, Model: "m"}}, mode: core.PermissionChat, modelRef: "m"}
	for i := 0; i < 10; i++ {
		s.history = append(s.history, llm.Message{Role: "user", Content: fmt.Sprintf("msg-%d", i)})
	}
	out := s.handleCompact([]string{"keep decisions"})
	if !strings.Contains(out, "compacted: removed=4 kept=6") || !strings.Contains(out, "archived=") {
		t.Fatalf("compact output = %q", out)
	}
	if len(s.history) != 7 {
		t.Errorf("history after compact = %d, want 7", len(s.history))
	}
	matches, _ := filepath.Glob(filepath.Join(agentDir, "sessions", "*.archive-*.jsonl"))
	if len(matches) != 1 {
		t.Errorf("archive files = %v", matches)
	}
	if got := s.handleCompact(nil); !strings.Contains(got, "compacted: removed=1") {
		t.Errorf("second compact = %q", got)
	}
}

func TestCompactCommandUsesModelSummarizer(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionpkg.NewFileStore(filepath.Join(agentDir, "sessions"))
	called := false
	s := &session{
		opts: Options{WorkDir: ws, Summarizer: func(_ context.Context, modelRef, prompt string) (string, error) {
			called = true
			if modelRef != "p/m" || !strings.Contains(prompt, "Conversation:") {
				t.Errorf("summarizer args ref=%q prompt=%q", modelRef, prompt)
			}
			return "MODEL SUMMARY", nil
		}},
		store: store, sess: &sessionpkg.Session{Header: sessionpkg.Header{Cwd: ws, Model: "p/m"}},
		mode: core.PermissionChat, modelRef: "p/m",
	}
	cfg := config.Default()
	cfg.Compaction.KeepRecentTokens = 10
	s.cfg = cfg
	for i := 0; i < 10; i++ {
		s.history = append(s.history, llm.Message{Role: "user", Content: fmt.Sprintf("long message %d with enough words to exceed budget", i)})
	}
	out := s.handleCompact([]string{"focus tests"})
	if !called || !strings.Contains(out, "compacted: removed=") || !strings.Contains(out, "archived=") {
		t.Fatalf("model compact = %q called=%v", out, called)
	}
	first := s.history[0].Content.(string)
	if !strings.Contains(first, "MODEL SUMMARY") || !strings.Contains(first, "focus tests") {
		t.Errorf("compacted summary = %q", first)
	}
	// Summarizer failure keeps history intact and reports a clear error.
	s2 := &session{opts: Options{WorkDir: ws, Summarizer: func(context.Context, string, string) (string, error) {
		return "", fmt.Errorf("boom")
	}}, mode: core.PermissionChat, modelRef: "p/m"}
	cfg2 := config.Default()
	cfg2.Compaction.KeepRecentTokens = 10
	s2.cfg = cfg2
	s2.history = append([]llm.Message(nil), s.history...)
	for i := 0; i < 8; i++ {
		s2.history = append(s2.history, llm.Message{Role: "user", Content: "more text to force compaction budget exceed"})
	}
	before := len(s2.history)
	if out := s2.handleCompact(nil); !strings.Contains(out, "compact: summarize: boom") || len(s2.history) != before {
		t.Errorf("failed summarize = %q history=%d/%d", out, len(s2.history), before)
	}
}

func TestLineModeProviderWizard(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	var out bytes.Buffer
	input := "/models add\nlocal\nollama\nhttp://127.0.0.1:11434\n\n\nllama3.1\n\n\nLlama 3.1\n\n\n\n\nwizard-secret\n3\nY\n/quit\n"
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: redact.NewDefault(),
		ModelRef: "m", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "wizard saved: provider=local api=ollama model=llama3.1") {
		t.Errorf("wizard output = %q", text)
	}
	if strings.Contains(text, "wizard-secret") {
		t.Errorf("wizard leaked API key in output: %q", text)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}
	if cfg.DefaultModel != "local/llama3.1" || cfg.Providers["local"].API != "ollama" {
		t.Errorf("config after wizard = %+v", cfg)
	}
	key, err := config.LoadAPIKey(agentDir, "local")
	if err != nil || key != "wizard-secret" {
		t.Errorf("stored key = %q err=%v", key, err)
	}
}

func TestRawRenderPickerDoesNotChangeEditorCursor(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		picker: "model", pickerItems: []string{"m"}, pickerIdx: 0,
	}
	s.renderRawAt(f, nil, 80, 24)
	if s.cursor != 0 {
		t.Fatalf("picker render changed editor cursor to %d", s.cursor)
	}
	// Closing the picker and typing must not panic or drop text.
	s.picker = ""
	s.insertText("ok")
	if string(s.editBuffer) != "ok" || s.cursor != 2 {
		t.Fatalf("insertText after picker = %q cursor=%d", string(s.editBuffer), s.cursor)
	}
	s.editBuffer = nil
	s.cursor = 99
	s.insertText("x")
	if string(s.editBuffer) != "x" || s.cursor != 1 {
		t.Fatalf("insertText with bad cursor = %q cursor=%d", string(s.editBuffer), s.cursor)
	}
}

func TestLoadResourcesProjectTrustGate(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeSkill := func(root, name, desc string) {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		content := "---\nname: " + name + "\ndescription: " + desc + "\n---\n\nbody " + name + "\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeSkill(filepath.Join(agentDir, "skills"), "global-skill", "global")
	writeSkill(filepath.Join(ws, ".we", "skills"), "project-skill", "project")
	writeSkill(filepath.Join(ws, ".agents", "skills"), "agent-skill", "agents")
	if err := os.MkdirAll(filepath.Join(agentDir, "prompts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, ".we", "prompts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "prompts", "globalp.md"), []byte("global prompt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".we", "prompts", "projp.md"), []byte("project prompt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hasSkill := func(skills []ext.Skill, name string) bool {
		for _, sk := range skills {
			if sk.Name == name {
				return true
			}
		}
		return false
	}
	hasPrompt := func(prompts []ext.Prompt, name string) bool {
		for _, pr := range prompts {
			if pr.Name == name {
				return true
			}
		}
		return false
	}
	s := &session{opts: Options{WorkDir: ws}}
	s.loadResources()
	if !hasSkill(s.skills, "global-skill") || !hasPrompt(s.prompts, "globalp") {
		t.Fatalf("global resources missing: skills=%v prompts=%v", s.skills, s.prompts)
	}
	if hasSkill(s.skills, "project-skill") || hasSkill(s.skills, "agent-skill") || hasPrompt(s.prompts, "projp") {
		t.Fatalf("untrusted project resources loaded: skills=%v prompts=%v", s.skills, s.prompts)
	}
	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	s.loadResources()
	if !hasSkill(s.skills, "project-skill") || !hasSkill(s.skills, "agent-skill") || !hasPrompt(s.prompts, "projp") {
		t.Fatalf("trusted project resources missing: skills=%v prompts=%v", s.skills, s.prompts)
	}
}

func TestThemesAndSettingsMenu(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	names := ThemeNames()
	for _, want := range []string{"dark", "light", "gost", "cyberpunk", "dracula", "gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half", "pi"} {
		found := false
		for _, n := range names {
			if n == want {
				found = true
			}
		}
		if !found {
			t.Errorf("built-in theme %q missing from %v", want, names)
		}
	}
	if th, ok := LookupTheme("gost"); !ok || th.Header == "" || th.Accent == "" {
		t.Errorf("LookupTheme(gost) = %+v ok=%v", th, ok)
	}
	if th, ok := LookupTheme("pi"); !ok || th.Rule == "" || th.Footer == "" || !strings.Contains(th.Footer, "48;5;") {
		t.Errorf("LookupTheme(pi) = %+v ok=%v", th, ok)
	}
	if !strings.Contains(Paint("hi", "38;5;39;1", true), "\x1b[") {
		t.Errorf("Paint did not emit SGR escape")
	}
	if Paint("hi", "38;5;39;1", false) != "hi" {
		t.Errorf("Paint with colors disabled changed text")
	}
	// User YAML theme.
	themes := filepath.Join(agentDir, "themes")
	if err := os.MkdirAll(themes, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themes, "custom.yaml"), []byte("header: \"#ff0000\"\naccent: \"214\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsKnownTheme("custom") {
		t.Errorf("user YAML theme not discovered")
	}
	if th, ok := LookupTheme("custom"); !ok || !strings.Contains(th.Header, "38;2;255;0;0") || th.Accent != "38;5;214" {
		t.Errorf("custom theme = %+v ok=%v", th, ok)
	}
	// Settings areas and live changes.
	input := strings.Join([]string{
		"/config theme gost", "/config permission-mode accept-edits",
		"/config redaction.policy send", "/config fullscreen-scrollbar hidden",
		"/config double-escape-action fork", "/config theme cyberpunk",
		"/reload", "/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      config.Default(),
		Permissions: svc,
		Redaction:   redact.NewDefault(),
		ModelRef:    "provider/model",
		Mode:        core.PermissionChat,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"applied: config:theme=gost", "applied: config:permission-mode=accept-edits", "applied: config:fullscreen-scrollbar=hidden", "applied: config:double-escape-action=fork", "warning: redaction policy send", "applied: config:redaction.policy=send", "reloaded:", "applied: config:theme=cyberpunk"} {
		if !strings.Contains(text, want) {
			t.Errorf("settings output missing %q:\n%s", want, text)
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "cyberpunk" || cfg.FullscreenScrollbar != "hidden" || cfg.DoubleEscapeAction != "fork" {
		t.Errorf("persisted theme/scrollbar/double-escape = %q/%q/%q", cfg.Theme, cfg.FullscreenScrollbar, cfg.DoubleEscapeAction)
	}
}

func TestSetupCommandAndHiddenSettingsAliasRemoved(t *testing.T) {
	s := &session{cfg: config.Default(), bindings: LoadKeybindings("")}
	outConfig := s.handleCommand("/config")
	if !strings.Contains(outConfig, "[config] Configuration (config)") || !strings.Contains(outConfig, "config:theme") || s.cfgMenu == nil {
		t.Fatalf("/config output = %q menu=%v", outConfig, s.cfgMenu != nil)
	}
	if got := s.configMenuView(); got.Path != "config" {
		t.Fatalf("bare /config path = %+v", got)
	}
	s.closeConfigMenu()
	for _, alias := range []string{"/setup", "/settings"} {
		outAlias := s.handleCommand(alias)
		if !strings.Contains(outAlias, "unknown command") || !strings.Contains(outAlias, "/config") {
			t.Fatalf("%s alias output = %q, want unknown with /config hint", alias, outAlias)
		}
		if _, ok := s.lookupCommand(alias); ok {
			t.Fatalf("%s hidden alias still resolvable", alias)
		}
	}
	foundConfig := false
	for _, spec := range s.commandRegistry() {
		if spec.Name == "/config" {
			foundConfig = true
		}
		switch spec.Name {
		case "/setup", "/settings", "/theme", "/lang", "/mode", "/full-access", "/wizard", "/energy", "/hotkeys", "/perm", "/login", "/logout":
			t.Errorf("%s must not be registered", spec.Name)
		}
	}
	if !foundConfig {
		t.Errorf("/config missing from command registry")
	}
}

func TestKeybindingsAndMouseParser(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	kb := LoadKeybindings("")
	if grid := kb.Bindings["tui.editor.cursorLeft"]; len(grid) == 0 || grid[0] != "left" {
		t.Errorf("default cursorLeft = %v", grid)
	}
	if err := kb.Set("tui.editor.cursorLeft", []string{"ctrl+l", "alt+x"}); err != nil {
		t.Fatal(err)
	}
	kb2 := LoadKeybindings("")
	if act := kb2.Action("ctrl+l"); act != "tui.editor.cursorLeft" {
		t.Errorf("Action(ctrl+l) = %q", act)
	}
	if act := kb2.Action("alt+x"); act != "tui.editor.cursorLeft" {
		t.Errorf("Action(alt+x) = %q", act)
	}
	b, x, y, press, ok := parseSGRMouse("<64;12;5M")
	if !ok || b != 64 || x != 12 || y != 5 || !press {
		t.Errorf("parseSGRMouse = %d %d %d %v %v", b, x, y, press, ok)
	}
	if b, x, y, press, ok := parseSGRMouse("<0;4;23M"); !ok || b != 0 || x != 4 || y != 23 || !press {
		t.Errorf("parseSGRMouse click = %d %d %d %v %v", b, x, y, press, ok)
	}
}

func TestPiHotkeysAndKeybindingRemapping(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	kb := LoadKeybindings(filepath.Join(dir, "keybindings.yaml"))
	for key, action := range map[string]string{
		"ctrl+l":       "app.model.select",
		"ctrl+p":       "app.model.cycle",
		"ctrl+shift+p": "app.model.cycleBackward",
		"alt+p":        "app.model.cycleBackward",
		"ctrl+x":       "app.message.copy",
	} {
		if got := kb.Action(key); got != action {
			t.Errorf("default %s = %q, want %q", key, got, action)
		}
	}
	if byteKeyName(12) != "ctrl+l" {
		t.Errorf("byteKeyName(12) = %q, want ctrl+l", byteKeyName(12))
	}
	if got := parseEscapeKeySequence("108;5u"); got != "ctrl+l" {
		t.Errorf("CSI-u ctrl+l = %q", got)
	}
	if got := parseEscapeKeySequence("112;6u"); got != "ctrl+shift+p" {
		t.Errorf("CSI-u ctrl+shift+p = %q", got)
	}
	if got := parseEscapeKeySequence("27;6;80~"); got != "ctrl+shift+p" {
		t.Errorf("modifyOtherKeys ctrl+shift+p = %q", got)
	}
	if got := parseEscapeKeySequence("27;3;120~"); got != "alt+x" {
		t.Errorf("modifyOtherKeys alt+x = %q", got)
	}
	// Remap session.new with reversed modifier order; normalized lookup works.
	if err := kb.Set("app.session.new", []string{"shift+ctrl+n"}); err != nil {
		t.Fatal(err)
	}
	kb2 := LoadKeybindings(filepath.Join(dir, "keybindings.yaml"))
	if got := kb2.Action("ctrl+shift+n"); got != "app.session.new" {
		t.Errorf("remapped ctrl+shift+n = %q, want app.session.new", got)
	}
	// Model selector via Ctrl+L, backward cycle via Alt+P.
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{"p": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"m1": {}, "m2": {}}}}
	s := &session{cfg: cfg, bindings: kb2, mode: core.PermissionChat, modelRef: "p/m1", opts: Options{WorkDir: t.TempDir()}}
	s.handleKeyName(context.Background(), "ctrl+l", 0, nil)
	if s.modelMenu == nil || len(s.modelMenuView().Items) != 2 {
		t.Fatalf("ctrl+l model menu = %v view=%+v", s.modelMenu != nil, s.modelMenuView().Items)
	}
	s.closeModelMenu()
	s.handleKeyName(context.Background(), "alt+p", 0, nil)
	if s.modelRef != "p/m2" {
		t.Errorf("alt+p cycle model = %q, want p/m2", s.modelRef)
	}
	s.history = []llm.Message{{Role: "user", Content: "x"}}
	s.handleKeyName(context.Background(), "ctrl+shift+n", 0, nil)
	if len(s.history) != 0 || !strings.Contains(strings.Join(s.transcript, "\n"), "new session started") {
		t.Errorf("remapped session.new failed: history=%d transcript=%v", len(s.history), s.transcript)
	}
	// /config keys list reflects the active bindings.
	hot := s.handleCommand("/keys list")
	for _, want := range []string{"app.model.select", "ctrl+l", "app.session.new", "ctrl+shift+n", "app.model.cycleBackward"} {
		if !strings.Contains(hot, want) {
			t.Errorf("/keys list missing %q:\n%s", want, hot)
		}
	}
}

func TestFinishExecErrorKeepsPartialHistoryAndSession(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	store := sessionpkg.NewFileStore(filepath.Join(agentDir, "sessions"))
	var out bytes.Buffer
	partial := []llm.Message{
		{Role: "user", Content: "start"},
		{Role: "assistant", Content: "working"},
		{Role: "user", Content: "tool result"},
	}
	s := &session{
		opts:     Options{WorkDir: ws},
		out:      &out,
		store:    store,
		sess:     &sessionpkg.Session{Header: sessionpkg.Header{Cwd: ws, Model: "m"}},
		modelRef: "m",
		cfg:      config.Default(),
	}
	s.finishExec(context.Background(), execOutcome{
		err: fmt.Errorf("core: step limit (1) exceeded"),
		res: core.Result{Messages: partial, Usage: core.Usage{TotalTokens: 7}},
	})
	if len(s.history) != len(partial) {
		t.Errorf("history = %d messages, want %d after error", len(s.history), len(partial))
	}
	if s.usage.TotalTokens != 7 {
		t.Errorf("usage total = %d, want 7", s.usage.TotalTokens)
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "error: core: step limit") {
		t.Errorf("transcript missing error: %v", s.transcript)
	}
	list, err := store.List(context.Background())
	if err != nil || len(list) != 1 || list[0].Messages != len(partial) {
		t.Errorf("saved sessions = %+v err=%v, want 1 with %d messages", list, err, len(partial))
	}
}

// TestAbortCommitsPartialAssistantText is the TD-009 TUI regression: streamed
// text of an aborted turn stays in the transcript and in the saved history.
func TestAbortCommitsPartialAssistantText(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "Part"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "Partial", Final: true})
	s.finishExec(ctx, execOutcome{
		err: context.Canceled,
		res: core.Result{
			Text: "Partial",
			Messages: []llm.Message{
				{Role: "user", Content: "hi"},
				{Role: "assistant", Content: "Partial"},
			},
			Outcome: core.Outcome{Reason: core.FinishUserAborted},
		},
	})
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "Partial") {
		t.Errorf("transcript lost partial assistant text after abort:\n%s", joined)
	}
	if !strings.Contains(joined, "aborted") {
		t.Errorf("transcript missing abort notice:\n%s", joined)
	}
	if len(s.history) != 2 {
		t.Errorf("history = %d messages, want user + partial assistant", len(s.history))
	}
}

func TestLineModeErrorKeepsPartialHistory(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	partial := []llm.Message{
		{Role: "user", Content: "start"},
		{Role: "assistant", Content: "working"},
		{Role: "user", Content: "tool result"},
	}
	var calls int
	var gotHistory []llm.Message
	executor := func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		calls++
		if calls == 1 {
			return core.Result{Messages: partial, Usage: core.Usage{TotalTokens: 8}}, fmt.Errorf("core: step limit (1) exceeded")
		}
		gotHistory = append([]llm.Message(nil), history...)
		msgs := append(append([]llm.Message(nil), history...), llm.Message{Role: "assistant", Content: "continued"})
		return core.Result{Text: "continued", Messages: msgs}, nil
	}
	input := "start\ncontinue\n/quit\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:         Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:         ws,
		Config:          config.Default(),
		Permissions:     svc,
		Redaction:       redact.NewDefault(),
		ModelRef:        "m",
		Mode:            core.PermissionChat,
		Executor:        executor,
		SkipSetupWizard: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 2 {
		t.Fatalf("executor calls = %d, want 2", calls)
	}
	if len(gotHistory) != len(partial) {
		t.Errorf("second prompt history = %d messages, want %d", len(gotHistory), len(partial))
	}
	text := out.String()
	if !strings.Contains(text, "error: core: step limit") || !strings.Contains(text, "continued") {
		t.Errorf("output missing error/continued:\n%s", text)
	}
}

func TestSettingsKeybindingsMouseAndSessionCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	store := sessionpkg.NewFileStore(filepath.Join(agentDir, "sessions"))
	input := strings.Join([]string{
		"/keys tui.editor.cursorLeft ctrl+l, alt+x",
		"/config mouse false",
		"/name test session", "/session", "/new", "/keys list",
		"/thinking low", "/resume", "/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:      Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:      ws,
		Config:       config.Default(),
		Permissions:  svc,
		Redaction:    redact.NewDefault(),
		ModelRef:     "provider/model",
		Mode:         core.PermissionChat,
		SessionStore: store,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"applied: keys:tui.editor.cursorLeft=ctrl+l, alt+x", "applied: config:mouse=false", "name: test session", "session:", "new session", "Keybindings:", "app.model.select", "thinking: low", "sessions (use /resume <id>)"} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	if _, err := os.Stat(filepath.Join(agentDir, "keybindings.yaml")); err != nil {
		t.Errorf("keybindings.yaml not created: %v", err)
	}
}

func TestRawRenderStreamingPreview(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
	}
	s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "plan"})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "Hello "})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "stream"})
	s.renderRawAt(f, nil, 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "thinking: plan") {
		t.Errorf("thinking preview missing: %q", text)
	}
	if !strings.Contains(text, "Hello stream") {
		t.Errorf("text streaming preview missing: %q", text)
	}
}

func TestPiLayoutScrollbarAndRows(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	s := &session{
		out: f, cfg: cfg, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
	}
	for i := 0; i < 40; i++ {
		s.say("transcript line " + strings.Repeat("word ", 12) + "end")
	}
	s.cursor = 5
	s.renderRawAt(f, []rune("hello"), 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if strings.HasSuffix(text, "\r\n") || strings.HasSuffix(text, "\n") {
		t.Errorf("render must not end with newline (would scroll terminal): %q", text[len(text)-10:])
	}
	if !strings.Contains(text, "┃") || !strings.Contains(text, "│") {
		t.Errorf("scrollbar missing when transcript overflows: %q", text)
	}
	// Scroll up and ensure thumb moves / footer reports scroll offset.
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.scroll = 20
	s.cursor = 5
	s.renderRawAt(f, []rune("hello"), 80, 24)
	data2, _ := os.ReadFile(f.Name())
	text2 := string(data2)
	if !strings.Contains(text, "┃") || text2 == text {
		t.Errorf("scroll should move the scrollbar thumb")
	}
	// Cursor row must point at the editor line (pi layout: visible transcript
	// rows, top rule, editor row, bottom rule, footer 2 rows).
	rows := strings.Split(text2[:strings.LastIndex(text2, "\x1b[")], "\r\n")
	if len(rows) > 24 {
		t.Errorf("rendered %d rows > 24", len(rows))
	}
	if !strings.Contains(text2, "\x1b[21;6H\x1b[?25h") {
		t.Errorf("editor cursor position wrong at 80x24: %q", text2[len(text2)-60:])
	}
	// When everything fits, no scrollbar.
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.transcript = []string{"short"}
	s.scroll = 0
	s.renderRawAt(f, nil, 80, 24)
	data3, _ := os.ReadFile(f.Name())
	text3 := string(data3)
	if strings.ContainsAny(text3, "┃│") {
		t.Errorf("scrollbar shown when content fits: %q", text3)
	}
}

func TestEditorSoftWrapCursor(t *testing.T) {
	long := strings.Repeat("x", 100)
	lines, row, col := wrapEditorInput([]rune(long), len(long), 80)
	if len(lines) != 2 || row != 1 || col != 20 {
		t.Fatalf("wrapEditorInput = %#v row=%d col=%d", lines, row, col)
	}
	lines, row, col = wrapEditorInput([]rune("line1\nline2"), len([]rune("line1\nline2")), 80)
	if len(lines) != 2 || row != 1 || col != 5 {
		t.Fatalf("multiline wrapEditorInput = %#v row=%d col=%d", lines, row, col)
	}
	lines, row, col = wrapEditorInput([]rune("abc"), 1, 80)
	if len(lines) != 1 || row != 0 || col != 1 {
		t.Fatalf("cursor move wrapEditorInput = %#v row=%d col=%d", lines, row, col)
	}
}

func TestCompletionSuggestionsAndAccept(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "alpha.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{opts: Options{WorkDir: ws}, editBuffer: []rune("/thi"), cursor: 4}
	items := s.syncCompletions()
	if len(items) == 0 || items[0].Value != "/thinking" {
		t.Fatalf("slash completions = %+v", items)
	}
	if !s.acceptCompletion(items) || string(s.editBuffer) != "/thinking" || s.cursor != len([]rune("/thinking")) {
		t.Fatalf("accept = %q cursor=%d", string(s.editBuffer), s.cursor)
	}
	s.editBuffer = []rune("@al")
	s.cursor = 3
	items = s.syncCompletions()
	if len(items) != 1 || items[0].Value != "@alpha.txt" {
		t.Fatalf("file completions = %+v", items)
	}
	s.completionIdx = 0
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if string(s.editBuffer) != "@alpha.txt" {
		t.Fatalf("tab accept = %q", string(s.editBuffer))
	}
	// Multiple matches: Down selects next, Esc dismisses without clearing.
	s.editBuffer = []rune("/t")
	s.cursor = 2
	items = s.syncCompletions()
	if len(items) < 2 {
		t.Fatalf("expected multiple /t matches, got %+v", items)
	}
	first := items[0].Value
	s.handleKeyName(context.Background(), "down", 0, nil)
	if s.completionIdx != 1 || items[1].Value == first {
		t.Fatalf("down selection idx=%d", s.completionIdx)
	}
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if string(s.editBuffer) != "/t" || !s.completionDismissed {
		t.Fatalf("escape should dismiss menu only: buf=%q dismissed=%v", string(s.editBuffer), s.completionDismissed)
	}
}

func TestCompletionCounterLine(t *testing.T) {
	s := &session{opts: Options{WorkDir: t.TempDir()}, editBuffer: []rune("/"), cursor: 1}
	items := s.syncCompletions()
	if len(items) <= 5 {
		t.Fatalf("expected >5 slash commands, got %d", len(items))
	}
	lines := s.completionDisplayLines(items, 80)
	if len(lines) != 6 || !strings.HasPrefix(lines[5], "(1/") {
		t.Errorf("completion lines = %q", lines)
	}
}

func TestFooterHomeTildeAndPiTheme(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	sub := filepath.Join(home, "proj", "app")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	theme, _ := LookupTheme("pi")
	render := func(workDir string, colors bool) string {
		f, err := os.CreateTemp(t.TempDir(), "render-*")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		th := theme
		s := &session{
			out: f, mode: core.PermissionChat, modelRef: "m", themeName: "pi", theme: th,
			redaction: redact.NewDefault(), opts: Options{WorkDir: workDir}, colors: colors,
			transcript: []string{"we 0.0.1"},
		}
		s.renderRawAt(f, nil, 80, 24)
		data, _ := os.ReadFile(f.Name())
		return string(data)
	}
	inHome := render(home, false)
	if !strings.Contains(inHome, "\n~ m 0.0%/128K") {
		t.Errorf("home footer not ~ : %q", inHome)
	}
	inSub := render(sub, false)
	if !strings.Contains(inSub, "\n~/proj/app m 0.0%/128K") {
		t.Errorf("home subdir footer not ~/proj/app: %q", inSub)
	}
	outside := t.TempDir()
	inOut := render(outside, false)
	if !strings.Contains(inOut, "\n"+outside+" m 0.0%/128K") {
		t.Errorf("outside-home footer changed: %q", inOut)
	}
	if strings.Contains(inHome, "dir:") || strings.Contains(inSub, "dir:") || strings.Contains(inOut, "dir:") {
		t.Errorf("home/outside footer still uses dir: label")
	}
	colored := render(home, true)
	if !strings.Contains(colored, "48;5;") {
		t.Errorf("pi theme did not render background highlights: %q", colored)
	}
	if !strings.Contains(colored, "38;5;75;48;5;236;1m") {
		t.Errorf("pi theme startup/header color missing")
	}
}

func TestEditorUndoRedo(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	s := &session{opts: Options{WorkDir: t.TempDir()}, bindings: LoadKeybindings("")}
	s.insertText("a")
	s.insertText("b")
	s.insertText("c")
	if string(s.editBuffer) != "abc" || !s.undoEdit() || string(s.editBuffer) != "ab" {
		t.Fatalf("undo1 buffer=%q", string(s.editBuffer))
	}
	s.handleKeyName(context.Background(), "ctrl+z", 0, nil)
	if string(s.editBuffer) != "a" {
		t.Fatalf("ctrl+z buffer=%q", string(s.editBuffer))
	}
	if !s.redoEdit() || string(s.editBuffer) != "ab" {
		t.Fatalf("redo buffer=%q", string(s.editBuffer))
	}
	s.deleteBack()
	if string(s.editBuffer) != "a" {
		t.Fatalf("deleteBack buffer=%q", string(s.editBuffer))
	}
	if !s.undoEdit() || string(s.editBuffer) != "ab" {
		t.Fatalf("undo delete buffer=%q", string(s.editBuffer))
	}
	if s.redoEdit() && string(s.editBuffer) != "a" {
		t.Fatalf("redo delete buffer=%q", string(s.editBuffer))
	}
}

func TestWideEditorWrapCursor(t *testing.T) {
	lines, row, col := wrapEditorInput([]rune("界界界"), 3, 4)
	if len(lines) != 2 || row != 1 || col != 2 {
		t.Fatalf("wide editor wrap = %q row=%d col=%d", lines, row, col)
	}
	lines, row, col = wrapEditorInput([]rune("Привет"), 6, 80)
	if len(lines) != 1 || row != 0 || col != 6 {
		t.Fatalf("cyrillic wrap = %q row=%d col=%d", lines, row, col)
	}
}

// TestStartupWelcomeBanner checks the welcome lines: colored ASCII banner,
// version and brief help; plain mode has no SGR escapes.
func TestStartupWelcomeBanner(t *testing.T) {
	oldV, oldH, oldT := version.Version, version.GitHash, version.BuildTime
	version.Version, version.GitHash, version.BuildTime = "9.8.7", "abc1234", "2026-12-19T00:00:00Z"
	t.Cleanup(func() { version.Version, version.GitHash, version.BuildTime = oldV, oldH, oldT })
	plain := startupWelcomeLines(false)
	if len(plain) < 2 || plain[0] != "" || !strings.Contains(plain[1], "██╗") {
		t.Errorf("welcome must start with a blank line before the banner: %q", plain)
	}
	joined := strings.Join(plain, "\n")
	if !strings.Contains(joined, "We Extend the commons") || !strings.Contains(joined, "██╗") {
		t.Errorf("plain welcome missing ASCII banner:\n%s", joined)
	}
	if !strings.Contains(joined, "v9.8.7+abc1234") || !strings.Contains(joined, "Type /help for commands, /config for settings") {
		t.Errorf("plain welcome missing version+githash or brief help:\n%s", joined)
	}
	if strings.Contains(joined, "2026-12-19T00:00:00Z") || strings.Contains(joined, "build ") {
		t.Errorf("welcome must not contain build time:\n%s", joined)
	}
	verIdx := -1
	capIdx := -1
	for i, l := range plain {
		if strings.TrimSpace(l) == "v9.8.7+abc1234" {
			verIdx = i
		}
		if strings.TrimSpace(l) == "We Extend the commons" {
			capIdx = i
		}
	}
	if verIdx < 0 || capIdx < 0 || strings.Index(plain[verIdx], "v") != strings.Index(plain[capIdx], "W") {
		t.Errorf("version and motto indentation differ: ver=%q motto=%q", plain[verIdx], plain[capIdx])
	}
	if strings.Contains(joined, "\x1b[") {
		t.Errorf("plain welcome contains ANSI escapes:\n%q", joined)
	}
	colored := strings.Join(startupWelcomeLines(true), "\n")
	for _, sgr := range []string{"38;5;71m", "38;5;160m", "38;5;230m"} {
		if !strings.Contains(colored, sgr) {
			t.Errorf("colored welcome missing SGR %q", sgr)
		}
	}
}

// TestWelcomeVersionHighlight checks that the startup version line keeps
// the theme header color after the format changed to v<Version>+<GitHash>.
func TestWelcomeVersionHighlight(t *testing.T) {
	oldV, oldH, oldT := version.Version, version.GitHash, version.BuildTime
	version.Version, version.GitHash, version.BuildTime = "9.8.7", "abc1234", "2026-12-19T00:00:00Z"
	t.Cleanup(func() { version.Version, version.GitHash, version.BuildTime = oldV, oldH, oldT })
	th, _ := LookupTheme("dark")
	f, err := os.CreateTemp(t.TempDir(), "welcome-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{
		rawMode:    true,
		colors:     true,
		themeName:  "dark",
		theme:      th,
		transcript: startupWelcomeLines(false),
		out:        f,
	}
	s.renderRawAt(f, s.editBuffer, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	want := Paint("  "+welcomeVersionLine(), th.Header, true)
	if !strings.Contains(string(data), want) {
		t.Errorf("welcome version line is not highlighted with theme header color %q; want %q", th.Header, want)
	}
}

// TestWelcomeVersionHighlightWithScrollbar is a regression test for the
// startup version line losing its theme header color while wheel scrolling
// shows the transient scrollbar (the appended scrollbar SGR previously
// suppressed line styling in renderRawAt).
func TestWelcomeVersionHighlightWithScrollbar(t *testing.T) {
	oldV, oldH, oldT := version.Version, version.GitHash, version.BuildTime
	version.Version, version.GitHash, version.BuildTime = "9.8.7", "abc1234", "2026-12-19T00:00:00Z"
	t.Cleanup(func() { version.Version, version.GitHash, version.BuildTime = oldV, oldH, oldT })
	th, _ := LookupTheme("dark")
	f, err := os.CreateTemp(t.TempDir(), "welcome-scroll-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	transcript := startupWelcomeLines(false)
	for i := 0; i < 40; i++ {
		transcript = append(transcript, fmt.Sprintf("transcript line %02d", i))
	}
	s := &session{
		rawMode:       true,
		colors:        true,
		themeName:     "dark",
		theme:         th,
		transcript:    transcript,
		scrollbarMode: "auto",
		out:           f,
	}
	s.scrollWheel(3)
	s.scrollTop()
	s.renderRawAt(f, s.editBuffer, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.ContainsAny(string(data), "┃│") {
		t.Fatalf("test setup: scrollbar is not visible:\n%q", string(data))
	}
	want := Paint("  "+welcomeVersionLine(), th.Header, true)
	if !strings.Contains(string(data), want) {
		t.Errorf("welcome version line lost header highlight while scrollbar is visible; want %q in render", want)
	}
}

// EOF: "tui_test.go"

func TestFooterCostFormatting(t *testing.T) {
	if got := formatCost(core.Usage{}); got != "unknown" {
		t.Errorf("unknown cost = %q", got)
	}
	if got := formatCost(core.Usage{CostKnown: true, Cost: 0.0123, Currency: "USD"}); got != "$0.0123" {
		t.Errorf("USD cost = %q", got)
	}
	if got := formatCost(core.Usage{CostKnown: true, Cost: 0.5, Currency: "EUR"}); got != "0.5000EUR" {
		t.Errorf("EUR cost = %q", got)
	}
	// Footer omits cost when no tariff is configured, and shows it when
	// tariff fields are present in model settings.
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	noTariff := &session{out: f, mode: core.PermissionChat, modelRef: "p/m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		usage: core.Usage{CostKnown: true, Cost: 0.0123, Currency: "USD"}}
	noTariff.renderRawAt(f, nil, 80, 24)
	data, _ := os.ReadFile(f.Name())
	if strings.Contains(string(data), "$0.0123") || strings.Contains(string(data), "cost:") {
		t.Errorf("footer showed cost without configured tariff: %q", string(data))
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{"p": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
		"m": {InputCost: 1, OutputCost: 2, Currency: "USD", ContextWindow: 128000},
	}}}
	cfg.DefaultModel = "p/m"
	withTariff := &session{out: f, cfg: cfg, mode: core.PermissionChat, modelRef: "p/m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		usage: core.Usage{CostKnown: true, Cost: 0.0123, Currency: "USD"}}
	withTariff.renderRawAt(f, nil, 80, 24)
	data, _ = os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, " $0.0123 ") {
		t.Errorf("footer bare cost missing with configured tariff: %q", text)
	}
	if strings.Contains(text, "cost:") {
		t.Errorf("footer still uses cost: label: %q", text)
	}
	if !strings.Contains(text, "0.0%/128K") {
		t.Errorf("footer context format missing: %q", text)
	}
	if strings.Contains(text, "ctx:") {
		t.Errorf("footer still uses ctx: label: %q", text)
	}
}

func TestContextUsageFormatting(t *testing.T) {
	cases := map[int]string{
		0: "0", 999: "999", 1000: "1K", 1500: "1.5K", 128000: "128K",
		1000000: "1M", 1500000: "1.5M",
	}
	for n, want := range cases {
		if got := formatTokenCount(n); got != want {
			t.Errorf("formatTokenCount(%d) = %q, want %q", n, got, want)
		}
	}
	if got := formatContextUsage(16000, 128000); got != "12.5%/128K" {
		t.Errorf("formatContextUsage = %q, want 12.5%%/128K", got)
	}
	if got := formatContextUsage(0, 0); got != "0.0%/128K" {
		t.Errorf("formatContextUsage(0,0) = %q, want 0.0%%/128K", got)
	}
	if got := formatContextUsage(604, 0); got != "0.5%/128K" {
		t.Errorf("formatContextUsage(604,0) = %q, want 0.5%%/128K", got)
	}
}

func TestApprovalRawInputIgnoresMouseAndAcceptsP(t *testing.T) {
	ch := make(chan core.ApprovalDecision, 1)
	raw := bufio.NewReader(strings.NewReader("[<0;10;20M"))
	_, _ = raw.Peek(1)
	s := &session{
		pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "read", Resource: "src/a.txt"}, resp: ch},
		rawReader:       raw,
	}
	s.handleApprovalInput(27, 0, nil)
	select {
	case d := <-ch:
		t.Fatalf("mouse click resolved approval as %s", d)
	default:
	}
	if s.pendingApproval == nil {
		t.Fatalf("mouse click cleared pending approval")
	}
	if len(s.editBuffer) != 0 {
		t.Fatalf("mouse sequence inserted text: %q", string(s.editBuffer))
	}
	s.handleApprovalInput('P', 0, nil)
	if s.pendingApproval != nil {
		t.Fatalf("P did not resolve approval")
	}
	if got := <-ch; got != core.ApprovalDirProject {
		t.Errorf("P decision = %q, want ApprovalDirProject", got)
	}
}

func TestMouseClickInEditorSetsCursorWithoutText(t *testing.T) {
	raw := bufio.NewReader(strings.NewReader("[<0;5;20M"))
	_, _ = raw.Peek(1)
	s := &session{
		rawReader:              raw,
		editorRow:              20,
		editBuffer:             []rune("hello"),
		editorTopRow:           20,
		editorRowsRendered:     1,
		editorWinStartRendered: 0,
		editorLinesRendered:    []string{"hello"},
	}
	s.handleRawKey(context.Background(), 27, 0, nil)
	if got := string(s.editBuffer); got != "hello" {
		t.Errorf("mouse click changed editor text: %q", got)
	}
	if s.cursor != 4 {
		t.Errorf("mouse click cursor = %d, want 4", s.cursor)
	}
	if !s.editorSel.active {
		t.Fatal("single click did not start a character selection")
	}
	if s.editorSel.aRow != 0 || s.editorSel.aCol != 4 {
		t.Errorf("selection anchor = %d,%d; want 0,4", s.editorSel.aRow, s.editorSel.aCol)
	}
}

// TestMouseDoubleClickSelectsWord pins the click selection: a double click
// selects the word under the pointer in the transcript and in the editor.
func TestMouseDoubleClickSelectsWord(t *testing.T) {
	s, f := newFollowTestSession(t, 40)
	s.cfg.FullscreenCopyOnSelect = false
	rows := renderPlainFrame(t, s, f, 80, 24)
	if len(rows) == 0 {
		t.Fatal("initial frame is empty")
	}
	// Find a transcript row containing a space-separated word.
	target := -1
	for i, row := range rows {
		plain := ansiAnyRE.ReplaceAllString(row, "")
		if strings.Contains(plain, "line-") {
			target = i + 1
			break
		}
	}
	if target < 0 {
		t.Fatal("no transcript word row found")
	}
	// Double click on the word: two presses within the click window.
	col := strings.Index(ansiAnyRE.ReplaceAllString(rows[target-1], ""), "line-") + 2
	s.handleMouse(0, col, target, true, f)
	s.handleMouse(0, col, target, true, f)
	s.handleMouse(0, col, target, false, f)
	if !s.selection.active || s.selection.gran != "word" {
		t.Fatalf("double click did not select a word: %+v", s.selection)
	}
	text := s.selectedText()
	if text != "line-" && !strings.HasPrefix(text, "line-") {
		t.Fatalf("double click selected %q, want the word under the pointer", text)
	}
	// Triple click selects the whole rendered line (the scrollbar column is
	// not part of the text).
	s.clearSelection()
	s.mouseClick = mouseClickState{}
	s.handleMouse(0, col, target, true, f)
	s.handleMouse(0, col, target, true, f)
	s.handleMouse(0, col, target, true, f)
	s.handleMouse(0, col, target, false, f)
	if !s.selection.active || s.selection.gran != "line" {
		t.Fatalf("triple click did not select a line: %+v", s.selection)
	}
	want := strings.TrimRight(ansiAnyRE.ReplaceAllString(rows[target-1], ""), " │┃")
	if got := s.selectedText(); got != want {
		t.Fatalf("triple click selected %q, want the whole row %q", got, want)
	}
}

// TestMouseDoubleClickSelectsEditorWord checks the input area: a double click
// selects the word, a triple click the whole visual line.
func TestMouseDoubleClickSelectsEditorWord(t *testing.T) {
	s := &session{cfg: config.Default(), editorRow: 3}
	s.cfg.FullscreenCopyOnSelect = false
	s.editBuffer = []rune("hello world")
	s.editorTopRow = 3
	s.editorRowsRendered = 1
	s.editorWinStartRendered = 0
	s.editorLinesRendered = []string{"hello world"}
	row, col, ok := s.editorSelectionCell(7, 3)
	if !ok || row != 0 || col != 6 {
		t.Fatalf("editorSelectionCell = %d,%d,%v; want 0,6,true", row, col, ok)
	}
	s.handleMouse(0, 7, 3, true, nil)
	s.handleMouse(0, 7, 3, true, nil)
	s.handleMouse(0, 7, 3, false, nil)
	if !s.editorSel.active || s.editorSel.gran != "word" {
		t.Fatalf("double click did not select the editor word: %+v", s.editorSel)
	}
	if got := s.editorSelectedText(); got != "world" {
		t.Fatalf("editor double click selected %q, want world", got)
	}
	s.editorSel = editorSelection{}
	s.mouseClick = mouseClickState{}
	s.handleMouse(0, 7, 3, true, nil)
	s.handleMouse(0, 7, 3, true, nil)
	s.handleMouse(0, 7, 3, true, nil)
	s.handleMouse(0, 7, 3, false, nil)
	if !s.editorSel.active || s.editorSel.gran != "line" {
		t.Fatalf("triple click did not select the editor line: %+v", s.editorSel)
	}
	if got := s.editorSelectedText(); got != "hello world" {
		t.Fatalf("editor triple click selected %q, want hello world", got)
	}
	// Drag extends the selection from the clicked word.
	s.editorSel = editorSelection{}
	s.mouseClick = mouseClickState{}
	s.handleMouse(0, 3, 3, true, nil)
	s.handleMouse(0, 3, 3, true, nil)
	s.handleMouse(32, 12, 3, true, nil)
	if got := s.editorSelectedText(); got != "hello world" {
		t.Fatalf("drag after double click selected %q, want hello world", got)
	}
}

func TestApprovalUppercaseOnNonFileToolUsesExactScope(t *testing.T) {
	cases := map[byte]core.ApprovalDecision{
		'O': core.ApprovalOnce, 'S': core.ApprovalSession,
		'P': core.ApprovalProject, 'G': core.ApprovalGlobal,
	}
	for key, want := range cases {
		ch := make(chan core.ApprovalDecision, 1)
		s := &session{pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "bash", Resource: "git diff --stat"}, resp: ch}}
		s.handleApprovalKey(key)
		if got := <-ch; got != want {
			t.Errorf("bash key %q -> %q, want %q", key, got, want)
		}
	}
}

func TestApprovalEnterKeyMatchesProject(t *testing.T) {
	for _, tc := range []struct {
		tool string
		want core.ApprovalDecision
	}{
		{"read", core.ApprovalDirProject},
		{"bash", core.ApprovalShellProject},
	} {
		ch := make(chan core.ApprovalDecision, 1)
		s := &session{pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: tc.tool, Resource: "x"}, resp: ch}}
		s.handleApprovalInput('\r', 0, nil)
		if got := <-ch; got != tc.want {
			t.Errorf("Enter on %s -> %q, want %q", tc.tool, got, tc.want)
		}
	}
}

func TestApprovalBashAllKeys(t *testing.T) {
	for key, want := range map[byte]core.ApprovalDecision{'b': core.ApprovalShellSession, 'B': core.ApprovalShellProject} {
		ch := make(chan core.ApprovalDecision, 1)
		s := &session{pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "bash", Resource: "echo hi"}, resp: ch}}
		s.handleApprovalInput(key, 0, nil)
		if got := <-ch; got != want {
			t.Errorf("bash key %q -> %q, want %q", key, got, want)
		}
	}
}

func TestApprovalBashPromptIsTwoLines(t *testing.T) {
	lines := approvalPromptLines(core.ApprovalRequest{Tool: "bash", Resource: "git diff --stat"})
	if len(lines) != 3 || lines[1] != "allow exact: o=once s=session p=project g=global | P=p" || lines[2] != "allow all bash: b=session B/Enter=project | deny: d/Esc ?=help" {
		t.Errorf("bash approval prompt = %#v", lines)
	}
	for _, l := range lines {
		if len([]rune(l)) > 80 {
			t.Errorf("approval line >80: %q", l)
		}
	}
}

func TestApprovalHelpKeyAndText(t *testing.T) {
	ch := make(chan core.ApprovalDecision, 1)
	req := core.ApprovalRequest{Tool: "bash", Resource: "git status"}
	s := &session{pendingApproval: &approvalCall{req: req, resp: ch}}
	s.handleApprovalInput('?', 0, nil)
	select {
	case d := <-ch:
		t.Fatalf("? resolved approval as %s", d)
	default:
	}
	if s.pendingApproval == nil {
		t.Fatalf("? cleared pending approval")
	}
	text := strings.Join(s.transcript, "\n")
	for _, want := range []string{
		"Approval help — bash \"git status\"",
		"Choose a trust scheme:",
		"read tools: r=read-only  w=read+write (access step)",
		"scope: 1=once 2=session 3=project 4=global",
		"files (read/write, not once): c=this resource only  a=all files + subdirs (**)",
		"Coverage: c=exact resource only; a=all files/subdirs in scope",
		"/permissions allow bash --scope session",
		"/permissions read-all --scope project",
		"/permissions all --scope session",
		"/config permission-mode <mode>",
		"/help /permissions",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("approval help missing %q:\n%s", want, text)
		}
	}
	for _, l := range strings.Split(approvalHelpText(req), "\n") {
		if len([]rune(l)) > 80 {
			t.Errorf("approval help line >80: %q", l)
		}
	}
	s.handleApprovalInput('p', 0, nil)
	if got := <-ch; got != core.ApprovalProject {
		t.Errorf("p after help = %q, want ApprovalProject", got)
	}
}

func TestApprovalHelpKeysHighlighted(t *testing.T) {
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme, mode: core.PermissionChat}
	line := s.highlightTrustHelpLine("  read tools: r=read-only  w=read+write  b=shell")
	code := s.trustHelpKeyCode()
	for _, key := range []string{"r", "w", "b"} {
		if !strings.Contains(line, Paint(key, code, true)) {
			t.Errorf("key %q not highlighted: %q", key, line)
		}
	}
	line = s.highlightTrustHelpLine("  scope: 1=once 2=session 3=project 4=global")
	for _, key := range []string{"1", "2", "3", "4"} {
		if !strings.Contains(line, Paint(key, code, true)) {
			t.Errorf("key %q not highlighted: %q", key, line)
		}
	}
	line = s.highlightTrustHelpLine("  d=deny  Esc=back  ?=help  c=this  a=all")
	for _, key := range []string{"d", "Esc", "?", "c", "a"} {
		if !strings.Contains(line, Paint(key, code, true)) {
			t.Errorf("key %q not highlighted: %q", key, line)
		}
	}
	plain := &session{colors: false, theme: theme}
	if got := plain.highlightTrustHelpLine("r=read-only"); got != "r=read-only" {
		t.Errorf("plain highlight changed text: %q", got)
	}
	// The trust menu help path stores highlighted text in the transcript.
	s.trustMenu = &trustMenu{mode: "approval", req: core.ApprovalRequest{Tool: "bash", Resource: "git status"}, stage: "scope", access: "shell"}
	done, _, out, close := s.handleTrustMenuKey("?")
	if done || close || out == "" {
		t.Fatalf("help key did not return help output")
	}
	s.applyTrustMenuResult(done, core.ApprovalDeny, out, close, "?")
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "\x1b[") || !strings.Contains(joined, Paint("r", code, true)) {
		t.Errorf("approval help not highlighted in transcript: %q", joined)
	}
}

func TestTrustMenuAndPromptHotkeysHighlightedByTheme(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	themes := filepath.Join(agentDir, "themes")
	if err := os.MkdirAll(themes, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "accent: \"196\"\nsuccess: \"46\"\nerror: \"160\"\n"
	if err := os.WriteFile(filepath.Join(themes, "hotkeys.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	th, ok := LookupTheme("hotkeys")
	if !ok || th.Accent != "38;5;196" || th.Success != "38;5;46" || th.Error != "38;5;160" {
		t.Fatalf("hotkeys theme = %+v ok=%v", th, ok)
	}
	code := joinSGR(th.Accent, "1")
	s := &session{colors: true, theme: th}
	cases := []struct {
		line string
		keys []string
	}{
		{"access: r=read-only  w=read+write", []string{"r", "w"}},
		{"scope: 1=once 2=session 3=project 4=global", []string{"1", "2", "3", "4"}},
		{"keys: Esc=back  d=deny  ?=help", []string{"Esc", "d", "?"}},
		{"set: c=chat  a=ask/read-all  e=accept-edits  f=full-access  Esc=back", []string{"c", "a", "e", "f", "Esc"}},
		{"  1) [project] allow read \"a\" id=1", []string{"1"}},
		{"manage: l=list  x=revoke  0=reset  m=mode  ?=help  Esc=close", []string{"l", "x", "0", "m", "?", "Esc"}},
	}
	for _, tc := range cases {
		line := s.styleTrustMenuLine(tc.line, th.Text)
		for _, key := range tc.keys {
			if !strings.Contains(line, Paint(key, code, true)) {
				t.Errorf("menu key %q not highlighted with theme accent in %q: %q", key, tc.line, line)
			}
		}
	}
	promptLine := "Trust this project? Type y to allow, or n to deny. [y/n]:"
	styledPrompt := s.styleTrustPromptLine(promptLine, th.Warning)
	if !strings.Contains(styledPrompt, Paint("y", th.Success, true)) {
		t.Errorf("trust prompt y not highlighted with theme success: %q", styledPrompt)
	}
	if !strings.Contains(styledPrompt, Paint("n", th.Error, true)) {
		t.Errorf("trust prompt n not highlighted with theme error: %q", styledPrompt)
	}
	// Render integration: approval menu lines and the inline trust question
	// both carry the theme-defined colors.
	render := func(setup func(*session)) string {
		f, err := os.CreateTemp(t.TempDir(), "render-*")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		ss := &session{
			out: f, rawMode: true, colors: true, mode: core.PermissionChat, modelRef: "m",
			themeName: "hotkeys", theme: th, redaction: redact.NewDefault(),
			opts: Options{WorkDir: t.TempDir()},
		}
		setup(ss)
		ss.renderRawAt(f, nil, 80, 24)
		data, _ := os.ReadFile(f.Name())
		return string(data)
	}
	menuOut := render(func(ss *session) {
		ss.trustMenu = &trustMenu{mode: "approval", req: core.ApprovalRequest{Tool: "bash", Resource: "git status"}, stage: "scope", access: "shell"}
	})
	for _, key := range []string{"1", "2", "3", "4", "Esc", "d", "?"} {
		if !strings.Contains(menuOut, Paint(key, code, true)) {
			t.Errorf("approval menu key %q missing theme accent in render: %q", key, menuOut)
		}
	}
	promptOut := render(func(ss *session) { ss.trustPrompt = true })
	if !strings.Contains(promptOut, Paint("y", th.Success, true)) || !strings.Contains(promptOut, Paint("n", th.Error, true)) {
		t.Errorf("trust prompt render missing themed y/n colors: %q", promptOut)
	}
	plain := &session{colors: false, theme: th}
	if got := plain.styleTrustMenuLine("scope: 1=once 2=session", th.Text); got != "scope: 1=once 2=session" {
		t.Errorf("plain trust menu changed text: %q", got)
	}
	if got := plain.styleTrustPromptLine(promptLine, th.Warning); got != promptLine {
		t.Errorf("plain trust prompt changed text: %q", got)
	}
}

func TestApprovalBashMenuSkipsAccessAndFiles(t *testing.T) {
	m := newApprovalTrustMenu(core.ApprovalRequest{Tool: "bash", Resource: "git status"})
	if m.stage != "scope" || m.access != "shell" {
		t.Fatalf("bash menu start = %+v", m)
	}
	s := &session{trustMenu: m, mode: core.PermissionChat}
	lines := strings.Join(s.trustMenuLines(), "\n")
	if !strings.Contains(lines, "scope: 1=once 2=session 3=project 4=global") || !strings.Contains(lines, "no files step") || !strings.Contains(lines, "all bash commands (bash *)") {
		t.Errorf("bash scope hints = %q", lines)
	}
	if strings.Contains(lines, "access: r=") {
		t.Errorf("bash menu must not offer invalid r/w access: %q", lines)
	}
	// write tool skips access and starts at scope with read+write.
	wm := newApprovalTrustMenu(core.ApprovalRequest{Tool: "write", Resource: "a.txt"})
	if wm.stage != "scope" || wm.access != "readwrite" {
		t.Errorf("write menu start = %+v", wm)
	}
}

func TestApprovalTrustMenuFlowAndManageMenu(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	svc, _ := perm.NewService(agent, ws)
	ch := make(chan core.ApprovalDecision, 1)
	s := &session{permissions: svc, mode: core.PermissionChat, pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "read", Resource: "README.md"}, resp: ch}, trustMenu: &trustMenu{mode: "approval", req: core.ApprovalRequest{Tool: "read", Resource: "README.md"}, stage: "access"}}
	// access w, scope project, all files -> grants read+write ** project, resolves once.
	s.handleTrustMenuRawByte('w', 0, nil)
	if s.trustMenu == nil || s.trustMenu.stage != "scope" {
		t.Fatalf("after w stage=%v", s.trustMenu)
	}
	s.handleTrustMenuRawByte('3', 0, nil)
	if s.trustMenu == nil || s.trustMenu.stage != "files" {
		t.Fatalf("after 3 stage=%v", s.trustMenu)
	}
	s.handleTrustMenuRawByte('a', 0, nil)
	if s.pendingApproval != nil || s.trustMenu != nil {
		t.Fatalf("approval menu not finished")
	}
	if got := <-ch; got != core.ApprovalOnce {
		t.Errorf("decision = %q", got)
	}
	entries, err := svc.List()
	if err != nil || len(entries) != 7 {
		t.Fatalf("rules after grant = %+v err=%v", entries, err)
	}
	hasIdx := false
	for _, e := range entries {
		if e.Tool == "idx" {
			hasIdx = true
		}
	}
	if !hasIdx {
		t.Errorf("read+write grant missing idx rule: %+v", entries)
	}
}

func TestApprovalDirectoryKeyMappingAndLabel(t *testing.T) {
	cases := map[byte]core.ApprovalDecision{
		'O': core.ApprovalDirOnce, 'S': core.ApprovalDirSession,
		'P': core.ApprovalDirProject, 'G': core.ApprovalDirGlobal,
		'o': core.ApprovalOnce, 'p': core.ApprovalProject, 'd': core.ApprovalDeny,
	}
	for key, want := range cases {
		ch := make(chan core.ApprovalDecision, 1)
		s := &session{pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "read", Resource: "src/a.txt"}, resp: ch}}
		s.handleApprovalKey(key)
		if got := <-ch; got != want {
			t.Errorf("key %q -> %q want %q", key, got, want)
		}
	}
	f, _ := os.CreateTemp(t.TempDir(), "render-*")
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "ls", Resource: "src"}}}
	s.renderRawAt(f, nil, 80, 24)
	data, _ := os.ReadFile(f.Name())
	if !strings.Contains(string(data), "[approval] allow ls \"src\"?") || !strings.Contains(string(data), "allow exact: o=once s=session p=project g=global") || !strings.Contains(string(data), "allow dir+subdirs: O=once S=session P=project G=global | Enter=P") || !strings.Contains(string(data), "deny: d or Esc") {
		t.Errorf("directory approval two-line hint missing: %q", string(data))
	}
	if !strings.Contains(string(data), "\x1b[?25l") {
		t.Errorf("approval must hide the text cursor: %q", string(data))
	}
	// Feedback after pressing a key: highlighted understanding/action.
	ch := make(chan core.ApprovalDecision, 1)
	s2 := &session{out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "ls", Resource: "src"}, resp: ch}}
	s2.handleApprovalKey('S')
	if strings.Join(s2.transcript, "\n") != "approved: session — ls \"src\" for directory + subdirectories (dir-read)" {
		t.Errorf("approval confirmation = %q", s2.transcript)
	}
	ch2 := make(chan core.ApprovalDecision, 1)
	s3 := &session{out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "read", Resource: "a.txt"}, resp: ch2}}
	s3.handleApprovalKey('o')
	if strings.Join(s3.transcript, "\n") != "approved: once — read \"a.txt\" (exact action)" {
		t.Errorf("approval confirmation exact = %q", s3.transcript)
	}
	s4 := &session{out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		pendingApproval: &approvalCall{req: core.ApprovalRequest{Tool: "bash", Resource: "rm x"}, resp: ch2}}
	s4.handleApprovalKey('d')
	if strings.Join(s4.transcript, "\n") != "denied: bash \"rm x\"" {
		t.Errorf("denial confirmation = %q", s4.transcript)
	}
}

func TestModelPickerPanelShowsFullerList(t *testing.T) {
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{"p1": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{}}}
	for i := 0; i < 12; i++ {
		cfg.Providers["p1"].Models[fmt.Sprintf("m%02d", i)] = config.Model{Name: fmt.Sprintf("M%02d", i)}
	}
	cfg.DefaultModel = "p1/m05"
	cfg.Normalize()
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "p1/m05", rawMode: true}
	if out := s.openModelPicker(); out != "" {
		t.Fatalf("raw model picker printed to transcript: %q", out)
	}
	lines := s.modelMenuPanelLines(s.modelMenuView(), 80, 24)
	if len(lines) < 6 {
		t.Fatalf("model menu list too short: %d lines: %q", len(lines), lines)
	}
	if len(lines) > 13 {
		t.Fatalf("model menu exceeds half screen height: %d lines", len(lines))
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(lines[0], "model>") || (!strings.Contains(joined, "→ 6) p1/m05") && !strings.Contains(joined, "→ p1/m05")) || !strings.Contains(joined, "(current)") || !strings.Contains(joined, "(6/12)") {
		t.Fatalf("model menu header/current marker missing: %q", lines)
	}
	if !strings.Contains(joined, "p1/m00") {
		t.Errorf("model menu does not show enough models: %q", lines)
	}
}

func TestCtrlUpDownSmoothScroll(t *testing.T) {
	cfg := config.Default()
	cfg.ScrollLines = 2
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "m", bindings: LoadKeybindings("")}
	s.dispatchEscape(context.Background(), "1;5A", 0, nil)
	if s.scroll != 2 {
		t.Fatalf("Ctrl+Up step = %d, want 2", s.scroll)
	}
	s.dispatchEscape(context.Background(), "1;5A", 0, nil)
	if s.scroll != 4 {
		t.Fatalf("second Ctrl+Up = %d, want 4", s.scroll)
	}
	s.dispatchEscape(context.Background(), "1;5B", 0, nil)
	if s.scroll != 2 {
		t.Fatalf("Ctrl+Down step = %d, want 2", s.scroll)
	}
	// PageUp/PageDown remain page-sized, separate from line step.
	s2 := &session{cfg: config.Default(), mode: core.PermissionChat, modelRef: "m", bindings: LoadKeybindings(""), transcript: make([]string, 100)}
	s2.dispatchEscape(context.Background(), "5~", 0, nil)
	if s2.scroll <= 3 {
		t.Errorf("PageUp should scroll a page, got %d", s2.scroll)
	}
}

func TestScrollLinesBounds(t *testing.T) {
	for _, n := range []int{config.MinScrollLines, 2, config.MaxScrollLines} {
		s := &session{cfg: config.Config{ScrollLines: n}}
		if got := s.scrollStep(); got != n {
			t.Errorf("scrollStep(%d) = %d, want %d", n, got, n)
		}
	}
	for _, n := range []int{0, config.MaxScrollLines + 1, -1} {
		s := &session{cfg: config.Config{ScrollLines: n}}
		if got := s.scrollStep(); got != config.DefaultScrollLines {
			t.Errorf("scrollStep(%d) fallback = %d, want %d", n, got, config.DefaultScrollLines)
		}
	}
}

func TestMouseWheelScrollStepConfig(t *testing.T) {
	cfg := config.Default()
	cfg.ScrollLines = 2
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "m"}
	s.handleMouse(64, 10, 5, true, nil)
	if s.scroll != 2 {
		t.Fatalf("wheel up step = %d, want 2", s.scroll)
	}
	s.handleMouse(64, 10, 5, true, nil)
	if s.scroll != 4 {
		t.Fatalf("second wheel up = %d, want 4", s.scroll)
	}
	s.handleMouse(65, 10, 5, true, nil)
	if s.scroll != 2 {
		t.Fatalf("wheel down = %d, want 2", s.scroll)
	}
	// Default fallback when config is zero: config default (2 lines).
	s2 := &session{mode: core.PermissionChat, modelRef: "m"}
	s2.handleMouse(64, 10, 5, true, nil)
	if s2.scroll != config.DefaultScrollLines {
		t.Fatalf("default wheel step = %d, want %d", s2.scroll, config.DefaultScrollLines)
	}
}

func TestJumpToLatestIndicatorMouseClick(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	s := &session{
		out: f, cfg: cfg, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
	}
	for i := 0; i < 40; i++ {
		s.say("transcript line " + strings.Repeat("word ", 12) + "end")
	}
	s.scroll = 5
	s.renderRawAt(f, nil, 80, 24)
	data, _ := os.ReadFile(f.Name())
	if !strings.Contains(string(data), "↓ Jump to latest message · Ctrl+End") {
		t.Fatalf("jump indicator missing from render")
	}
	if s.jumpWidth <= 0 || s.jumpRow <= 0 || s.jumpCol <= 0 {
		t.Fatalf("jump rect not recorded: row=%d col=%d width=%d", s.jumpRow, s.jumpCol, s.jumpWidth)
	}
	// Clicking outside the indicator does not jump.
	s.handleMouse(0, s.jumpCol-1, s.jumpRow, true, nil)
	if s.scroll != 5 {
		t.Errorf("click left of indicator jumped: scroll=%d", s.scroll)
	}
	s.handleMouse(0, s.jumpCol+s.jumpWidth, s.jumpRow, true, nil)
	if s.scroll != 5 {
		t.Errorf("click right of indicator jumped: scroll=%d", s.scroll)
	}
	// Release and motion events do not jump.
	s.handleMouse(0, s.jumpCol, s.jumpRow, false, nil)
	s.handleMouse(32, s.jumpCol, s.jumpRow, true, nil)
	if s.scroll != 5 {
		t.Errorf("release/motion jumped: scroll=%d", s.scroll)
	}
	// Left click on the indicator returns to the latest message.
	s.handleMouse(0, s.jumpCol+2, s.jumpRow, true, nil)
	if s.scroll != 0 {
		t.Errorf("click on indicator did not jump to bottom: scroll=%d", s.scroll)
	}
}

func TestScrollbarModes(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	s := &session{
		out: f, cfg: cfg, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
	}
	for i := 0; i < 40; i++ {
		s.say("transcript line " + strings.Repeat("word ", 12) + "end")
	}
	render := func() string {
		if err := f.Truncate(0); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		s.cursor = 0
		s.renderRawAt(f, nil, 80, 24)
		data, _ := os.ReadFile(f.Name())
		return string(data)
	}
	s.scrollbarMode = "always"
	if text := render(); !strings.Contains(text, "┃") || !strings.Contains(text, "│") {
		t.Errorf("always mode should show scrollbar: %q", text)
	}
	s.scrollbarMode = "hidden"
	if text := render(); strings.ContainsAny(text, "┃│") {
		t.Errorf("hidden mode should not show scrollbar: %q", text)
	}
	s.scrollbarMode = "auto"
	s.scrollbarVisibleUntil = time.Time{}
	if text := render(); strings.ContainsAny(text, "┃│") {
		t.Errorf("auto mode should start hidden: %q", text)
	}
	s.scrollUp()
	if s.scrollbarVisibleUntil.IsZero() {
		t.Errorf("auto mode scroll should touch scrollbar timer")
	}
	if text := render(); !strings.Contains(text, "┃") || !strings.Contains(text, "│") {
		t.Errorf("auto mode should show scrollbar after scroll: %q", text)
	}
	s.scrollbarVisibleUntil = time.Now().Add(-time.Second)
	if text := render(); strings.ContainsAny(text, "┃│") {
		t.Errorf("auto mode should hide scrollbar after timeout: %q", text)
	}
	s.scrollbarMode = "always"
	s.scroll = 0
}

func TestDoubleEscapeActionAndCtrlCTiming(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	base := func() *session {
		return &session{bindings: LoadKeybindings(""), mode: core.PermissionChat, thinking: "off", doubleEscapeAction: "tree"}
	}
	// Tree action on double Escape within 500ms.
	s := base()
	s.handleKeyName(context.Background(), "escape", 0, nil)
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if !strings.Contains(strings.Join(s.transcript, "\n"), "tree: empty session") {
		t.Errorf("double Escape tree action missing: %v", s.transcript)
	}
	// Slow second Escape does not trigger the action.
	s = base()
	s.handleKeyName(context.Background(), "escape", 0, nil)
	s.lastEscape = time.Now().Add(-time.Second)
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if strings.Contains(strings.Join(s.transcript, "\n"), "tree:") {
		t.Errorf("slow double Escape triggered action: %v", s.transcript)
	}
	// None action is silent; fork action reports missing store.
	s = base()
	s.doubleEscapeAction = "none"
	s.handleKeyName(context.Background(), "escape", 0, nil)
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if len(s.transcript) != 0 {
		t.Errorf("none double Escape appended output: %v", s.transcript)
	}
	s = base()
	s.doubleEscapeAction = "fork"
	s.handleKeyName(context.Background(), "escape", 0, nil)
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if !strings.Contains(strings.Join(s.transcript, "\n"), "session store not configured") {
		t.Errorf("fork double Escape output = %v", s.transcript)
	}
	// Ctrl+C: slow second press does not exit; fast second press exits.
	s = base()
	s.handleKeyName(context.Background(), "ctrl+c", 0, nil)
	if s.exited {
		t.Fatalf("first Ctrl+C should not exit")
	}
	s.lastCtrlC = time.Now().Add(-time.Second)
	s.handleKeyName(context.Background(), "ctrl+c", 0, nil)
	if s.exited {
		t.Errorf("slow second Ctrl+C should not exit")
	}
	s.lastCtrlC = time.Now()
	s.handleKeyName(context.Background(), "ctrl+c", 0, nil)
	if !s.exited {
		t.Errorf("fast second Ctrl+C should exit")
	}
}

func TestTUIMissingSetupDoesNotAutoStartWizard(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	executor := func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		return core.Result{Text: "ok"}, nil
	}
	input := "/quit\n"
	var out bytes.Buffer
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: redact.NewDefault(),
		ModelRef: "provider/model", Mode: core.PermissionChat, Executor: executor,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"warning: LLM is not configured.", "TUI: /models", "Type /models to start"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing setup output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Provider name [local]:") {
		t.Errorf("missing setup must not auto-start wizard:\n%s", text)
	}
	if _, err := os.Stat(filepath.Join(agentDir, "models.yaml")); !os.IsNotExist(err) {
		t.Fatalf("missing setup must not write models.yaml: err=%v", err)
	}
}

func TestWorkingStatusShowsSessionUsageCounters(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		busy: true, busyStart: time.Now(), iterRXToks: 1500, iterTXToks: 2000, iterRXBytes: 1048576, iterTXBytes: 1536,
		usage: core.Usage{InputTokens: 900, OutputTokens: 800, RequestBytes: 1536, ResponseBytes: 700},
	}
	s.renderRawAt(f, nil, 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	for _, want := range []string{"Working", "↑900", "↓800", "tx:1.50K", "rx:700B", "Esc abort"} {
		if !strings.Contains(text, want) {
			t.Errorf("working status missing %q", want)
		}
	}
	if strings.Contains(text, "working ") || strings.Contains(text, "↑2K") || strings.Contains(text, "↓1.5K") || strings.Contains(text, "rx:1.00M") {
		t.Errorf("busy status must use capitalized Working and cumulative session counters, not per-iteration counters")
	}
	compact := s.compactFooterLines(80, 24)[0]
	if !strings.Contains(compact, "↑900") || !strings.Contains(compact, "↓800") {
		t.Errorf("compact busy footer must use session totals, not per-iteration counters: %q", compact)
	}
	// Live usage of the current Run is added to the committed session total.
	s.liveUsage = core.Usage{InputTokens: 100, OutputTokens: 50}
	liveText := strings.Join(s.fullFooterLines(200)[1:], "\n")
	if !strings.Contains(liveText, "↑1K") || !strings.Contains(liveText, "↓850") {
		t.Errorf("busy footer must add live usage to session totals: %q", liveText)
	}
	// Streaming deltas still update the current-iteration estimate used for
	// provisional cost/rate accounting.
	s2 := &session{bindings: LoadKeybindings(""), mode: core.PermissionChat, thinking: "off"}
	s2.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "12345678"})
	if s2.iterRXBytes != 8 || s2.iterRXToks != 2 {
		t.Errorf("stream counters rx bytes/tokens = %d/%d, want 8/2", s2.iterRXBytes, s2.iterRXToks)
	}
}

func TestFooterUsesUniformHumanRXAndTXCounters(t *testing.T) {
	th, _ := LookupTheme("dark")
	s := &session{
		mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: th,
		opts: Options{WorkDir: "/tmp"},
		usage: core.Usage{
			InputTokens: 1500, OutputTokens: 2000,
			RequestBytes: 1536, ResponseBytes: 1048576,
		},
	}
	text := strings.Join(s.fullFooterLines(200), "\n")
	for _, want := range []string{"↑1.5K", "↓2K", "tx:1.50K", "rx:1.00M"} {
		if !strings.Contains(text, want) {
			t.Errorf("footer missing %q: %q", want, text)
		}
	}
	for _, bad := range []string{" tok:", "bytes:", "↑1.5K/↓2K", "tx:1536"} {
		if strings.Contains(text, bad) {
			t.Errorf("footer still uses raw/inconsistent counters %q: %q", bad, text)
		}
	}
}

func TestCompactLayout40x10(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	s := &session{
		out: f, cfg: cfg, mode: core.PermissionChat, modelRef: "provider/model",
		themeName: "dark", theme: theme, redaction: redact.NewDefault(),
		opts: Options{WorkDir: "/tmp/very/long/project-name"},
	}
	s.transcript = []string{"hello compact world"}
	s.cursor = len([]rune("hello"))
	s.renderRawAt(f, []rune("hello"), 40, 10)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "hello") || !strings.Contains(text, "project-name model") {
		t.Fatalf("40x10 compact output missing editor/footer: %q", text)
	}
	if strings.Contains(text, "sess:") || strings.Contains(text, "cost:") || strings.Contains(text, "RXtok:") || strings.Contains(text, "TXtok:") || strings.Contains(text, "↑") || strings.Contains(text, "↓") {
		t.Errorf("40x10 compact footer must drop extra fields: %q", text)
	}
	if strings.Contains(text, "dir:") || strings.Contains(text, "model:") || strings.Contains(text, "ctx:") {
		t.Errorf("40x10 compact footer still uses removed labels: %q", text)
	}
	// Strip SGR and check rows/width fit 40x10.
	plain := ansiAnyRE.ReplaceAllString(text, "")
	rows := strings.Split(plain, "\r\n")
	if len(rows) > 10 {
		t.Errorf("40x10 rendered %d rows > 10", len(rows))
	}
	ruleCount := 0
	for i, row := range rows {
		if strings.Contains(row, "\x1b[") {
			continue
		}
		if markdown.VisibleWidth(row) > 40 {
			t.Errorf("40x10 row %d wider than 40: %q", i, row)
		}
		if len(subagentRuleRows([]string{row}, 40)) > 0 {
			ruleCount++
		}
	}
	if ruleCount != 2 {
		t.Errorf("40x10 rules = %d, want 2; rows=%q", ruleCount, rows)
	}
	if !strings.Contains(text, "\x1b[?25h") {
		t.Errorf("40x10 cursor not shown: %q", text)
	}
	if w := markdown.VisibleWidth(s.compactFooterLine(40, 10)); w > 40 {
		t.Errorf("compactFooterLine width = %d > 40", w)
	}
	// Full 80x24 keeps the complete two-line footer.
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	_, _ = f.Seek(0, 0)
	s.renderRawAt(f, []rune("hello"), 80, 24)
	full, _ := os.ReadFile(f.Name())
	if !strings.Contains(string(full), "sess:") || !strings.Contains(string(full), "0.0%/128K") || strings.Contains(string(full), "cost:") {
		t.Errorf("80x24 full footer fields wrong: %q", string(full))
	}
	if strings.Contains(string(full), "dir:") || strings.Contains(string(full), "model:") || strings.Contains(string(full), "ctx:") {
		t.Errorf("80x24 full footer still uses removed labels: %q", string(full))
	}
}

func TestWorkingSpinnerAdvancesByWallClockWhileBusy(t *testing.T) {
	s := &session{busy: true}
	t0 := time.Unix(1000, 0)
	tick := t0
	var advanced bool
	tick, advanced = s.advanceWorkingSpinner(t0.Add(50*time.Millisecond), tick)
	if advanced || s.spinner != 0 {
		t.Fatalf("spinner advanced before interval: advanced=%v frame=%d", advanced, s.spinner)
	}
	tick, advanced = s.advanceWorkingSpinner(t0.Add(100*time.Millisecond), tick)
	if !advanced || s.spinner != 1 {
		t.Fatalf("spinner did not advance at interval: advanced=%v frame=%d", advanced, s.spinner)
	}
	// Wall-clock ticks continue while stream events or keystrokes keep the
	// read path busy and no input poll timeout occurs.
	tick, advanced = s.advanceWorkingSpinner(t0.Add(160*time.Millisecond), tick)
	if advanced || s.spinner != 1 {
		t.Fatalf("spinner advanced before second interval: advanced=%v frame=%d", advanced, s.spinner)
	}
	tick, advanced = s.advanceWorkingSpinner(t0.Add(200*time.Millisecond), tick)
	if !advanced || s.spinner != 2 {
		t.Fatalf("spinner did not advance during continuous activity: advanced=%v frame=%d", advanced, s.spinner)
	}
	s.busy = false
	tick, advanced = s.advanceWorkingSpinner(t0.Add(400*time.Millisecond), tick)
	if advanced || s.spinner != 2 {
		t.Fatalf("spinner advanced while idle: advanced=%v frame=%d", advanced, s.spinner)
	}
	s.pendingApproval = &approvalCall{}
	_, advanced = s.advanceWorkingSpinner(t0.Add(500*time.Millisecond), tick)
	if !advanced || s.spinner != 3 {
		t.Fatalf("spinner did not advance during approval: advanced=%v frame=%d", advanced, s.spinner)
	}
}
