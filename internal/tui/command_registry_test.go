// File: "command_registry_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/redact"
)

func registryTestSession(t *testing.T) *session {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	ws := t.TempDir()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {Name: "M1"}, "m2": {Name: "M2"},
		}},
	}
	cfg.DefaultModel = "p1/m1"
	cfg.Normalize()
	store := sessionpkg.NewFileStore(filepath.Join(dir, "sessions"))
	if err := store.Save(context.Background(), &sessionpkg.Session{
		Header: sessionpkg.Header{ID: "saved-one", Cwd: ws, Model: "p1/m1", Name: "saved"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "alpha.txt"), []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	th, _ := LookupTheme("dark")
	return &session{
		opts:      Options{WorkDir: ws, Config: cfg},
		cfg:       cfg,
		store:     store,
		themeName: "dark",
		theme:     th,
		mode:      core.PermissionChat,
		modelRef:  "p1/m1",
		redaction: redact.NewDefault(),
		skills:    []ext.Skill{{Name: "review", Description: "code review", Content: "Review $ARGUMENTS", Path: filepath.Join(dir, "skills", "review", "SKILL.md")}},
		prompts:   []ext.Prompt{{Name: "summarize", Content: "Summarize $1", Path: filepath.Join(dir, "prompts", "summarize.md")}},
	}
}

func TestCommandRegistryCompleteAndSingleSource(t *testing.T) {
	s := registryTestSession(t)
	specs := builtinCommandSpecs()
	seen := map[string]bool{}
	for _, spec := range specs {
		if !strings.HasPrefix(spec.Name, "/") {
			t.Errorf("command name without /: %q", spec.Name)
		}
		if seen[spec.Name] {
			t.Errorf("duplicate command %q", spec.Name)
		}
		seen[spec.Name] = true
		for field, value := range map[string]string{
			"Category": spec.Category, "Short": spec.Short, "Description": spec.Description,
			"Usage": spec.Usage,
		} {
			if strings.TrimSpace(value) == "" {
				t.Errorf("%s: empty %s", spec.Name, field)
			}
		}
		if len(spec.Examples) == 0 || strings.TrimSpace(spec.Examples[0]) == "" {
			t.Errorf("%s: empty Examples", spec.Name)
		}
		if spec.Handler == nil {
			t.Errorf("%s: nil Handler", spec.Name)
		}
		for i, arg := range spec.Args {
			if strings.TrimSpace(arg.Name) == "" || strings.TrimSpace(arg.Description) == "" {
				t.Errorf("%s: arg %d missing name/description", spec.Name, i)
			}
		}
		help := s.commandHelpText(spec.Name)
		for _, want := range []string{"Command: " + spec.Name, "Usage: " + spec.Usage, "Description: " + spec.Description, "Arguments:", "Examples:"} {
			if !strings.Contains(help, want) {
				t.Errorf("%s help missing %q:\n%s", spec.Name, want, help)
			}
		}
	}
	requiredArgs := []string{
		"/model", "/thinking", "/config", "/resume", "/export", "/import",
		"/help", "/name", "/compact", "/search",
	}
	for _, name := range requiredArgs {
		spec, ok := s.lookupCommand(name)
		if !ok {
			t.Errorf("required command %s missing", name)
			continue
		}
		if len(spec.Args) == 0 {
			t.Errorf("%s has no argument hints", name)
		}
		if strings.Contains(s.commandHelpText(name), "Arguments: none") {
			t.Errorf("%s help reports no arguments", name)
		}
	}
	for _, name := range []string{"/quit", "/new"} {
		if help := s.commandHelpText(name); !strings.Contains(help, "Arguments: none") {
			t.Errorf("%s help should document no arguments:\n%s", name, help)
		}
	}
	for _, name := range []string{"/tree", "/fork"} {
		if help := s.commandHelpText(name); strings.Contains(help, "Arguments: none") {
			t.Errorf("%s help should document optional arguments:\n%s", name, help)
		}
	}
	helpAll := s.helpText()
	for name := range seen {
		if !strings.Contains(helpAll, name) {
			t.Errorf("/help missing registered command %s", name)
		}
	}
	// Dynamic commands are registered in the same single registry.
	all := s.commandRegistry()
	dyn := map[string]bool{}
	for _, spec := range all {
		if spec.Dynamic {
			dyn[spec.Name] = true
		}
	}
	for _, name := range []string{"/skill:review", "/summarize"} {
		if !dyn[name] {
			t.Errorf("dynamic command %s not registered", name)
		}
		if help := s.commandHelpText(name); !strings.Contains(help, "Command: "+name) {
			t.Errorf("dynamic command help failed for %s: %s", name, help)
		}
	}
}

func TestCommandRegistryCompletionMatchesNamePrefix(t *testing.T) {
	s := registryTestSession(t)
	s.skills = append(s.skills, ext.Skill{Name: "we-local-llm"})
	for _, query := range []string{"/cl", "/CL"} {
		items := atItems(t, s, query)
		if got := strings.Join(atValues(items), ","); got != "/clone,/clr" {
			t.Errorf("%s menu = %s, want /clone,/clr", query, got)
		}
	}
	if items := atItems(t, s, "/skll"); len(items) != 0 {
		t.Errorf("typo unexpectedly offered live completions: %v", atValues(items))
	}
	if items := atItems(t, s, "/skill:r"); len(items) != 1 || items[0].Value != "/skill:review" {
		t.Errorf("dynamic command menu = %v, want /skill:review", atValues(items))
	}
}

func TestCommandHelpUnknownAndNoExecution(t *testing.T) {
	s := registryTestSession(t)
	out := s.handleCommand("/model --help")
	if !strings.Contains(out, "Command: /model") || !strings.Contains(out, "Usage: /model") {
		t.Fatalf("/model --help = %q", out)
	}
	if s.modelRef != "p1/m1" || s.picker != "" {
		t.Errorf("/model --help executed command: modelRef=%q picker=%q", s.modelRef, s.picker)
	}
	out = s.handleCommand("/thinking -h")
	if !strings.Contains(out, "Command: /thinking") || s.thinking != "" {
		t.Errorf("/thinking -h = %q thinking=%q", out, s.thinking)
	}
	for _, old := range []string{"/mode", "/theme", "/lang", "/wizard", "/energy", "/hotkeys", "/perm", "/login", "/logout", "/full-access"} {
		out = s.handleCommand(old)
		if !strings.Contains(out, "unknown command") || !strings.Contains(out, "use /") {
			t.Errorf("removed command %s = %q, want unknown with canonical hint", old, out)
		}
	}
	// Per-file commands (ADR-0034) are first-class now.
	for _, cmd := range []string{"/models", "/keys", "/mcp", "/permissions", "/trust", "/auth", "/redaction"} {
		if _, ok := s.lookupCommand(cmd); !ok {
			t.Errorf("per-file command %s is not registered", cmd)
		}
	}
	if _, ok := s.lookupCommand("/setup"); ok {
		t.Errorf("/setup hidden alias still resolvable")
	}
	if _, ok := s.lookupCommand("/settings"); ok {
		t.Errorf("/settings hidden alias still resolvable")
	}
	out = s.handleCommand("/help /config")
	if !strings.Contains(out, "Command: /config") || !strings.Contains(out, "/config <path>") {
		t.Errorf("/help /config = %q", out)
	}
	out = s.handleCommand("/help config")
	if !strings.Contains(out, "Command: /config") {
		t.Errorf("/help config = %q", out)
	}
	out = s.handleCommand("/skill:review --help")
	if !strings.Contains(out, "Command: /skill:review") || !strings.Contains(out, "code review") {
		t.Errorf("dynamic --help = %q", out)
	}
	if !strings.Contains(s.commandHelpText("/no-such"), "unknown command") {
		t.Errorf("unknown command help = %q", s.commandHelpText("/no-such"))
	}
}

func TestCommandArgumentCompletions(t *testing.T) {
	s := registryTestSession(t)
	set := func(text string) []completionItem {
		s.editBuffer = []rune(text)
		s.cursor = len(s.editBuffer)
		s.completionKey = ""
		s.completionDismissed = false
		s.completionIdx = 0
		return s.computeCompletions()
	}
	hasValue := func(items []completionItem, values ...string) map[string]bool {
		got := map[string]bool{}
		for _, it := range items {
			got[it.Value] = true
		}
		for _, v := range values {
			if !got[v] {
				t.Errorf("completion missing %q in %v", v, got)
			}
		}
		return got
	}
	hasValue(set("/thinking "), "off", "minimal", "low", "medium", "high", "xhigh", "max")
	if got := hasValue(set("/thinking h"), "high"); len(got) != 1 {
		t.Errorf("/thinking h completions = %v, want only high", got)
	}
	hasValue(set("/model "), "list", "p1/m1", "p1/m2")
	hasValue(set("/config "), "theme", "unset", "show", "validate", "reload")
	if got := hasValue(set("/config ")); got["config"] || got["models"] && got["get"] {
		t.Errorf("/config completions must not offer removed branch/verb tokens: %v", got)
	}
	hasValue(set("/config theme "), "dark", "gost", "pi")
	if got := set("/config config "); len(got) != 0 {
		t.Errorf("/config config completions = %v, want none (removed token)", got)
	}
	hasValue(set("/redaction "), "status", "policy", "reset", "preview", "templates")
	hasValue(set("/redaction policy "), "ask", "mask", "send")
	hasValue(set("/redaction policy mask "), "session", "project", "global")
	if got := hasValue(set("/redaction policy ")); got["show"] || got["set"] {
		t.Errorf("/redaction policy completions must not offer show/set verbs: %v", got)
	}
	hasValue(set("/redaction reset "), "session", "project", "global", "all")
	if got := set("/redaction status "); len(got) != 0 {
		t.Errorf("/redaction status TUI completions = %v, want none (no --json in TUI)", got)
	}
	if got := set("/redaction preview "); len(got) != 0 {
		t.Errorf("/redaction preview TUI completions = %v, want none (no --json in TUI)", got)
	}
	hasValue(set("/models "), "list", "add", "edit", "remove", "energy", "calibrate")
	hasValue(set("/keys "), "list", "reset", "app.model.select")
	hasValue(set("/permissions "), "list", "allow", "deny", "revoke", "reset", "read-all", "all")
	hasValue(set("/resume "), "saved-one")
	hasValue(set("/export "), "alpha.txt")
	hasValue(set("/help /mo"), "/model")
	hasValue(set("/skill:r"), "/skill:review")
	if got := set("/summarize "); len(got) != 0 {
		t.Errorf("/summarize free-text args should have no completions: %v", got)
	}

	// Tab acceptance of an argument completion.
	s.editBuffer = []rune("/thinking hi")
	s.cursor = len(s.editBuffer)
	s.completionKey = ""
	s.completionDismissed = false
	items := s.syncCompletions()
	if len(items) != 1 || items[0].Value != "high" {
		t.Fatalf("/thinking hi completions = %+v", items)
	}
	if !s.acceptCompletion(items) || string(s.editBuffer) != "/thinking high" {
		t.Errorf("accepted argument completion = %q", string(s.editBuffer))
	}
}

func TestDebugCommandShowsDiagnosticsWithoutSecrets(t *testing.T) {
	s := registryTestSession(t)
	s.cfg = config.Default()
	s.cfg.ScrollLines = 2
	s.mode = core.PermissionChat
	s.opts.WorkDir = "/tmp/we-debug-ws"
	out := s.handleCommand("/debug")
	for _, want := range []string{"debug:", "version:", "model:", "session:", "cwd:", "mode:", "theme:", "redaction:", "scroll-lines: 2", "trust:", "skills:", "prompts:"} {
		if !strings.Contains(out, want) {
			t.Errorf("/debug missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "API_KEY") || strings.Contains(out, "secret") {
		t.Errorf("/debug leaked secret-like data:\n%s", out)
	}
}

func TestDynamicCommandConflictWarningAndCompletion(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	promptDir := filepath.Join(agentDir, "prompts")
	if err := os.MkdirAll(promptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(promptDir, "help.md"), []byte("Conflicting template\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{opts: Options{WorkDir: t.TempDir()}, cfg: config.Default()}
	s.loadResources()
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "conflicts with a built-in command") {
		t.Errorf("conflict warning missing: %q", joined)
	}
	if _, ok := s.lookupCommand("/help"); !ok {
		t.Errorf("built-in /help missing after conflict")
	}
	// Built-in wins: registry has exactly one /help and it is not dynamic.
	count := 0
	for _, spec := range s.commandRegistry() {
		if spec.Name == "/help" {
			count++
			if spec.Dynamic {
				t.Errorf("/help replaced by dynamic prompt")
			}
		}
	}
	if count != 1 {
		t.Errorf("/help registry entries = %d, want 1", count)
	}
}

// EOF: "command_registry_test.go"
