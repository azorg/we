// File: "tui_test.go"

package tui

import (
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
	"github.com/azorg/we/internal/redact"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/trust"
)

func TestLineModePermissionsModeAndRedactionCommands(t *testing.T) {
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
		"/permissions revoke bash",
		"/permissions list",
		"/mode full-access",
		"/full-access",
		"/redaction status",
		"/redaction preview mail alice@example.com",
		"/model local/llama3.1",
		"/redaction off",
		"/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err = New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      cfg,
		Permissions: svc,
		Redaction:   engine,
		ModelRef:    "opencode-go/deepseek-v4.1-flash",
		Mode:        core.PermissionChat,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"Commands:", "rule added: [project] allow read \"README.md\"",
		"allow read \"README.md\"", "rules removed: 1",
		"warning: full-access granted", "mode: full-access",
		"redaction: enabled", "__WE_", "model: local/llama3.1",
		"warning: redaction disabled",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "alice@example.com") {
		t.Errorf("redaction preview leaked email:\n%s", text)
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
	executor := func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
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
	input := "hello world\no\n/quit\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      config.Default(),
		Permissions: svc,
		Redaction:   redact.NewDefault(),
		ModelRef:    "m",
		Mode:        core.PermissionChat,
		Executor:    executor,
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
	if !strings.Contains(out.String(), "reply text") || !strings.Contains(out.String(), "[approval]") {
		t.Errorf("output = %q", out.String())
	}
}

func TestLineModeApprovalGlobalOption(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	var decision core.ApprovalDecision
	executor := func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		d, err := approver.Approve(ctx, core.ApprovalRequest{Tool: "read", Resource: "README.md"})
		decision = d
		return core.Result{Text: "ok"}, err
	}
	input := "hello\ng\n/quit\n"
	var out bytes.Buffer
	if err := New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      config.Default(),
		Permissions: svc,
		Redaction:   redact.NewDefault(),
		ModelRef:    "m",
		Mode:        core.PermissionChat,
		Executor:    executor,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if decision != core.ApprovalGlobal {
		t.Errorf("decision = %q, want global", decision)
	}
	if !strings.Contains(out.String(), "[g]lobal") {
		t.Errorf("approval prompt missing global option: %q", out.String())
	}
}

func TestRawRenderShowsCursorAtEditor(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	theme, _ := LookupTheme("dark")
	s := &session{
		out:        f,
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
	if !strings.Contains(text, "\x1b[22;6H") {
		t.Errorf("raw render does not position cursor at editor end: %q", text)
	}
	if !strings.Contains(text, "─") {
		t.Errorf("raw render missing Unicode separator: %q", text)
	}
	if strings.Contains(text, "we 0.") {
		t.Errorf("version should not be kept in raw header: %q", text)
	}
	if !strings.Contains(text, "dir:/tmp") || !strings.Contains(text, "ctx:") || !strings.Contains(text, "cost:unknown") {
		t.Errorf("footer missing service info: %q", text)
	}
}

func TestRenderRawAdaptsToResize(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	theme, _ := LookupTheme("dark")
	s := &session{out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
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
	// 24 rows: editor row = 23; 40 rows: editor row = 39.
	if !strings.Contains(smallS, "\x1b[22;7H") || !strings.Contains(smallS, "\x1b[?25h") {
		t.Errorf("80x24 render cursor missing: %q", smallS)
	}
	if !strings.Contains(largeS, "\x1b[38;7H") || !strings.Contains(largeS, "\x1b[?25h") {
		t.Errorf("120x40 render did not adapt cursor row: %q", largeS)
	}
	if strings.Count(smallS, "─") != 80 || strings.Count(largeS, "─") != 120 {
		t.Errorf("separator width did not adapt: 80x24=%d 120x40=%d", strings.Count(smallS, "─"), strings.Count(largeS, "─"))
	}
}

func TestGitBranchRead(t *testing.T) {
	dir := t.TempDir()
	s := &session{opts: Options{WorkDir: dir}}
	if got := s.gitBranch(); got != "" {
		t.Errorf("non-repo branch = %q, want empty", got)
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
}

func TestRawRenderMultilineEditor(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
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
	// 2 editor lines -> visible 18; separator row 19; editor rows 20-21; cursor on row 21.
	if !strings.Contains(text, "\x1b[22;8H") {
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
	if !strings.Contains(text, "select model") || !strings.Contains(text, "2) p1/m2") {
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
	executor := func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		return core.Result{Text: "# Heading\n\nHello **bold**\n- item\n```go\nfmt.Println()\n```"}, nil
	}
	var out bytes.Buffer
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader("hi\n/quit\n"), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: redact.NewDefault(),
		ModelRef: "m", Mode: core.PermissionChat, Executor: executor,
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
	s := &session{busy: true, mode: core.PermissionChat}
	s.queueInput("steer me", false)
	s.queueInput("follow me", true)
	if len(s.queued) != 1 || len(s.followUps) != 1 {
		t.Fatalf("queues = %v / %v", s.queued, s.followUps)
	}
	out := s.dequeueToEditor()
	if !strings.Contains(out, "2 queued") || len(s.queued) != 0 || len(s.followUps) != 0 {
		t.Errorf("dequeue = %q queues=%v/%v", out, s.queued, s.followUps)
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
	executor := func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, _ func(core.Event)) (core.Result, error) {
		got = append(got, prompt)
		return core.Result{Text: "ok"}, nil
	}
	var out bytes.Buffer
	input := "/skill:review focus on security\n/summarize title body\n/help\n/quit\n"
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: redact.NewDefault(),
		ModelRef: "m", Mode: core.PermissionChat, Executor: executor,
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
	defer f.Close()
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

func TestLineModeProviderWizard(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	var out bytes.Buffer
	input := "/wizard\nlocal\nollama\nhttp://127.0.0.1:11434\nllama3.1\nLlama 3.1\nwizard-secret\nY\n/quit\n"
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
	defer f.Close()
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
	if hasSkill(s.skills, "project-skill") || hasPrompt(s.prompts, "projp") {
		t.Fatalf("untrusted project resources loaded: skills=%v prompts=%v", s.skills, s.prompts)
	}
	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	s.loadResources()
	if !hasSkill(s.skills, "project-skill") || !hasPrompt(s.prompts, "projp") {
		t.Fatalf("trusted project resources missing: skills=%v prompts=%v", s.skills, s.prompts)
	}
}

func TestThemesAndSettingsMenu(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	names := ThemeNames()
	for _, want := range []string{"dark", "light", "gost", "cyberpunk", "dracula", "gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half"} {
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
	// Settings menu and live changes.
	input := strings.Join([]string{
		"/settings", "3", "gost", "1", "accept-edits", "4", "6", "0",
		"/theme cyberpunk", "/reload", "/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      config.Default(),
		Permissions: svc,
		Redaction:   redact.NewDefault(),
		ModelRef:    "opencode-go/deepseek-v4.1-flash",
		Mode:        core.PermissionChat,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Settings (type a number", "applied: mode=accept-edits", "theme: gost", "warning: redaction disabled", "reloaded:", "theme: cyberpunk"} {
		if !strings.Contains(text, want) {
			t.Errorf("settings output missing %q:\n%s", want, text)
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "cyberpunk" {
		t.Errorf("persisted theme = %q, want cyberpunk", cfg.Theme)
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

func TestSettingsKeybindingsMouseAndSessionCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	store := sessionpkg.NewFileStore(filepath.Join(agentDir, "sessions"))
	input := strings.Join([]string{
		"/settings", "7", "3", "ctrl+l, alt+x", "0",
		"/settings", "8", "0",
		"/name test session", "/session", "/new", "/hotkeys",
		"/thinking low", "/resume", "/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:      Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:      ws,
		Config:       config.Default(),
		Permissions:  svc,
		Redaction:    redact.NewDefault(),
		ModelRef:     "opencode-go/deepseek-v4.1-flash",
		Mode:         core.PermissionChat,
		SessionStore: store,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Keybindings (edit action -> keys)", "applied: tui.editor.cursorLeft", "mouse: disabled", "name: test session", "session:", "new session", "Active keybindings", "thinking: low", "sessions (use /resume <id>)"} {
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
	defer f.Close()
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

// EOF: "tui_test.go"
